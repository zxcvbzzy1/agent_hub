"""部署的归属和回收规则。进程随本服务一起结束，记录只保存在内存里。"""
from __future__ import annotations

import asyncio
import logging
import time
import uuid
from collections.abc import Callable
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from application.ports.deployments import DeploymentFiles, ServiceProcess

log = logging.getLogger(__name__)
READY_TIMEOUT = 15.0
SWEEP_INTERVAL = 60.0
IDLE_TIMEOUT = 1800.0
MAX_LIFETIME = 21600.0
ERROR_LIMIT = 4000
ERROR_LOG_LINES = 30


@dataclass
class Deployment:
    deployment_id: str
    owner_id: str
    workspace_id: str
    run_id: str
    agent_id: str
    kind: str
    title: str
    directory: Path
    entry: str
    command_template: str
    env: dict[str, str]
    process: ServiceProcess
    status: str = "starting"
    command: str = ""
    error: str = ""
    created_at: float = field(default_factory=time.time)
    started_at: float = field(default_factory=time.time)
    last_seen: float = field(default_factory=time.time)
    lock: asyncio.Lock = field(default_factory=asyncio.Lock)

    def expired(self, now: float) -> bool:
        """太久没有人看，或者运行太久。"""
        return self.status == "running" and (now - self.last_seen > IDLE_TIMEOUT or now - self.started_at > MAX_LIFETIME)

    def to_dict(self) -> dict[str, Any]:
        """对外的信息，不包含本机路径和环境变量。"""
        return {"deployment_id": self.deployment_id, "workspace_id": self.workspace_id, "run_id": self.run_id,
                "agent_id": self.agent_id, "kind": self.kind, "title": self.title, "url": self.process.url,
                "port": self.process.port, "status": self.status, "command": self.command,
                "command_template": self.command_template, "entry": self.entry, "error": self.error,
                "created_at": self.created_at, "last_seen": self.last_seen}


class DeploymentService:
    """owner_id 不符时按不存在处理。"""

    def __init__(self, files: DeploymentFiles, new_process: Callable[[], ServiceProcess]):
        """new_process 每次返回一个占用新端口的进程，没有空闲端口时抛 RuntimeError。"""
        self._files, self._new_process = files, new_process
        self._items: dict[str, Deployment] = {}
        self._sweeper: asyncio.Task | None = None

    async def start(self) -> None:
        self._sweeper = asyncio.create_task(self._sweep())

    async def close(self) -> None:
        if self._sweeper is not None:
            self._sweeper.cancel()
        await asyncio.gather(*(item.process.stop() for item in self._items.values()), return_exceptions=True)

    async def create(self, *, owner_id: str, workspace_id: str, run_id: str, agent_id: str, root: str,
                     options: dict[str, Any]) -> dict[str, Any]:
        kind = str(options.get("kind") or "").strip().lower()
        template = str(options.get("command") or "").strip()
        if kind not in {"static", "command"}:
            raise ValueError(f"不支持的部署类型 kind={kind!r}（仅 static / command）")
        if kind == "command" and not template:
            raise ValueError("command 模式必须提供 command 启动命令")
        deployment_id = uuid.uuid4().hex
        files = options.get("files") if isinstance(options.get("files"), dict) else {}
        directory = await asyncio.to_thread(self._files.prepare, deployment_id, Path(root),
                                            str(options.get("source_dir") or "").strip(), files)
        env = options.get("env") if isinstance(options.get("env"), dict) else {}
        item = Deployment(
            deployment_id, owner_id, workspace_id, run_id, agent_id, kind,
            str(options.get("title") or "").strip() or deployment_id, directory,
            str(options.get("entry") or "").strip() or "index.html", template,
            {str(key): str(value) for key, value in env.items()}, self._new_process())
        self._items[deployment_id] = item
        async with item.lock:
            await self._launch(item)
        return item.to_dict()

    def list(self, owner_id: str) -> list[dict[str, Any]]:
        return [item.to_dict() for item in self._items.values() if item.owner_id == owner_id]

    async def stop(self, deployment_id: str, owner_id: str) -> dict[str, Any]:
        item = self._owned(deployment_id, owner_id)
        await self._stop(item)
        return item.to_dict()

    async def restart(self, deployment_id: str, owner_id: str) -> dict[str, Any]:
        """分配新端口，沿用原来的目录和命令。仍在运行时直接返回。"""
        item = self._owned(deployment_id, owner_id)
        async with item.lock:
            if item.status != "running" or not await item.process.alive():
                await item.process.stop()
                item.process = self._new_process()
                await self._launch(item)
        return item.to_dict()

    def touch(self, deployment_id: str, owner_id: str) -> None:
        """有人正在看，推迟回收。"""
        self._owned(deployment_id, owner_id).last_seen = time.time()

    def archive(self, deployment_id: str, owner_id: str) -> Path:
        """打包部署目录，返回临时 zip 文件，由调用方删除。"""
        return self._files.archive(self._owned(deployment_id, owner_id).directory)

    # ── 内部 ─────────────────────────────────────────────────────

    def _owned(self, deployment_id: str, owner_id: str) -> Deployment:
        item = self._items.get(deployment_id)
        if item is None or item.owner_id != owner_id:
            raise KeyError("部署不存在")
        return item

    async def _launch(self, item: Deployment) -> None:
        """启动失败写在记录里，不抛出异常，用户可以在卡片上看到原因。"""
        item.status, item.error, item.started_at = "starting", "", time.time()
        ready = False
        try:
            if item.kind == "static":
                item.command = await item.process.start_static(item.directory)
            else:
                item.command = await item.process.start_command(item.directory, item.command_template, item.env)
            ready = await item.process.wait_ready(READY_TIMEOUT)
            if not ready:
                tail = item.process.log_tail(ERROR_LOG_LINES)
                item.error = (f"启动后 {READY_TIMEOUT:.0f}s 内端口 {item.process.port} 未就绪。"
                              + (f" 日志尾部:\n{tail}" if tail else ""))[-ERROR_LIMIT:]
        except OSError as exc:
            item.error = str(exc)[-ERROR_LIMIT:]
        finally:
            item.last_seen = time.time()
            item.status = "running" if ready else "failed"
            if not ready:
                await item.process.stop()

    async def _stop(self, item: Deployment) -> None:
        async with item.lock:
            await item.process.stop()
            item.status = "stopped"

    async def _sweep(self) -> None:
        while True:
            await asyncio.sleep(SWEEP_INTERVAL)
            now = time.time()
            for item in list(self._items.values()):
                if item.expired(now):
                    try:
                        await self._stop(item)
                    except Exception:
                        log.exception("Could not stop deployment %s", item.deployment_id)
