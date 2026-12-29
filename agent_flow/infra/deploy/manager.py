"""部署记录和回收规则。进程随本服务一起结束，记录只保存在内存里。"""
from __future__ import annotations

import asyncio
import logging
import tempfile
import time
import uuid
import zipfile
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

from infra.deploy.process import HOST, READY_TIMEOUT, ServiceProcess, pick_free_port

log = logging.getLogger(__name__)
SWEEP_INTERVAL = 60.0
IDLE_TIMEOUT = 1800.0
MAX_LIFETIME = 21600.0
ERROR_LIMIT = 4000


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

    def to_dict(self) -> dict[str, Any]:
        """对外的信息，不包含本机路径和环境变量。"""
        port = self.process.port
        return {"deployment_id": self.deployment_id, "workspace_id": self.workspace_id, "run_id": self.run_id,
                "agent_id": self.agent_id, "kind": self.kind, "title": self.title, "url": f"http://{HOST}:{port}",
                "port": port, "status": self.status, "command": self.command,
                "command_template": self.command_template, "entry": self.entry, "error": self.error,
                "created_at": self.created_at, "last_seen": self.last_seen}


class DeploymentManager:
    def __init__(self, root: Path):
        """root 存放直接用文件内容创建的部署。"""
        self._root = root
        self._items: dict[str, Deployment] = {}
        self._locks: dict[str, asyncio.Lock] = {}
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
        directory = await asyncio.to_thread(self._prepare_directory, deployment_id, Path(root).resolve(),
                                            str(options.get("source_dir") or "").strip(), files)
        env = options.get("env") if isinstance(options.get("env"), dict) else {}
        item = Deployment(
            deployment_id, owner_id, workspace_id, run_id, agent_id, kind,
            str(options.get("title") or "").strip() or deployment_id, directory,
            str(options.get("entry") or "").strip() or "index.html", template,
            {str(key): str(value) for key, value in env.items()}, ServiceProcess(pick_free_port()))
        self._items[deployment_id] = item
        self._locks[deployment_id] = asyncio.Lock()
        async with self._locks[deployment_id]:
            await self._launch(item)
        return item.to_dict()

    def list(self, owner_id: str) -> list[dict[str, Any]]:
        return [item.to_dict() for item in self._items.values() if item.owner_id == owner_id]

    def get(self, deployment_id: str, owner_id: str) -> dict[str, Any]:
        return self._owned(deployment_id, owner_id).to_dict()

    async def stop(self, deployment_id: str, owner_id: str) -> dict[str, Any]:
        item = self._owned(deployment_id, owner_id)
        await self._stop(item)
        return item.to_dict()

    async def restart(self, deployment_id: str, owner_id: str) -> dict[str, Any]:
        """分配新端口，沿用原来的目录和命令。仍在运行时直接返回。"""
        item = self._owned(deployment_id, owner_id)
        async with self._locks[deployment_id]:
            if item.status != "running" or not await item.process.alive():
                await item.process.stop()
                item.process = ServiceProcess(pick_free_port())
                await self._launch(item)
        return item.to_dict()

    def touch(self, deployment_id: str, owner_id: str) -> None:
        self._owned(deployment_id, owner_id).last_seen = time.time()

    def archive(self, deployment_id: str, owner_id: str) -> Path:
        directory = self._owned(deployment_id, owner_id).directory
        files = [path for path in sorted(directory.rglob("*")) if path.is_file() and not path.is_symlink()]
        if not files:
            raise KeyError("部署目录为空或已被清理")
        with tempfile.NamedTemporaryFile(prefix="deployment-", suffix=".zip", delete=False) as target:
            with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as bundle:
                for path in files:
                    bundle.write(path, path.relative_to(directory))
            return Path(target.name)

    # ── 内部 ─────────────────────────────────────────────────────

    def _owned(self, deployment_id: str, owner_id: str) -> Deployment:
        item = self._items.get(deployment_id)
        if item is None or item.owner_id != owner_id:
            raise KeyError("部署不存在")
        return item

    def _prepare_directory(self, deployment_id: str, base: Path, source: str, files: dict[str, Any]) -> Path:
        """优先使用工作目录里已有的目录，否则新建目录并写入文件。"""
        directory = _inside(base, source, "source_dir") if source else _referenced_directory(base, files)
        if directory is None:
            directory = self._root / deployment_id
            directory.mkdir(parents=True)
        elif not directory.is_dir():
            raise ValueError(f"source_dir 不存在或不是目录: {source or directory.name}")
        for name, content in files.items():
            # 没有内容表示只引用已经存在的文件。
            if not isinstance(name, str) or not name.strip() or content is None:
                continue
            target = _inside(directory, name.strip(), "文件路径")
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(content if isinstance(content, str) else str(content), encoding="utf-8")
        return directory

    async def _launch(self, item: Deployment) -> None:
        """启动失败写在记录里，不抛出异常，用户可以在卡片上看到原因。"""
        item.status, item.error, item.started_at = "starting", "", time.time()
        ready = False
        try:
            if item.kind == "static":
                item.command = await item.process.start_static(item.directory)
            else:
                item.command = await item.process.start_command(item.directory, item.command_template, item.env)
            ready = await item.process.wait_ready()
            if not ready:
                tail = "\n".join(list(item.process.logs)[-30:])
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
        async with self._locks[item.deployment_id]:
            await item.process.stop()
            item.status = "stopped"

    async def _sweep(self) -> None:
        while True:
            await asyncio.sleep(SWEEP_INTERVAL)
            now = time.time()
            for item in list(self._items.values()):
                if item.status == "running" and (now - item.last_seen > IDLE_TIMEOUT
                                                 or now - item.started_at > MAX_LIFETIME):
                    try:
                        await self._stop(item)
                    except Exception:
                        log.exception("Could not stop deployment %s", item.deployment_id)


def _inside(base: Path, value: str, label: str) -> Path:
    path = (base / Path(value).expanduser()).resolve()
    if not path.is_relative_to(base):
        raise ValueError(f"{label} 必须位于工作目录内: {value}")
    return path


def _referenced_directory(base: Path, files: dict[str, Any]) -> Path | None:
    """files 引用了已经存在的文件时，用它们共同所在的目录。"""
    parents = set()
    for name, content in files.items():
        if isinstance(name, str) and name.strip() and (content is None or Path(name.strip()).is_absolute()):
            parents.add(_inside(base, name.strip(), "文件路径").parent)
    return parents.pop() if len(parents) == 1 else None
