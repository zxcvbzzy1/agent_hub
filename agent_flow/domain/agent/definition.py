"""智能体的定义：创建规则、归属和可见性。"""
from __future__ import annotations

from dataclasses import dataclass, field, replace
from typing import Any, Literal

AgentType = Literal["executor", "planner"]
ModelKind = Literal["llm", "vlm"]

DEFAULT_PLANNER_ID = "default_planner"
DEFAULT_EXECUTOR_ID = "default_executor"
# 新会话默认使用的助手，可以创建智能体和会话。
ASSISTANT_ID = "agenthub_assistant"
BUILTIN_AGENT_IDS = frozenset({DEFAULT_PLANNER_ID, DEFAULT_EXECUTOR_ID, ASSISTANT_ID})

DANGER_POLICIES = ("reject", "confirm")
AUTO_CONFIRM = ("ask", "approve", "reject")
REVIEWS = ("allow", "ask")
_SYSTEM_METADATA = ("owner_user_id", "visibility")


@dataclass(frozen=True)
class AgentDefinition:
    agent_id: str
    name: str
    agent_type: AgentType
    context_id: str
    role_prompt: str = ""
    metadata: dict[str, Any] = field(default_factory=dict)
    created_at: float | None = None
    updated_at: float | None = None

    def __post_init__(self):
        if not self.name.strip():
            raise ValueError("Agent 名称不能为空")
        if self.agent_type not in {"executor", "planner"}:
            raise ValueError("agent_type 必须是 executor 或 planner")
        if self.model_kind not in {"llm", "vlm"}:
            raise ValueError("model_kind 必须是 llm 或 vlm")
        if self.model_kind == "vlm" and self.agent_type != "executor":
            raise ValueError("VLM 仅支持 Executor")
        validate_tool_settings(self.tool_settings)

    @classmethod
    def from_record(cls, record: dict[str, Any]) -> AgentDefinition:
        return cls(**{key: record[key] for key in (
            "agent_id", "name", "agent_type", "context_id", "role_prompt", "metadata", "created_at", "updated_at")
            if key in record})

    def to_record(self) -> dict[str, Any]:
        return {"agent_id": self.agent_id, "name": self.name, "agent_type": self.agent_type,
                "context_id": self.context_id, "role_prompt": self.role_prompt, "metadata": dict(self.metadata)}

    @property
    def model_kind(self) -> ModelKind:
        return self.metadata.get("model_kind", "llm")

    @property
    def description(self) -> str:
        return self.metadata.get("description", "")

    @property
    def owner_id(self) -> str:
        return self.metadata.get("owner_user_id", "")

    @property
    def tool_settings(self) -> dict[str, Any]:
        return self.metadata.get("tool_settings") or {}

    @property
    def builtin(self) -> bool:
        return self.agent_id in BUILTIN_AGENT_IDS

    def visible_to(self, user_id: str) -> bool:
        return self.metadata.get("visibility") == "public" or not self.owner_id or self.owner_id == user_id

    def editable_by(self, user_id: str) -> bool:
        return not self.builtin and bool(self.owner_id) and self.owner_id == user_id

    def edited(self, *, name: str | None = None, role_prompt: str | None = None,
               metadata: dict[str, Any] | None = None) -> AgentDefinition:
        """归属和可见性由系统维护，不能通过编辑改变。"""
        merged = dict(self.metadata)
        if metadata is not None:
            merged.update({key: value for key, value in metadata.items() if key not in _SYSTEM_METADATA})
        return replace(self, name=self.name if name is None else name.strip(),
                       role_prompt=self.role_prompt if role_prompt is None else role_prompt, metadata=merged)


def validate_tool_settings(settings: dict[str, Any]) -> None:
    bash = settings.get("bash") or {}
    if bash.get("danger_policy", "confirm") not in DANGER_POLICIES:
        raise ValueError("danger_policy 必须是 reject 或 confirm")
    if bash.get("auto_confirm", "ask") not in AUTO_CONFIRM:
        raise ValueError("auto_confirm 必须是 ask、approve 或 reject")
    # 没有填写时都是 allow：无法解析的命令、部署、修改工作目录以外的文件。
    for tool, name in (("bash", "unparsed"), ("deploy", "review"), ("file", "outside")):
        if (settings.get(tool) or {}).get(name, "allow") not in REVIEWS:
            raise ValueError(f"{tool}.{name} 必须是 allow 或 ask")
