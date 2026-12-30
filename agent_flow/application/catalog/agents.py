"""智能体的管理。只有创建者可以修改，内置智能体不能修改。"""
from __future__ import annotations

import uuid
from collections.abc import Awaitable, Callable
from typing import Any

from application.contexts.service import ContextService
from application.contexts.templates import AGENT_FIELDS, context_template, selected_tools, with_tools
from application.ports.repositories import AgentRepository
from domain.agent.definition import (
    ASSISTANT_ID,
    BUILTIN_AGENT_IDS,
    DEFAULT_EXECUTOR_ID,
    DEFAULT_PLANNER_ID,
    AgentDefinition,
)
from domain.agent.prompts import ASSISTANT_ROLE
from domain.context.providers import ToolCatalog

AGENT_HISTORY_LIMIT = 35
_BUILTINS = (AgentDefinition(DEFAULT_PLANNER_ID, "默认任务编排者", "planner", "default_planner"),
             AgentDefinition(DEFAULT_EXECUTOR_ID, "默认执行者", "executor", "default_executor"))
# 助手有全部工具，所以有外部影响的操作都要用户确认。这里没有自动通过的设置，用户也不能修改。
_ASSISTANT = AgentDefinition(ASSISTANT_ID, "AgentHub 助手", "executor", "default_executor", ASSISTANT_ROLE, {
    "description": "直接处理任务，需要时创建智能体和会话",
    "tool_settings": {"bash": {"danger_policy": "confirm", "auto_confirm": "ask", "unparsed": "ask"},
                      "deploy": {"review": "ask"}, "file": {"outside": "ask"}}})


class AgentCatalogService:
    def __init__(self, agents: AgentRepository, contexts: ContextService, tools: ToolCatalog):
        self._agents, self._contexts, self._tools = agents, contexts, tools

    def ensure_defaults(self) -> None:
        self._contexts.ensure_defaults()
        for definition in _BUILTINS:
            if self._agents.get(definition.agent_id) is None:
                self._agents.save(definition.to_record())
        # 设置以代码为准，每次启动都更新。
        self._agents.save(_ASSISTANT.to_record())

    # ── 查询 ─────────────────────────────────────────────────────

    def definition(self, agent_id: str) -> AgentDefinition:
        record = self._agents.get(agent_id)
        if record is None:
            raise KeyError(f"Agent 不存在: {agent_id}")
        return AgentDefinition.from_record(record)

    def visible(self, agent_id: str, user_id: str) -> AgentDefinition:
        definition = self.definition(agent_id)
        if not definition.visible_to(user_id):
            raise KeyError(f"Agent 不存在: {agent_id}")
        return definition

    def list(self, user_id: str) -> list[dict[str, Any]]:
        definitions = map(AgentDefinition.from_record, self._agents.list())
        return [self._view(item) for item in definitions if item.visible_to(user_id)]

    def get(self, agent_id: str, user_id: str) -> dict[str, Any]:
        return self._view(self.visible(agent_id, user_id))

    def tools(self) -> list[dict[str, Any]]:
        return [{"name": tool.name, "description": tool.description, "field": tool.field or "",
                 "input_schema": tool.input_schema} for tool in self._tools.tools()]

    # ── 修改 ─────────────────────────────────────────────────────

    def create(self, *, user_id: str, name: str, agent_type: str = "executor", role_prompt: str = "",
               metadata: dict[str, Any] | None = None, tool_names: list[str] | None = None,
               tool_fields: list[str] | None = None, agent_id: str = "") -> dict[str, Any]:
        """agent_id 由调用方指定时，重复创建返回已有的智能体。"""
        if not user_id:
            raise ValueError("缺少创建者")
        if agent_id and (existing := self._agents.get(agent_id)):
            found = AgentDefinition.from_record(existing)
            if not found.editable_by(user_id):
                raise ValueError("智能体编号已被使用")
            return self._view(found)
        agent_id = agent_id or str(uuid.uuid4())
        # 先校验定义，避免留下没有智能体使用的上下文。
        definition = AgentDefinition(agent_id, name.strip(), agent_type, f"{agent_id}_context", role_prompt,
                                     {**(metadata or {}), "owner_user_id": user_id, "visibility": "private"})
        chosen = agent_type == "executor" and bool(tool_names or tool_fields)
        self._check_tools(tool_names or [])
        config = context_template(agent_type, fields=(tool_fields or []) if chosen else AGENT_FIELDS,
                                  tools=tool_names if chosen else None, history_limit=AGENT_HISTORY_LIMIT)
        self._contexts.create(kind=agent_type, name=f"{definition.name} 上下文", provider_config=config,
                              context_id=definition.context_id, owner_id=user_id)
        return self._view(AgentDefinition.from_record(self._agents.save(definition.to_record())))

    def update(self, agent_id: str, *, user_id: str, name: str | None = None, role_prompt: str | None = None,
               metadata: dict[str, Any] | None = None, tool_names: list[str] | None = None,
               tool_fields: list[str] | None = None) -> dict[str, Any]:
        definition = self._editable(agent_id, user_id).edited(name=name, role_prompt=role_prompt, metadata=metadata)
        if (tool_names is not None or tool_fields is not None) and definition.agent_type == "executor":
            self._check_tools(tool_names or [])
            current = self._contexts.get(definition.context_id)["provider_config"]
            self._contexts.update_providers(definition.context_id,
                                            with_tools(current, fields=tool_fields or [], tools=tool_names or []))
        return self._view(AgentDefinition.from_record(self._agents.save(definition.to_record())))

    async def delete(self, agent_id: str, *, user_id: str, delete_runs: Callable[[str], Awaitable[int]]) -> dict[str, Any]:
        definition = self._editable(agent_id, user_id)
        runs = await delete_runs(agent_id)
        self._agents.delete(agent_id)
        self._contexts.forget_agent(agent_id)
        try:
            contexts = self._contexts.delete(definition.context_id)
        except ValueError:
            contexts = 0  # 上下文是共用的，保留。
        return {"deleted": True, "agent_id": agent_id, "stats": {"agents": 1, "runs": runs, "contexts": contexts}}

    # ── 工具配置 ─────────────────────────────────────────────────

    def tool_settings(self, agent_id: str, user_id: str) -> dict[str, Any]:
        return self.visible(agent_id, user_id).tool_settings

    def save_tool_settings(self, agent_id: str, user_id: str, settings: dict[str, Any]) -> dict[str, Any]:
        definition = self._editable(agent_id, user_id)
        merged = {**definition.tool_settings, **settings}
        self._agents.save(definition.edited(metadata={"tool_settings": merged}).to_record())
        return merged

    # ── 上下文的顺序和开关 ───────────────────────────────────────

    def context_layout(self, agent_id: str, user_id: str) -> dict[str, Any]:
        return self._contexts.layout(self.visible(agent_id, user_id), user_id)

    def save_context_layout(self, agent_id: str, user_id: str, items: list[dict[str, Any]]) -> dict[str, Any]:
        """只影响这个用户自己的任务，所以内置智能体也可以设置。"""
        if not user_id:
            raise ValueError("缺少用户")
        return self._contexts.save_layout(self.visible(agent_id, user_id), user_id, items)

    def reset_context_layout(self, agent_id: str, user_id: str) -> dict[str, Any]:
        return self._contexts.reset_layout(self.visible(agent_id, user_id), user_id)

    def _editable(self, agent_id: str, user_id: str) -> AgentDefinition:
        definition = self.visible(agent_id, user_id)
        if agent_id in BUILTIN_AGENT_IDS:
            raise ValueError("默认 Agent 不允许修改")
        if not definition.editable_by(user_id):
            raise ValueError("只能修改自己创建的 Agent")
        return definition

    def _check_tools(self, names: list[str]) -> None:
        unknown = set(names) - {tool.name for tool in self._tools.tools()}
        if unknown:
            raise ValueError(f"工具不存在: {', '.join(sorted(unknown))}")

    def _view(self, definition: AgentDefinition) -> dict[str, Any]:
        try:
            selection = selected_tools(self._contexts.get(definition.context_id)["provider_config"])
        except KeyError:
            selection = {"tool_fields": [], "tool_names": []}
        return {**definition.to_record(), **selection, "created_at": definition.created_at,
                "updated_at": definition.updated_at, "builtin": definition.builtin}
