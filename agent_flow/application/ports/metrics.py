"""模型调用的测量结果，以及它们的保存和查询。"""
from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass, field
from typing import Any, Protocol

Record = dict[str, Any]
# 一个指标的计数。名称由指标自己定义，不能包含点号。
Counts = dict[str, int]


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


@dataclass
class CallStats:
    """一组调用的累计计数，可以直接相加。"""

    calls: int = 0
    counts: dict[str, Counts] = field(default_factory=dict)

    def add(self, other: CallStats) -> None:
        self.calls += other.calls
        for metric, counts in other.counts.items():
            total = self.counts.setdefault(metric, {})
            for name, number in counts.items():
                total[name] = total.get(name, 0) + number


@dataclass(frozen=True)
class HourlyStats:
    """一个模型在一小时内的累计。hour 是这一小时的开始时间。"""

    model: str
    hour: int
    stats: CallStats


class ModelCallStore(Protocol):
    def save(self, call: Record, stats: CallStats) -> None:
        """在后台保存一次调用，并累计到所在的小时。不等待结果，失败只记日志。"""
        ...

    def hourly(self, owner_id: str, since: float) -> list[HourlyStats]:
        """返回一个用户在 since 之后每小时的累计。"""
        ...

    def rebuild(self, version: str, measure: Callable[[Record], CallStats]) -> None:
        """累计的版本和 version 不同时，用全部调用记录重新累计。"""
        ...
