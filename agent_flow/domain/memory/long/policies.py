"""可以替换的长期记忆规则。存储和模型的接口在 application/ports/memory.py。"""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Protocol


class TokenCounter(Protocol):
    name: str
    def count(self, text: str) -> int: ...


@dataclass
class RoutingDecision:
    include: bool = True
    memory_type: str = "unclassified"
    tags: list[str] = field(default_factory=list)
    expires_at: float | None = None


class MemoryRouter(Protocol):
    """Synchronous rule-mode routing; async batch classifiers use processing.py."""
    def route(self, source: dict, candidate: dict) -> RoutingDecision: ...


class AcceptAllRouter:
    def route(self, source: dict, candidate: dict) -> RoutingDecision:
        return RoutingDecision()


class MemoryRetriever(Protocol):
    def rank(self, query: str, blocks: list[dict]) -> list[dict]: ...
