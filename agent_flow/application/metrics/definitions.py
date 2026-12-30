"""页面上展示的指标。增加指标时，在 METRICS 里加一项定义，接口和前端都不需要改。

每个指标分两步计算：count 把一次调用变成几个计数，summarize 从累计的计数得到结果。
计数按小时相加后保存，所以打开页面的耗时和调用次数无关。
"""
from __future__ import annotations

from collections.abc import Callable
from dataclasses import dataclass
from typing import Any, Literal

from application.metrics import histogram
from application.ports.metrics import Counts


@dataclass(frozen=True)
class Value:
    value: float
    samples: int


@dataclass(frozen=True)
class Metric:
    """count 对不参与统计的调用返回空，summarize 没有样本时返回 None。

    修改 count 时把 version 加 1，下次启动会用已有的调用记录重新累计。
    """

    key: str
    label: str
    unit: Literal["percent", "ms"]
    better: Literal["higher", "lower"]
    description: str
    count: Callable[[dict[str, Any]], Counts]
    summarize: Callable[[Counts], Value | None]
    version: int = 1

    def describe(self) -> dict[str, str]:
        return {"key": self.key, "label": self.label, "unit": self.unit, "better": self.better,
                "description": self.description}


def count_cache(call: dict[str, Any]) -> Counts:
    """服务端没有返回命中数量的调用不参与。"""
    if call.get("cached_tokens") is None or not call.get("prompt_tokens"):
        return {}
    return {"samples": 1, "prompt": call["prompt_tokens"], "cached": call["cached_tokens"]}


def cache_hit_rate(counts: Counts) -> Value | None:
    """按 token 总数计算，长请求的权重更大。"""
    return Value(counts["cached"] / counts["prompt"], counts["samples"]) if counts else None


def count_first_token(call: dict[str, Any]) -> Counts:
    """失败的调用不参与。"""
    if call.get("first_token_ms") is None or call.get("status") == "failed":
        return {}
    return {histogram.bucket(call["first_token_ms"]): 1}


def first_token_p95(counts: Counts) -> Value | None:
    value = histogram.quantile(counts, 0.95)
    return None if value is None else Value(value, sum(counts.values()))


METRICS = (
    Metric("cache_hit_rate", "缓存命中率", "percent", "higher", "命中提示词缓存的输入 token 占全部输入 token 的比例",
           count_cache, cache_hit_rate),
    Metric("ttft", "首 token 时间 P95", "ms", "lower",
           f"从发出请求到收到第一个片段，95% 的调用不超过这个时间。估算值，误差不超过 {histogram.ERROR:.0%}",
           count_first_token, first_token_p95),
)
