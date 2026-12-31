"""部署需要的后台进程和磁盘操作。"""
from __future__ import annotations

from pathlib import Path
from typing import Any, Protocol


class ServiceProcess(Protocol):
    """一个后台服务进程，创建时已经选好端口。启动失败时抛 OSError。"""

    port: int
    url: str

    async def start_static(self, directory: Path) -> str:
        """把目录作为静态网页托管，返回实际执行的命令。"""
        ...

    async def start_command(self, directory: Path, template: str, env: dict[str, str]) -> str:
        """在目录里执行启动命令，template 里的 $PORT 换成端口，返回实际执行的命令。"""
        ...

    async def wait_ready(self, timeout: float) -> bool:
        """等到端口可以连接。进程提前退出或超时返回 False。"""
        ...

    async def alive(self) -> bool: ...

    async def stop(self) -> None:
        """终止整个进程组，可以重复调用。"""
        ...

    def log_tail(self, lines: int) -> str: ...


class DeploymentFiles(Protocol):
    def prepare(self, deployment_id: str, base: Path, source: str, files: dict[str, Any]) -> Path:
        """返回部署目录：优先用工作目录 base 里已有的目录，否则新建目录并写入文件。越界时抛 ValueError。"""
        ...

    def archive(self, directory: Path) -> Path:
        """打包目录，返回临时 zip 文件，由调用方删除。没有文件时抛 KeyError。"""
        ...
