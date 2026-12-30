"""模型调用的测量结果，以及它们的保存和查询。"""
from __future__ import annotations

from dataclasses import dataclass
from typing import Any, Protocol

Record = dict[str, Any]


@dataclass
class CallMetrics:
    """一次模型调用的测量结果，由模型网关填写。没有测到或服务端没有返回的内容为 None，不用 0 代替。"""

    first_token_ms: float | None = None
    first_body_ms: float | None = None
    prompt_tokens: int | None = None
    cached_tokens: int | None = None
    output_tokens: int | None = None

    def restart(self) -> None:
        """重新发送请求时，丢弃上一次请求的结果。"""
        self.first_token_ms = self.first_body_ms = None
        self.prompt_tokens = self.cached_tokens = self.output_tokens = None

    def received(self, elapsed_ms: float, *, body: bool) -> None:
        """收到一个有效片段。只记录第一次。"""
        if self.first_token_ms is None:
            self.first_token_ms = elapsed_ms
        if body and self.first_body_ms is None:
            self.first_body_ms = elapsed_ms


class ModelCallLog(Protocol):
    def record(self, sample: Record) -> None:
        """在后台保存，不等待结果。失败只记日志，不影响任务。"""
        ...

    def samples(self, owner_id: str, since: float) -> list[Record]:
        """返回一个用户在 since 之后的调用。"""
        ...
