"""bash 工具。高危命令按智能体的设置拒绝，或者转给用户确认。"""
from __future__ import annotations

import asyncio
import os
import signal
from contextlib import suppress
from typing import Any

import bashlex

from application.ports.agents import ToolBinding
from domain.agent.agent import Agent
from domain.tool import ReviewDecision, Tool, ToolContext, ToolError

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
    当 `file` 工具（read/write/append/edit/apply_patch/list_dir/glob/search_text 等操作）无法满足需求时，可以使用该工具执行更复杂的文件操作命令。""",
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


def high_risk_command(command: str) -> str | None:
    """返回命令里的高危指令；没有时返回 None。"""
    nodes = _parse(command)
    if nodes is None:
        # 解析失败时只检查第一个词。
        words = command.split()
        first = os.path.basename(words[0]).lower() if words else ""
        return first if first in HIGH_RISK_COMMANDS else None
    return next((name for name in map(_find_high_risk_command, nodes) if name), None)


def _find_high_risk_command(node) -> str | None:
    if node.kind == "command":
        command_name = ""
        for part in getattr(node, "parts", []):
            if part.kind != "word":
                continue
            if _is_env_assignment(part.word):
                continue
            command_name = os.path.basename(part.word)
            break
        if command_name.lower() in HIGH_RISK_COMMANDS:
            return command_name
        if command_name.lower() in SHELL_COMMANDS:
            words = [
                part.word
                for part in getattr(node, "parts", [])
                if part.kind == "word"
            ]
            for index, word in enumerate(words):
                if word == "-c" and index + 1 < len(words):
                    for ast_part in _parse(words[index + 1]) or []:
                        nested_command = _find_high_risk_command(ast_part)
                        if nested_command:
                            return nested_command

    for child in _iter_child_nodes(node):
        command_name = _find_high_risk_command(child)
        if command_name:
            return command_name
    return None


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
    name, settings = high_risk_command(command), agent.definition.tool_settings.get("bash") or {}
    if name is None:
        if settings.get("unparsed", "allow") == "ask" and not _parsable(command):
            return ReviewDecision("ask", "命令的写法无法检查，不能确认里面有没有高危指令")
        return ReviewDecision("allow")
    if settings.get("danger_policy", "reject") != "confirm":
        return ReviewDecision("reject", f"命令包含高危指令 `{name}`，按当前策略直接拒绝执行")
    automatic = settings.get("auto_confirm", "ask")
    if automatic == "approve":
        return ReviewDecision("allow")
    if automatic == "reject":
        return ReviewDecision("reject", f"命令包含高危指令 `{name}`，已自动拒绝")
    return ReviewDecision("ask", f"命令包含高危指令 `{name}`")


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


async def _handle(context: ToolContext, arguments: dict[str, Any]) -> str:
    command = arguments.get("command")
    if not isinstance(command, str) or not command.strip():
        raise ToolError("command 不能为空")
    result = await run_shell(command, cwd=context.agent.work_path, env=os.environ, timeout=TIMEOUT_SECONDS)
    if result["returncode"] != 0:
        detail = "\n".join(part for part in (result["stderr"].strip(), result["stdout"].strip()) if part)
        raise ToolError(f"命令执行失败（退出码 {result['returncode']}）: {detail}")
    # 没有输出时也要给出明确结果，否则模型会以为没有执行而重复调用。
    return result["stdout"] if result["stdout"].strip() else "命令执行成功，无标准输出（returncode=0）"


def bash_tool() -> ToolBinding:
    return ToolBinding(BASH, _handle, review_command)
