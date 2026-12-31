"""工具的说明、审核结果和执行结果。执行方式由应用层和基础设施决定。"""
from __future__ import annotations

import dataclasses
from dataclasses import dataclass
from typing import Any, Literal

from domain.permission import Permission

ToolField = Literal["system", "search", "memory", "human", "write_agent", "conversation"]

# 由系统决定是否提供的工具。组装智能体时按名称授予，所以名称放在这里。
ASK_USER_TOOL = "ask_user"
DELEGATE_TOOL = "delegate_agent"
LOAD_IMAGES_TOOL = "load_images"
MEMORY_TOOL = "manage_memory"
CREATION_TOOL = "create_agent"
SEARCH_KNOWLEDGE_TOOL, READ_KNOWLEDGE_TOOL = KNOWLEDGE_TOOLS = ("search_knowledge", "read_knowledge")
CREATE_CONVERSATION_TOOL, SEND_MESSAGE_TOOL, READ_CONVERSATION_TOOL = CONVERSATION_TOOLS = (
    "create_conversation", "send_conversation_message", "read_conversation")


@dataclass(frozen=True)
class Tool:
    """提供给模型的工具说明。"""

    name: str
    description: str
    field: ToolField | None = None
    input_schema: dict[str, Any] = dataclasses.field(default_factory=dict)
    metadata: dict[str, Any] = dataclasses.field(default_factory=dict)
    # False 表示由系统决定是否提供，不能分配给新智能体。
    assignable: bool = True
    # False 表示不能放进会话的审批名单：这些工具本来就要用户填写或确认内容。
    # 完全访问时 im_server 会直接创建智能体，不等用户确认。
    approval_configurable: bool = True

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
class ReviewDecision:
    """执行前审核的结果。verdict 为 ask 时由用户决定，permissions 是用户可以在会话里记住的范围。"""

    verdict: Literal["allow", "reject", "ask"]
    reason: str = ""
    permissions: tuple[Permission, ...] = ()
