"""按模型和时间汇总一个用户的模型调用。"""
from __future__ import annotations

import asyncio
import time
from collections import defaultdict
from collections.abc import Callable, Sequence
from dataclasses import asdict
from typing import Any

from application.metrics.definitions import METRICS, Metric
from application.ports.metrics import ModelCallLog

HOUR = 3600
DAY = 24 * HOUR
# 每个时间范围的长度和分组间隔。
RANGES = {"24h": (DAY, HOUR), "7d": (7 * DAY, 6 * HOUR), "30d": (30 * DAY, DAY)}
MAX_UTC_OFFSET = 14 * 60


class ModelPerformanceService:
    def __init__(self, calls: ModelCallLog, *, metrics: Sequence[Metric] = METRICS,
                 now: Callable[[], float] = time.time):
        self._calls, self._metrics, self._now = calls, metrics, now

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
        rows = await asyncio.to_thread(self._calls.samples, owner_id, start)
        by_model: dict[str, list[dict[str, Any]]] = defaultdict(list)
        for row in rows:
            by_model[row["model"]].append(row)
        models = sorted(by_model, key=lambda name: (-len(by_model[name]), name))
        return {
            "range": period, "start": start, "end": last + size, "bucket_seconds": size,
            "metrics": [metric.describe() for metric in self._metrics],
            "models": [self._summary(name, by_model[name]) for name in models],
            "series": [item for name in models for item in self._series(name, by_model[name], bucket)]}

    def _summary(self, model: str, calls: list[dict[str, Any]]) -> dict[str, Any]:
        values = {metric.key: metric.summarize(calls) for metric in self._metrics}
        return {"model": model, "calls": len(calls),
                "values": {key: asdict(value) for key, value in values.items() if value is not None}}

    def _series(self, model: str, calls: list[dict[str, Any]], bucket: Callable[[float], int]) -> list[dict[str, Any]]:
        """没有样本的时间段不返回点，图上断开，不当作 0。"""
        groups: dict[int, list[dict[str, Any]]] = defaultdict(list)
        for call in calls:
            groups[bucket(call["created_at"])].append(call)
        items = []
        for metric in self._metrics:
            values = ((moment, metric.summarize(groups[moment])) for moment in sorted(groups))
            points = [{"start": moment, **asdict(value)} for moment, value in values if value is not None]
            if points:
                items.append({"metric": metric.key, "model": model, "points": points})
        return items
