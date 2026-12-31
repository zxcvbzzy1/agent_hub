"""工具的定义、调用上下文和结果。执行方式由应用层和基础设施决定。"""
from __future__ import annotations

import dataclasses
from collections.abc import Awaitable, Callable
from dataclasses import dataclass
from typing import TYPE_CHECKING, Any, Literal

from domain.permission import Permission

if TYPE_CHECKING:
    from domain.agent.agent import Agent

ToolField = Literal["system", "search", "memory", "human", "write_agent"]


@dataclass(frozen=True)
class Tool:
    """提供给模型的工具说明。"""

    name: str
    description: str
    field: ToolField | None = None
    input_schema: dict[str, Any] = dataclasses.field(default_factory=dict)
    metadata: dict[str, Any] = dataclasses.field(default_factory=dict)

    def to_dict(self) -> dict[str, Any]:
        return {"name": self.name, "description": self.description, "input_schema": self.input_schema,
                "metadata": self.metadata, "field": self.field}

    @property
    def event_prefix(self) -> str:
        """运行事件里的内部名称，例如 infra.system.recall.skill。"""
        scope = self.field.replace("_", ".") if self.field else "unknown"
        return f"infra.{scope}.{self.name.replace('_', '.')}"


@dataclass(frozen=True)
class ToolResult:
    success: bool
    respond: Any


class ToolError(Exception):
    """工具可以预期的失败，文字会原样返回给模型。"""


@dataclass(frozen=True)
class ToolContext:
    """一次工具调用所处的环境，随调用传递，不使用全局变量。"""

    agent: Agent
    run_id: str
    call_id: str
    publish: Callable[[str, dict[str, Any]], Awaitable[None]]


@dataclass(frozen=True)
class ReviewDecision:
    """执行前审核的结果。verdict 为 ask 时由用户决定，permissions 是用户可以在会话里记住的范围。"""

    verdict: Literal["allow", "reject", "ask"]
    reason: str = ""
    permissions: tuple[Permission, ...] = ()
