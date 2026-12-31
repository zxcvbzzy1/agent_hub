"""记录模型调用，并按模型和时间汇总一个用户的调用。"""
from __future__ import annotations

import asyncio
import logging
import time
from collections import defaultdict
from collections.abc import Callable, Sequence
from dataclasses import asdict
from typing import Any

from application.metrics.definitions import METRICS, Metric
from application.ports.metrics import CallStats, ModelCallStore

log = logging.getLogger(__name__)
HOUR = 3600
DAY = 24 * HOUR
# 每个时间范围的长度和分组间隔。
RANGES = {"24h": (DAY, HOUR), "7d": (7 * DAY, 6 * HOUR), "30d": (30 * DAY, DAY)}
MAX_UTC_OFFSET = 14 * 60


class ModelPerformanceService:
    def __init__(self, store: ModelCallStore, *, metrics: Sequence[Metric] = METRICS,
                 now: Callable[[], float] = time.time):
        self._store, self._metrics, self._now = store, metrics, now

    async def prepare(self) -> None:
        """启动时调用。指标有变化时重新累计已有的记录，失败不影响启动，下次启动再试。"""
        version = ",".join(f"{metric.key}:{metric.version}" for metric in self._metrics)
        try:
            await asyncio.to_thread(self._store.rebuild, version, self.measure)
        except Exception:
            log.exception("Could not rebuild model call statistics")

    def record(self, call: dict[str, Any]) -> None:
        self._store.save(call, self.measure(call))

    def measure(self, call: dict[str, Any]) -> CallStats:
        counts = {metric.key: metric.count(call) for metric in self._metrics}
        return CallStats(1, {key: value for key, value in counts.items() if value})

    async def report(self, owner_id: str, period: str, utc_offset_minutes: int = 0) -> dict[str, Any]:
        if not owner_id:
            raise ValueError("缺少 user_id")
        if period not in RANGES:
            raise ValueError(f"不支持的时间范围：{period}")
        if abs(utc_offset_minutes) > MAX_UTC_OFFSET:
            raise ValueError("时区不正确")
        span, size = RANGES[period]
        offset = utc_offset_minutes * 60

        def bucket(moment: float) -> int:
            """分组从用户所在时区的整点或零点开始。"""
            return int((moment + offset) // size * size - offset)

        # 包含现在所在的一组，所以从 span 之前的下一组开始。
        last = bucket(self._now())
        start = last - span + size
        totals: dict[str, CallStats] = defaultdict(CallStats)
        groups: dict[str, dict[int, CallStats]] = defaultdict(lambda: defaultdict(CallStats))
        for item in await asyncio.to_thread(self._store.hourly, owner_id, start):
            totals[item.model].add(item.stats)
            groups[item.model][bucket(item.hour)].add(item.stats)
        models = sorted(totals, key=lambda name: (-totals[name].calls, name))
        return {
            "range": period, "start": start, "end": last + size, "bucket_seconds": size,
            "metrics": [metric.describe() for metric in self._metrics],
            "models": [self._summary(name, totals[name]) for name in models],
            "series": [item for name in models for item in self._series(name, groups[name])]}

    def _summary(self, model: str, stats: CallStats) -> dict[str, Any]:
        values = {metric.key: metric.summarize(stats.counts.get(metric.key, {})) for metric in self._metrics}
        return {"model": model, "calls": stats.calls,
                "values": {key: asdict(value) for key, value in values.items() if value is not None}}

    def _series(self, model: str, groups: dict[int, CallStats]) -> list[dict[str, Any]]:
        """没有样本的时间段不返回点，图上断开，不当作 0。"""
        items = []
        for metric in self._metrics:
            values = ((moment, metric.summarize(groups[moment].counts.get(metric.key, {}))) for moment in sorted(groups))
            points = [{"start": moment, **asdict(value)} for moment, value in values if value is not None]
            if points:
                items.append({"metric": metric.key, "model": model, "points": points})
        return items
