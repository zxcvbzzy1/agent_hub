from __future__ import annotations

from pathlib import Path
from typing import Any

from im_backend.infra.agent_flow_bridge.pathing import ensure_agent_flow_path
from im_backend.infra.env import load_backend_env

load_backend_env()
ensure_agent_flow_path()

from application.events.bridge import FrontendEventBridge  # type: ignore  # noqa: E402
from application.events.human_confirmation import HumanConfirmationService  # type: ignore  # noqa: E402
from application.services.agents import AgentFactoryService  # type: ignore  # noqa: E402
from application.services.contexts import ContextService  # type: ignore  # noqa: E402
from application.services.conversations import ConversationService as RuntimeConversationService  # type: ignore  # noqa: E402
from application.services.events import EventStreamService  # type: ignore  # noqa: E402
from application.services.runs import RunOrchestrationService  # type: ignore  # noqa: E402
from application.services.tools import ToolRegistryService  # type: ignore  # noqa: E402
from bootstrap.long_memory import build_long_memory  # type: ignore  # noqa: E402
from domain.runtime_hooks import (  # type: ignore  # noqa: E402
    register_human_approval_provider,
    register_run_context_provider,
    register_tool_event_observer,
)
from infra.agent_capabilities import NativeAgentCapabilities  # type: ignore  # noqa: E402
from infra.config import factory, llm_client  # type: ignore  # noqa: E402
from infra.context.runtime import clarify_invalid_replan  # type: ignore  # noqa: E402
from infra.runtime import RedisRuntime  # type: ignore  # noqa: E402
from infra.tool.catalog import EventToolCatalog  # type: ignore  # noqa: E402
from domain.memory.long.models import MemoryScope
from im_backend.infra.storage.memory import MemoryManagementRepository
from im_backend.infra.agent_flow_bridge.runtime_options import IMAgentFactoryService, IMRunMemoryCoordinator


class AgentFlowBridge:
    """Convenience facade around agent_flow services.

    im_backend may import stable agent_flow domain/application/infra modules
    directly; this facade remains useful for shared container setup and common
    runtime calls.
    """

    def __init__(self, *, store, repo_root: str | Path, runtime=None) -> None:
        self._store = store
        self._root_dir = Path(repo_root).resolve()
        self.events = EventStreamService(self._store, runtime or RedisRuntime())
        self.runtime = self.events.runtime
        self.frontend_bridge = FrontendEventBridge(self.events, factory)
        self.human_confirmations = HumanConfirmationService(self.events)
        register_tool_event_observer(self.frontend_bridge)
        register_human_approval_provider(self.human_confirmations)
        register_run_context_provider(self.frontend_bridge)
        self.tools = ToolRegistryService(self._store, self._root_dir / "agent_flow", EventToolCatalog())
        self.contexts = ContextService(self._store)
        self.agents = IMAgentFactoryService(
            self._store,
            self.contexts,
            llm_client,
            self.events,
            capabilities=NativeAgentCapabilities(),
        )
        self.memory_management_repository = MemoryManagementRepository(self._store)
        self.long_memory = build_long_memory(self._store, self._root_dir / "agent_flow" / "store",
            settings_loader=self.memory_management_repository.get_settings, runtime=self.runtime)
        self.runs = RunOrchestrationService(
            self._store,
            self.agents,
            self.contexts,
            self.events,
            self.frontend_bridge,
            long_memory=self.long_memory,
            memory_coordinator=IMRunMemoryCoordinator(self.long_memory, self._store, self.events),
            on_invalid_replan=clarify_invalid_replan,
        )
        # agent_flow 侧的 runtime 会话服务，与 im_backend 的 ConversationService 同名，用别名区分。
        self.conversations = RuntimeConversationService(self._store, self.runtime, long_memory=self.long_memory)

    @property
    def store(self):
        return self._store

    def list_agents(self) -> list[dict[str, Any]]:
        return self.agents.list_agents()

    def list_tools(self) -> list[dict[str, Any]]:
        return self.tools.list_tools()

    def list_contexts(self) -> list[dict[str, Any]]:
        return self.contexts.list_contexts()

    def get_context_record(self, context_id: str) -> dict[str, Any] | None:
        return self.contexts.get_context(context_id)

    def context_exists(self, context_id: str) -> bool:
        return self.get_context_record(context_id) is not None

    def agent_exists(self, agent_id: str) -> bool:
        return self.get_agent_record(agent_id) is not None

    def create_context_from_engine(
        self,
        *,
        kind: str,
        name: str,
        engine,
        context_id: str | None = None,
        metadata: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        record = self.contexts.create_context_from_engine(
            kind=kind,
            name=name,
            engine=engine,
            context_id=context_id,
        )
        if metadata:
            self._store.update_one(
                "contexts",
                {"context_id": record["context_id"]},
                {"metadata": metadata},
            )
            record = self.contexts.get_context(record["context_id"]) or record
        return record

    def get_agent_record(self, agent_id: str) -> dict[str, Any] | None:
        return self.agents.get_agent_record(agent_id)

    def get_agent(self, agent_id: str):
        return self.agents.get_agent(agent_id)

    def ensure_agent_exists(self, agent_id: str) -> dict[str, Any]:
        record = self.get_agent_record(agent_id)
        if record is None:
            raise KeyError(f"Agent 不存在: {agent_id}")
        return record

    def create_agent(
        self,
        *,
        name: str,
        agent_type: str = "executor",
        context_id: str = "default_executor",
        role_prompt: str = "",
        metadata: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        return self.agents.create_agent(
            name=name,
            agent_type=agent_type,
            context_id=context_id,
            role_prompt=role_prompt,
            metadata=metadata or {},
        )

    def update_agent(
        self,
        agent_id: str,
        *,
        name: str | None = None,
        role_prompt: str | None = None,
        metadata: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        return self.agents.update_agent(
            agent_id,
            name=name,
            role_prompt=role_prompt,
            metadata=metadata,
        )

    def create_agent_from_instance(
        self,
        *,
        agent,
        agent_type: str | None = None,
        context_id: str | None = None,
        metadata: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        if context_id and self.context_exists(context_id):
            agent_type = agent_type or ("planner" if type(agent).__name__ == "PlanAgent" else "executor")
            if agent_type not in {"planner", "executor"}:
                raise ValueError("agent_type 必须是 planner 或 executor")
            record = {
                "agent_id": agent.id,
                "name": agent.name,
                "agent_type": agent_type,
                "context_id": context_id,
                "role_prompt": rp if isinstance(rp := getattr(agent, "_role_prompt", ""), str) else "",
                "metadata": {
                    "description": getattr(agent, "description", ""),
                    "imported_agent_class": type(agent).__name__,
                    **(metadata or {}),
                },
            }
            self._store.update_one("agents", {"agent_id": agent.id}, record, upsert=True)
            agent._llm = self.agents._build_llm(record)
            self.agents._agents[agent.id] = agent
            return record
        return self.agents.create_agent_from_instance(
            agent=agent,
            agent_type=agent_type,
            context_id=context_id,
            metadata=metadata or {},
        )

    async def delete_agent(self, agent_id: str) -> dict[str, Any]:
        return await self.agents.delete_agent(agent_id)

    def create_runtime_conversation(self, *, title: str, metadata: dict[str, Any]) -> dict[str, Any]:
        return self.conversations.create_conversation(title=title, metadata=metadata)

    async def add_runtime_message(
        self,
        *,
        conversation_id: str,
        role: str,
        content: str,
        metadata: dict[str, Any] | None = None,
    ) -> dict[str, Any]:
        return await self.conversations.add_message(
            conversation_id=conversation_id,
            role=role,
            content=content,
            metadata=metadata or {},
        )

    async def create_run(
        self,
        *,
        prompt: str,
        mode: str,
        executor_agent_id: str | None = None,
        planner_agent_id: str = "default_planner",
        executor_agent_ids: list[str] | None = None,
        context_id: str = "default_step",
        max_replan_rounds: int = 3,
        conversation_id: str | None = None,
        message_id: str | None = None,
        auto_start: bool = True,
        pinned_context: list[str] | None = None,
        scope_id: str | None = None,
        im_conversation_id: str = "",
        source_message_id: str = "",
        memory_scope: MemoryScope | None = None,
        user_question: str | None = None,
    ) -> dict[str, Any]:
        return await self.runs.create_run(
            prompt=prompt,
            mode=mode,
            executor_agent_id=executor_agent_id,
            planner_agent_id=planner_agent_id,
            executor_agent_ids=executor_agent_ids or [],
            context_id=context_id,
            max_replan_rounds=max_replan_rounds,
            conversation_id=conversation_id,
            message_id=message_id,
            auto_start=auto_start,
            pinned_context=pinned_context or [],
            scope_id=scope_id,
            im_conversation_id=im_conversation_id,
            source_message_id=source_message_id,
            memory_scope=memory_scope,
            user_question=user_question,
        )

    async def cancel_run(self, run_id: str) -> dict[str, Any]:
        return await self.runs.cancel_run(run_id)

    async def list_run_events(self, run_id: str) -> list[dict[str, Any]]:
        return await self.events.list_events(run_id)

    def register_agent_runtime_scope(self, agent_id: str, scope_id: str) -> None:
        self.frontend_bridge.register_agent_run(agent_id, scope_id)

    def unregister_agent_runtime_scope(self, agent_id: str, scope_id: str) -> None:
        self.frontend_bridge.unregister_agent_run(agent_id, scope_id)
