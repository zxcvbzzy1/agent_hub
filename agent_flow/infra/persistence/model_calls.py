"""模型调用记录的 MongoDB 实现。

model_calls 每次调用一条，不包含提示词和回复。model_call_hours 是按用户、模型和小时的累计，
页面只读这个集合。指标的算法改变后，用调用记录重新累计。两个集合都保留 90 天，由数据库删除。
"""
from __future__ import annotations

import asyncio
import logging
from collections import defaultdict
from collections.abc import Callable
from datetime import UTC, datetime, timedelta

from application.ports.metrics import CallStats, HourlyStats, Record
from infra.persistence.mongodb import DocumentStore

log = logging.getLogger(__name__)
RETENTION = timedelta(days=90)
HOUR = 3600


def _hour(moment: float) -> int:
    return int(moment // HOUR * HOUR)


def _expiry(moment: float) -> datetime:
    return datetime.fromtimestamp(moment, UTC) + RETENTION


class MongoModelCalls:
    calls, hours, versions = "model_calls", "model_call_hours", "model_call_versions"

    def __init__(self, store: DocumentStore):
        self._store = store
        self._writing: set[asyncio.Task] = set()
        self._order = asyncio.Lock()
        store.ensure_index(self.calls, [("call_id", 1)], unique=True)
        store.ensure_index(self.hours, [("owner_id", 1), ("hour", 1), ("model", 1)], unique=True)
        for collection in (self.calls, self.hours):
            store.ensure_index(collection, [("expires_at", 1)], expireAfterSeconds=0)

    def save(self, call: Record, stats: CallStats) -> None:
        task = asyncio.create_task(self._write(call, stats))
        self._writing.add(task)
        task.add_done_callback(self._writing.discard)

    async def _write(self, call: Record, stats: CallStats) -> None:
        # 依次写入，避免两次调用同时新建同一小时的累计。
        async with self._order:
            try:
                await asyncio.to_thread(self._insert, call, stats)
            except Exception:
                log.warning("Could not save model call %s", call.get("call_id"), exc_info=True)

    def _insert(self, call: Record, stats: CallStats) -> None:
        self._store.insert_one(self.calls, {**call, "expires_at": _expiry(call["created_at"])})
        hour = _hour(call["created_at"])
        changes = {f"counts.{metric}.{name}": number for metric, counts in stats.counts.items()
                   for name, number in counts.items()}
        self._store.update_operators(
            self.hours, {"owner_id": call["owner_id"], "hour": hour, "model": call["model"]},
            {"$inc": {"calls": stats.calls, **changes}, "$setOnInsert": {"expires_at": _expiry(hour + HOUR)}}, upsert=True)

    def hourly(self, owner_id: str, since: float) -> list[HourlyStats]:
        rows = self._store.find_many(self.hours, {"owner_id": owner_id, "hour": {"$gte": since}})
        return [HourlyStats(row["model"], row["hour"], CallStats(row["calls"], row.get("counts", {}))) for row in rows]

    def rebuild(self, version: str, measure: Callable[[Record], CallStats]) -> None:
        saved = self._store.find_one(self.versions, {"collection": self.hours})
        if saved and saved["version"] == version:
            return
        totals: dict[tuple[str, int, str], CallStats] = defaultdict(CallStats)
        for call in self._store.scan(self.calls):
            totals[call["owner_id"], _hour(call["created_at"]), call["model"]].add(measure(call))
        self._store.delete_many(self.hours, {})
        for (owner_id, hour, model), stats in totals.items():
            self._store.insert_one(self.hours, {"owner_id": owner_id, "hour": hour, "model": model, "calls": stats.calls,
                                                "counts": stats.counts, "expires_at": _expiry(hour + HOUR)})
        # 最后才写版本，中途退出时下次启动会重新开始。
        self._store.upsert(self.versions, {"collection": self.hours}, {"version": version})
        log.info("Rebuilt model call statistics hours=%s", len(totals))

    async def close(self) -> None:
        """等待已有的记录写完。"""
        await asyncio.gather(*self._writing)
