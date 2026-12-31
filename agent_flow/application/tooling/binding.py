"""把工具说明、执行函数和审核规则绑在一起，以及一次调用所处的环境。"""
from __future__ import annotations

from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from typing import Any

from domain.agent.agent import Agent
from domain.tool import ReviewDecision, Tool


@dataclass(frozen=True)
class ToolContext:
    """一次工具调用所处的环境，随调用传递，不使用全局变量。"""

    agent: Agent
    run_id: str
    call_id: str
    publish: Callable[[str, dict[str, Any]], Awaitable[None]]


ToolHandler = Callable[[ToolContext, dict[str, Any]], Awaitable[Any]]
ToolReview = Callable[[Agent, dict[str, Any]], ReviewDecision]


@dataclass(frozen=True)
class ToolBinding:
    """工具说明、执行函数和执行前的审核规则。"""

    tool: Tool
    handler: ToolHandler
    review: ToolReview | None = None
