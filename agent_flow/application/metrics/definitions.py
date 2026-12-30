"""页面上展示的指标。增加指标时，在 METRICS 里加一项定义，接口和前端都不需要改。"""
from __future__ import annotations

import math
from collections.abc import Callable, Sequence
from dataclasses import dataclass
from typing import Any, Literal

Calls = Sequence[dict[str, Any]]


@dataclass(frozen=True)
class Value:
    value: float
    samples: int


@dataclass(frozen=True)
class Metric:
    """summarize 计算一组调用的结果，没有可用的样本时返回 None。"""

    key: str
    label: str
    unit: Literal["percent", "ms"]
    better: Literal["higher", "lower"]
    description: str
    summarize: Callable[[Calls], Value | None]

    def describe(self) -> dict[str, str]:
        return {"key": self.key, "label": self.label, "unit": self.unit, "better": self.better,
                "description": self.description}


def cache_hit_rate(calls: Calls) -> Value | None:
    """按 token 总数计算，长请求的权重更大。服务端没有返回命中数量的调用不参与。"""
    rows = [item for item in calls if item.get("cached_tokens") is not None and item.get("prompt_tokens")]
    if not rows:
        return None
    return Value(sum(item["cached_tokens"] for item in rows) / sum(item["prompt_tokens"] for item in rows), len(rows))


def first_token_p95(calls: Calls) -> Value | None:
    """95% 的调用不超过这个时间。失败的调用不参与。"""
    values = sorted(item["first_token_ms"] for item in calls
                    if item.get("first_token_ms") is not None and item.get("status") != "failed")
    return Value(values[math.ceil(len(values) * 0.95) - 1], len(values)) if values else None


METRICS = (
    Metric("cache_hit_rate", "缓存命中率", "percent", "higher", "命中提示词缓存的输入 token 占全部输入 token 的比例",
           cache_hit_rate),
    Metric("ttft", "首 token 时间 P95", "ms", "lower", "从发出请求到收到第一个片段，95% 的调用不超过这个时间",
           first_token_p95),
)
