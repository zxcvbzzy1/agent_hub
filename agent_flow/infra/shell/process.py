"""在本机执行 bash 命令。"""
from __future__ import annotations

import asyncio
import os
import signal
from collections.abc import Mapping
from contextlib import suppress
from pathlib import Path

from application.ports.tools import ParsedCommand, ShellResult
from infra.shell.parsing import parse_command


async def run_shell(command: str, *, cwd: str | Path, env: Mapping[str, str] | None = None,
                    timeout: float = 30) -> ShellResult:
    process = await asyncio.create_subprocess_shell(
        command, cwd=cwd, env=dict(env) if env is not None else None, stdout=asyncio.subprocess.PIPE,
        stderr=asyncio.subprocess.PIPE, start_new_session=True,
    )
    output = asyncio.create_task(process.communicate())

    async def stop():
        # Kill the group even if the shell exited before its children.
        with suppress(ProcessLookupError):
            os.killpg(process.pid, signal.SIGTERM)
        try:
            await asyncio.wait_for(asyncio.shield(output), 2)
        except TimeoutError:
            with suppress(ProcessLookupError):
                os.killpg(process.pid, signal.SIGKILL)
            await output

    try:
        stdout, stderr = await asyncio.wait_for(asyncio.shield(output), timeout)
    except asyncio.CancelledError:
        await stop()
        raise
    except TimeoutError:
        await stop()
        stdout, stderr = output.result()
        return ShellResult(stdout.decode(errors="replace"),
                           stderr.decode(errors="replace") + f"\n命令执行超时（{timeout} 秒）", 124)
    return ShellResult(stdout.decode(errors="replace"), stderr.decode(errors="replace"), process.returncode)


def git_environment(workspace_root: Path) -> dict[str, str]:
    """受管目录没有仓库时，git 会一直往上找。限制它不离开受管目录，避免改到外面的仓库。用户自己的目录不受影响。"""
    ceilings = [str(workspace_root), os.environ.get("GIT_CEILING_DIRECTORIES", "")]
    # 没有终端可以输入，需要密码或编辑器时立即失败，不要等到超时。
    return {"GIT_CEILING_DIRECTORIES": os.pathsep.join(filter(None, ceilings)), "GIT_TERMINAL_PROMPT": "0",
            "GIT_EDITOR": "false"}


class LocalShell:
    def __init__(self, workspace_root: Path):
        """workspace_root 是存放受管工作目录的位置。"""
        self._workspace_root = workspace_root

    def parse(self, command: str) -> ParsedCommand:
        return parse_command(command)

    async def run(self, command: str, *, cwd: str, timeout: float) -> ShellResult:
        return await run_shell(command, cwd=cwd, env={**os.environ, **git_environment(self._workspace_root)},
                               timeout=timeout)
