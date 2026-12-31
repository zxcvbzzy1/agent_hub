"""启动一次运行所需的内容。"""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any, Literal

from domain.run import PENDING

RunMode = Literal["react", "plan"]


@dataclass(frozen=True)
class RunRequest:
    run_id: str
    prompt: str
    lead_agent_id: str
    workspace_id: str
    owner_id: str
    mode: RunMode = "react"
    user_question: str = ""
    available_agent_ids: tuple[str, ...] = ()
    required_agent_ids: tuple[str, ...] = ()
    history: tuple[dict[str, Any], ...] = ()
    pinned_context: tuple[str, ...] = ()
    input_file_ids: tuple[str, ...] = ()
    memory_scope: dict[str, str] = field(default_factory=dict)
    memory_write_enabled: bool = False
    # {"all": 是否全部, "base_ids": 指定的知识库}，为 None 时不能查知识库。
    knowledge_scope: dict[str, Any] | None = None
    # 主智能体可以派发子会话；peer_conversations 是同一组里的其他会话，可以互相发消息，
    # 每项包含 conversation_id、title、running、lead，lead 表示是派发当前会话的来源会话。
    allow_dispatch: bool = False
    peer_conversations: tuple[dict[str, Any], ...] = ()

    def __post_init__(self):
        for name in ("run_id", "lead_agent_id", "workspace_id", "owner_id"):
            if not getattr(self, name):
                raise ValueError(f"缺少 {name}")
        if not self.prompt.strip() and not self.input_file_ids:
            raise ValueError("消息内容不能为空")
        if self.mode not in {"react", "plan"}:
            raise ValueError("mode 必须是 react 或 plan")

    def participants(self) -> list[str]:
        """除主智能体以外可以参与的智能体，点名的排在前面。"""
        others = dict.fromkeys([*self.required_agent_ids, *self.available_agent_ids])
        others.pop(self.lead_agent_id, None)
        return list(others)

    def to_record(self, *, workspace_path: str, project_path: str = "") -> dict[str, Any]:
        scope = None
        if self.memory_scope.get("user_id"):
            scope = {"user_id": self.memory_scope["user_id"], "room_id": "standalone",
                     "conversation_id": self.memory_scope.get("conversation_id") or self.run_id}
        return {
            "run_id": self.run_id, "owner_id": self.owner_id, "mode": self.mode, "prompt": self.prompt,
            "user_question": self.user_question or self.prompt, "lead_agent_id": self.lead_agent_id,
            "available_agent_ids": self.participants(),
            "required_agent_ids": [item for item in dict.fromkeys(self.required_agent_ids) if item != self.lead_agent_id],
            "history": list(self.history), "pinned_context": list(self.pinned_context),
            "input_file_ids": list(self.input_file_ids), "workspace_id": self.workspace_id,
            "workspace_path": workspace_path, "project_path": project_path or workspace_path, "memory_scope": scope,
            "memory_write_enabled": self.memory_write_enabled, "knowledge_scope": self.knowledge_scope,
            "allow_dispatch": self.allow_dispatch, "peer_conversations": list(self.peer_conversations),
            "status": PENDING, "plan": {}, "final": "",
            "started_at": None, "finished_at": None}
