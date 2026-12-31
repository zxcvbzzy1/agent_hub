"""bash 工具。高危命令按智能体的设置拒绝，或者转给用户确认。"""
from __future__ import annotations

import asyncio
import os
import re
import signal
from collections.abc import Iterator
from contextlib import suppress
from functools import partial
from pathlib import Path
from typing import Any

import bashlex

from application.ports.agents import ToolBinding
from domain.agent.agent import Agent
from domain.permission import Permission
from domain.tool import ReviewDecision, Tool, ToolContext, ToolError
from infra.tools.git_commands import high_risk_git_command

TIMEOUT_SECONDS = 30
HIGH_RISK_COMMANDS = {
    "rm",
    "sudo",
    "chmod",
    "chown",
    "dd",
    "mkfs",
    "shutdown",
    "reboot",
    "kill",
    "killall",
    "pkill",
}
SHELL_COMMANDS = {"bash", "sh", "zsh"}

BASH = Tool(
    name="bash",
    description="""执行 bash 命令，执行前会审核高危命令和工作路径，返回 stdout、stderr 和退出码。
    当`deploy`工具无法满足需求时，可以使用该工具执行更复杂的部署命令。
    当 `file` 工具（read/write/append/edit/apply_patch/list_dir/glob/search_text 等操作）无法满足需求时，可以使用该工具执行更复杂的文件操作命令。
    用 git 管理代码的版本，查看改动、历史和退回都直接执行 git 命令：
    - 工作目录的名称是 32 位编号时，目录由系统新建。写代码前没有仓库就先 git init，每完成一部分并验证后提交到本地，不用另外询问。
    - 其它目录是用户自己的项目，可以查看状态、差异和历史，用户要求时才能提交、切换分支或新建仓库。
    - 提交前先看 git status，只暂存自己修改的文件，不提交密钥、依赖和构建结果。用 git commit -m 写明改动，不能打开编辑器。
    - 用户要求时才能推送、改写已有的提交，或者丢弃还没有提交的改动。""",
    field="system",
    input_schema={
        "type": "object",
        "properties": {
            "command": {
                "type": "string",
                "description": "要执行的 bash 命令，例如 'cp a.txt b.txt'"
            }
        },
        "required": ["command"]
    },
)


def _parse(command: str) -> list[Any] | None:
    """返回命令的语法树；bashlex 不支持 case 等语法，解析失败时返回 None。"""
    if not command.strip():
        return []  # bashlex 遇到空命令会抛出内部错误。
    try:
        return [node for node in bashlex.parse(command) if node is not None]
    except (bashlex.errors.ParsingError, NotImplementedError):
        return None


def high_risk_commands(command: str) -> list[str]:
    """返回命令里全部高危指令的名称，不重复。"""
    nodes = _parse(command)
    if nodes is None:
        # 解析失败时只检查第一个词。
        words = re.split(r"[\s;&|]+", command.strip())
        first = os.path.basename(words[0]).lower()
        git = high_risk_git_command(words[1:]) if first == "git" else None
        return [first] if first in HIGH_RISK_COMMANDS else [git] if git else []
    return list(dict.fromkeys(name for node in nodes for name in _find_high_risk_commands(node)))


def _find_high_risk_commands(node) -> Iterator[str]:
    if node.kind == "command":
        words = [part.word for part in getattr(node, "parts", []) if part.kind == "word"]
        while words and _is_env_assignment(words[0]):
            words = words[1:]
        command_name = os.path.basename(words[0]).lower() if words else ""
        if command_name in HIGH_RISK_COMMANDS:
            yield command_name
        if command_name == "git" and (git := high_risk_git_command(words[1:])):
            yield git
        if command_name in SHELL_COMMANDS:
            for index, word in enumerate(words[:-1]):
                if word == "-c":
                    for nested in _parse(words[index + 1]) or []:
                        yield from _find_high_risk_commands(nested)
    for child in _iter_child_nodes(node):
        yield from _find_high_risk_commands(child)


def _iter_child_nodes(node):
    for attr in ("parts", "list"):
        for child in getattr(node, attr, []):
            yield child
    for attr in ("command", "output"):
        child = getattr(node, attr, None)
        if child is not None and hasattr(child, "kind"):
            yield child


def _is_env_assignment(token: str) -> bool:
    name, separator, _ = token.partition("=")
    return bool(separator and name) and name.replace("_", "").isalnum() and not name[0].isdigit()


def _parsable(command: str) -> bool:
    """命令和 bash -c 里的命令是不是都能解析。"""
    nodes = _parse(command)
    return nodes is not None and all(map(_nested_parsable, nodes))


def _nested_parsable(node) -> bool:
    words = [part.word for part in getattr(node, "parts", []) if part.kind == "word"] if node.kind == "command" else []
    if words and os.path.basename(words[0]).lower() in SHELL_COMMANDS:
        scripts = [words[index + 1] for index, word in enumerate(words[:-1]) if word == "-c"]
        if not all(map(_parsable, scripts)):
            return False
    return all(_nested_parsable(child) for child in _iter_child_nodes(node))


def review_command(agent: Agent, arguments: dict[str, Any]) -> ReviewDecision:
    command = str(arguments.get("command") or "")
    names, settings = high_risk_commands(command), agent.definition.tool_settings.get("bash") or {}
    # 无法解析时看不全里面有哪些指令，只能记住完全相同的命令。
    script = (Permission("script", command.strip()),)
    if not names:
        if settings.get("unparsed", "allow") == "ask" and not _parsable(command):
            return ReviewDecision("ask", "命令的写法无法检查，不能确认里面有没有高危指令", script)
        return ReviewDecision("allow")
    described = "、".join(f"`{name}`" for name in names)
    if settings.get("danger_policy", "confirm") != "confirm":
        return ReviewDecision("reject", f"命令包含高危指令 {described}，按当前策略直接拒绝执行")
    automatic = settings.get("auto_confirm", "ask")
    if automatic == "approve":
        return ReviewDecision("allow")
    if automatic == "reject":
        return ReviewDecision("reject", f"命令包含高危指令 {described}，已自动拒绝")
    scope = tuple(Permission("command", name) for name in names) if _parsable(command) else script
    return ReviewDecision("ask", f"命令包含高危指令 {described}", scope)


async def run_shell(command, *, cwd, env=None, timeout=30):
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
        return {'stdout': stdout.decode(errors='replace'),
                'stderr': stderr.decode(errors='replace') + f'\n命令执行超时（{timeout} 秒）', 'returncode': 124}
    return {'stdout': stdout.decode(errors='replace'), 'stderr': stderr.decode(errors='replace'),
            'returncode': process.returncode}


def git_environment(workspace_root: Path) -> dict[str, str]:
    """受管目录没有仓库时，git 会一直往上找。限制它不离开受管目录，避免改到外面的仓库。用户自己的目录不受影响。"""
    ceilings = [str(workspace_root), os.environ.get("GIT_CEILING_DIRECTORIES", "")]
    # 没有终端可以输入，需要密码或编辑器时立即失败，不要等到超时。
    return {"GIT_CEILING_DIRECTORIES": os.pathsep.join(filter(None, ceilings)), "GIT_TERMINAL_PROMPT": "0",
            "GIT_EDITOR": "false"}


async def _handle(workspace_root: Path, context: ToolContext, arguments: dict[str, Any]) -> str:
    command = arguments.get("command")
    if not isinstance(command, str) or not command.strip():
        raise ToolError("command 不能为空")
    result = await run_shell(command, cwd=context.agent.work_path,
                             env={**os.environ, **git_environment(workspace_root)}, timeout=TIMEOUT_SECONDS)
    if result["returncode"] != 0:
        detail = "\n".join(part for part in (result["stderr"].strip(), result["stdout"].strip()) if part)
        raise ToolError(f"命令执行失败（退出码 {result['returncode']}）: {detail}")
    # 没有输出时也要给出明确结果，否则模型会以为没有执行而重复调用。
    return result["stdout"] if result["stdout"].strip() else "命令执行成功，无标准输出（returncode=0）"


def bash_tool(workspace_root: Path) -> ToolBinding:
    """workspace_root 是存放受管工作目录的位置。"""
    return ToolBinding(BASH, partial(_handle, workspace_root), review_command)
