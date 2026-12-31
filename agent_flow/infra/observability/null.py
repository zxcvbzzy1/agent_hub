"""没有配置监控地址时使用，什么也不记录。"""
from __future__ import annotations

from contextlib import nullcontext
from typing import Any


class NullSpan:
    def finish(self, output: Any = None, *, success: bool = True, usage: dict[str, int] | None = None) -> None:
        pass


class NullObserver:
    def run(self, record: dict[str, Any]):
        return nullcontext(NullSpan())

    def agent(self, agent: Any, phase: str):
        return nullcontext(NullSpan())

    def tool(self, agent: Any, name: str, arguments: dict[str, Any]):
        return nullcontext(NullSpan())

    def generation(self, agent: Any, role: str, model: str, messages: list[dict[str, Any]]):
        return nullcontext(NullSpan())

    def close(self) -> None:
        pass
