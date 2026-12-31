"""bash 工具。高危命令按智能体的设置拒绝，或者转给用户确认。"""
from __future__ import annotations

from functools import partial
from typing import Any

from application.ports.tools import Shell
from application.tooling.binding import ToolBinding, ToolContext
from domain.agent.agent import Agent
from domain.command_risk import high_risk_commands
from domain.permission import Permission
from domain.tool import ReviewDecision, Tool, ToolError

TIMEOUT_SECONDS = 30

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


def review_command(shell: Shell, agent: Agent, arguments: dict[str, Any]) -> ReviewDecision:
    command = str(arguments.get("command") or "")
    parsed, settings = shell.parse(command), agent.definition.tool_settings.get("bash") or {}
    names = high_risk_commands(parsed.commands)
    # 无法解析时看不全里面有哪些指令，只能记住完全相同的命令。
    script = (Permission("script", command.strip()),)
    if not names:
        if settings.get("unparsed", "allow") == "ask" and not parsed.complete:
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
    scope = tuple(Permission("command", name) for name in names) if parsed.complete else script
    return ReviewDecision("ask", f"命令包含高危指令 {described}", scope)


async def _handle(shell: Shell, context: ToolContext, arguments: dict[str, Any]) -> str:
    command = arguments.get("command")
    if not isinstance(command, str) or not command.strip():
        raise ToolError("command 不能为空")
    result = await shell.run(command, cwd=context.agent.work_path, timeout=TIMEOUT_SECONDS)
    if result.returncode != 0:
        detail = "\n".join(part for part in (result.stderr.strip(), result.stdout.strip()) if part)
        raise ToolError(f"命令执行失败（退出码 {result.returncode}）: {detail}")
    # 没有输出时也要给出明确结果，否则模型会以为没有执行而重复调用。
    return result.stdout if result.stdout.strip() else "命令执行成功，无标准输出（returncode=0）"


def bash_tool(shell: Shell) -> ToolBinding:
    return ToolBinding(BASH, partial(_handle, shell), partial(review_command, shell))
