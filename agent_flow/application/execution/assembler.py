"""按定义组装一次运行专用的智能体。"""
from __future__ import annotations

import uuid
from collections.abc import Sequence
from dataclasses import asdict
from typing import Any, Protocol

from application.execution.compaction import ContextCompactor
from domain.agent.agent import Agent, RunScope
from domain.agent.definition import DEFAULT_EXECUTOR_ID, AgentDefinition
from domain.agent.plan.providers import ChildConversationsProvider, DelegatesProvider
from domain.agent.prompts import DELEGATION_GUIDE, DISPATCH_GUIDE, TEMPORARY_ROLE
from domain.context.context import ContextEngine
from domain.context.providers import ContextProvider
from domain.knowledge.providers import KnowledgeProvider
from domain.memory.long.providers import MemoryDocumentProvider

DELEGATE_TOOL = "delegate_agent"
LOAD_IMAGES_TOOL = "load_images"
MEMORY_TOOL = "manage_memory"
CREATION_TOOL = "create_agent"
CONVERSATION_TOOLS = ("create_conversation", "send_conversation_message", "read_conversation")
KNOWLEDGE_TOOLS = ("search_knowledge", "read_knowledge")
MAX_REQUIRED_REMINDERS = 2
TEMPORARY_KINDS = {"react": "llm", "vlm": "vlm"}


class ContextBuilder(Protocol):
    def build_engine(self, context_id: str) -> ContextEngine: ...

    def build_for(self, definition: AgentDefinition, owner_id: str) -> ContextEngine: ...


def _insert_after_tools(agent: Agent, provider: ContextProvider) -> None:
    providers = agent.context_engine.providers
    position = next((index + 1 for index, item in enumerate(providers) if item.name == "available_tools"), 0)
    providers.insert(position, provider)


class AgentAssembler:
    def __init__(self, contexts: ContextBuilder, compactor: ContextCompactor):
        self._contexts, self._compactor = contexts, compactor

    def build(self, definition: AgentDefinition, run: RunScope, *, history: Sequence[dict[str, Any]] = (),
              parent: Agent | None = None, lead: bool = False) -> Agent:
        """用户创建的智能体。被别人请来时传入 parent，它不能再请别人。lead 表示由它直接带队完成任务。"""
        agent = Agent(definition, self._contexts.build_for(definition, run.owner_id), run,
                      parent_agent_id=parent.id if parent else "")
        agent.states["pinned_context"] = list(run.pinned_context)
        for provider in agent.context_engine.providers:
            if isinstance(provider, MemoryDocumentProvider):
                provider.content = run.memory.content
        if run.memory_enabled:
            agent.grant_tools(MEMORY_TOOL)
        for message in history:
            role = "用户" if message.get("role") == "user" else message.get("name") or "Agent"
            agent.memory.store("agent_history", "dialogue", f"### 历史消息\n{role}：{message.get('content', '')}")
        self._finish(agent, creation=lead and definition.agent_id != DEFAULT_EXECUTOR_ID)
        return agent

    def build_temporary(self, kind: str, parent: Agent) -> Agent:
        """临时智能体不继承聊天历史、固定上下文和长期记忆，始终使用默认顺序，工具不超过请它的智能体。"""
        definition = AgentDefinition(
            agent_id=f"delegate_{uuid.uuid4().hex}", name=f"{parent.name} / {kind}", agent_type="executor",
            context_id=DEFAULT_EXECUTOR_ID, role_prompt=TEMPORARY_ROLE,
            metadata={"model_kind": TEMPORARY_KINDS[kind], "tool_settings": parent.definition.tool_settings})
        agent = Agent(definition, self._contexts.build_engine(definition.context_id), parent.run,
                      parent_agent_id=parent.id, temporary=True)
        agent.restrict_tools(set(parent.tool_names()))
        self._finish(agent)
        return agent

    def _finish(self, agent: Agent, *, creation: bool = False) -> None:
        """创建工具只留给带队的智能体。默认执行者的工具范围包含所有分类，所以要单独排除。"""
        excluded = {DELEGATE_TOOL, LOAD_IMAGES_TOOL, *KNOWLEDGE_TOOLS, *CONVERSATION_TOOLS}
        if not creation:
            excluded.add(CREATION_TOOL)
        agent.restrict_tools(set(agent.tool_names()) - excluded)
        if agent.run.knowledge and agent.agent_type == "executor":
            self._allow_knowledge(agent)
        if agent.visual:
            agent.grant_tools(LOAD_IMAGES_TOOL)
        self._compactor.bind(agent)

    @staticmethod
    def _allow_knowledge(agent: Agent) -> None:
        """只给执行者开放。会话没有选择知识库，或者里面还没有资料时，看不到这些工具。"""
        agent.grant_tools(*KNOWLEDGE_TOOLS)
        agent.states["knowledge"] = [asdict(item) for item in agent.run.knowledge]
        _insert_after_tools(agent, KnowledgeProvider())

    @staticmethod
    def allow_dispatch(agent: Agent, children: Sequence[dict[str, Any]]) -> None:
        """只给主智能体开放。children 是当前会话已经派发的子会话。"""
        agent.grant_tools(*CONVERSATION_TOOLS)
        agent.states["child_conversations"] = [dict(item) for item in children]
        _insert_after_tools(agent, ChildConversationsProvider())
        agent.guides.append(DISPATCH_GUIDE)

    @staticmethod
    def allow_delegation(agent: Agent) -> None:
        """只给主智能体开放。可选对象写进上下文，规则写进角色提示词。"""
        agent.grant_tools(DELEGATE_TOOL)
        scope = agent.delegation
        agent.states["delegates"] = [
            {"agent_id": item.agent_id, "name": item.name, "description": item.description,
             "required": item.agent_id in scope.required} for item in scope.available.values()]
        _insert_after_tools(agent, DelegatesProvider())
        agent.guides.append(DELEGATION_GUIDE)

        reminders = 0

        def check() -> str | None:
            nonlocal reminders
            missing = scope.missing()
            # 提醒两次后仍不调用，就接受模型的结果，避免一直循环。
            if not missing or reminders >= MAX_REQUIRED_REMINDERS:
                return None
            reminders += 1
            names = "、".join(f"{item.name}（agent_id: {item.agent_id}）" for item in missing)
            return f"用户点名的智能体还没有参与：{names}。请先用 delegate_agent 请它们完成相应部分，再给出最终结果。"
        agent.completion_check = check
