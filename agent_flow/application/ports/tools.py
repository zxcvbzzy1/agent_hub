"""内置工具使用的本机能力：命令行和文件。"""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
from typing import Any, Protocol


@dataclass(frozen=True)
class ParsedCommand:
    """commands 里每条命令拆成词，不含前面的环境变量，包括 $() 和 bash -c 里面的命令。

    complete 为 False 表示有解析不了的写法，commands 可能不全。
    """

    commands: tuple[tuple[str, ...], ...]
    complete: bool


@dataclass(frozen=True)
class ShellResult:
    stdout: str
    stderr: str
    returncode: int


class Shell(Protocol):
    def parse(self, command: str) -> ParsedCommand: ...

    async def run(self, command: str, *, cwd: str, timeout: float) -> ShellResult:
        """超时后结束全部子进程，返回码是 124。取消时也会结束子进程。"""
        ...


class WorkFiles(Protocol):
    """相对路径以工作目录 root 为基准，绝对路径按原样使用。"""

    def execute(self, operation: str, params: dict[str, Any], root: Path) -> str:
        """执行一种文件操作，返回给模型看的结果。缺少参数时抛 KeyError。"""
        ...

    def outside_targets(self, operation: str, params: dict[str, Any], root: Path) -> list[str]:
        """返回这次操作要修改的、位于工作目录以外的文件。只读操作和无效的参数返回空。"""
        ...
