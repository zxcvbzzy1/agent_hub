"""一个后台服务进程：启动、等待就绪、读取日志、终止整个进程组。"""
from __future__ import annotations

import asyncio
import os
import signal
import socket
import sys
import time
from collections import deque
from contextlib import suppress
from pathlib import Path

HOST = "0.0.0.0"
PORTS = range(8200, 8400)
READY_POLL_INTERVAL = 0.3
STOP_TIMEOUT = 5.0
LOG_TAIL_LINES = 200


def _pick_free_port() -> int:
    for port in PORTS:
        with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as probe:
            probe.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
            try:
                probe.bind((HOST, port))
            except OSError:
                continue
            return port
    raise RuntimeError(f"端口池 {PORTS.start}-{PORTS.stop - 1} 已无空闲端口")


async def _can_connect(port: int) -> bool:
    try:
        _, writer = await asyncio.wait_for(asyncio.open_connection(HOST, port), 1)
    except (OSError, TimeoutError):
        return False
    writer.close()
    return True


class LocalServiceProcess:
    def __init__(self):
        self.port = _pick_free_port()
        self.url = f"http://{HOST}:{self.port}"
        self._logs: deque[str] = deque(maxlen=LOG_TAIL_LINES)
        self._process: asyncio.subprocess.Process | None = None
        self._reader: asyncio.Task | None = None

    async def start_static(self, directory: Path) -> str:
        command = [sys.executable, "-m", "http.server", str(self.port), "--bind", HOST, "--directory", str(directory)]
        self._attach(await asyncio.create_subprocess_exec(
            *command, cwd=directory, stdout=asyncio.subprocess.PIPE, stderr=asyncio.subprocess.STDOUT,
            start_new_session=True))
        return f"python -m http.server {self.port} --bind {HOST}"

    async def start_command(self, directory: Path, template: str, env: dict[str, str]) -> str:
        command = template.replace("$PORT", str(self.port))
        self._attach(await asyncio.create_subprocess_shell(
            command, cwd=directory, env={**os.environ, **env, "PORT": str(self.port)},
            stdout=asyncio.subprocess.PIPE, stderr=asyncio.subprocess.STDOUT, start_new_session=True))
        return command

    def _attach(self, process: asyncio.subprocess.Process) -> None:
        self._process = process
        self._reader = asyncio.create_task(self._read_logs(process))

    async def _read_logs(self, process: asyncio.subprocess.Process) -> None:
        while True:
            try:
                line = await process.stdout.readline()
            except ValueError:
                continue  # 单行过长，跳过这一段继续读，避免管道写满。
            if not line:
                return
            self._logs.append(line.decode("utf-8", errors="replace").rstrip("\n"))

    def log_tail(self, lines: int) -> str:
        return "\n".join(list(self._logs)[-lines:])

    async def alive(self) -> bool:
        return self._process is not None and self._process.returncode is None and await _can_connect(self.port)

    async def wait_ready(self, timeout: float) -> bool:
        deadline = time.monotonic() + timeout
        while time.monotonic() < deadline:
            if self._process is None or self._process.returncode is not None:
                return False
            if await _can_connect(self.port):
                return True
            await asyncio.sleep(READY_POLL_INTERVAL)
        return False

    async def stop(self) -> None:
        if self._process is None:
            return
        # 命令可能又启动了子进程，所以对整个进程组发信号。
        for sign in (signal.SIGTERM, signal.SIGKILL):
            with suppress(ProcessLookupError, PermissionError):
                os.killpg(self._process.pid, sign)
            with suppress(TimeoutError):
                await asyncio.wait_for(self._process.wait(), STOP_TIMEOUT)
        if self._reader is not None:
            self._reader.cancel()
        self._process = None
