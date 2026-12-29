"""上下文配置的管理。"""
from __future__ import annotations

import copy
import uuid
from typing import Any

from application.contexts.factory import ContextEngineFactory
from application.contexts.templates import CATALOG, context_template, normalize_providers
from application.ports.repositories import AgentRepository, ContextRepository
from domain.context.context import ContextEngine

DEFAULT_KINDS = ("executor", "planner", "step")
DEFAULT_CONTEXT_IDS = frozenset(f"default_{kind}" for kind in DEFAULT_KINDS)


class ContextService:
    def __init__(self, contexts: ContextRepository, agents: AgentRepository, factory: ContextEngineFactory):
        self._contexts, self._agents, self._factory = contexts, agents, factory

    def ensure_defaults(self) -> None:
        for kind in DEFAULT_KINDS:
            if self._contexts.get(f"default_{kind}") is None:
                self.create(kind=kind, name=f"Default {kind}", context_id=f"default_{kind}",
                            provider_config=context_template(kind))

    @staticmethod
    def catalog() -> dict[str, Any]:
        return {**copy.deepcopy(CATALOG), "templates": {kind: context_template(kind) for kind in DEFAULT_KINDS}}

    def create(self, *, kind: str, name: str, provider_config: list[dict[str, Any]], context_id: str = "",
               owner_id: str = "") -> dict[str, Any]:
        record = {"context_id": context_id or str(uuid.uuid4()), "kind": kind, "name": name, "owner_id": owner_id,
                  "provider_config": self._normalized(kind, provider_config)}
        self._factory.build(record)  # 保存前先确认配置可用。
        return self._view(self._contexts.save(record))

    def list(self, user_id: str) -> list[dict[str, Any]]:
        return [self._view(item) for item in self._contexts.list() if item.get("owner_id", "") in {"", user_id}]

    def get(self, context_id: str) -> dict[str, Any]:
        record = self._contexts.get(context_id)
        if record is None:
            raise KeyError(f"上下文不存在: {context_id}")
        return self._view(record)

    def build_engine(self, context_id: str) -> ContextEngine:
        return self._factory.build(self.get(context_id))

    def update_providers(self, context_id: str, provider_config: list[dict[str, Any]]) -> dict[str, Any]:
        record = self._contexts.get(context_id)
        if record is None:
            raise KeyError(f"上下文不存在: {context_id}")
        record = {**record, "provider_config": self._normalized(record["kind"], provider_config)}
        self._factory.build(record)
        return self._view(self._contexts.save(record))

    def delete(self, context_id: str) -> int:
        if context_id in DEFAULT_CONTEXT_IDS:
            raise ValueError("默认上下文不允许删除")
        if self._agents.uses_context(context_id):
            raise ValueError("上下文仍被智能体使用")
        return self._contexts.delete(context_id)

    @staticmethod
    def _normalized(kind: str, config: list[dict[str, Any]]) -> list[dict[str, Any]]:
        if not config:
            raise ValueError("provider_config 不能为空")
        return copy.deepcopy(config) if kind == "step" else normalize_providers(config)

    @staticmethod
    def _view(record: dict[str, Any]) -> dict[str, Any]:
        enabled = [item for item in record.get("provider_config", []) if item.get("enabled", True) is not False]
        return {**record, "provider_count": len(enabled),
                "provider_names": [item.get("provider_id", "") for item in enabled]}
