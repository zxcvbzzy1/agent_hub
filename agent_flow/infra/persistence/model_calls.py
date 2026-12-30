"""模型调用记录的 MongoDB 实现。每次调用一条，不包含提示词和回复，到期后由数据库删除。"""
from __future__ import annotations

import asyncio
import logging
from datetime import UTC, datetime, timedelta
from typing import Any

from infra.persistence.mongodb import DocumentStore

log = logging.getLogger(__name__)
RETENTION = timedelta(days=90)
FIELDS = ("model", "created_at", "status", "attempts", "first_token_ms", "first_body_ms", "duration_ms",
          "prompt_tokens", "cached_tokens", "output_tokens")


class MongoModelCalls:
    collection = "model_calls"

    def __init__(self, store: DocumentStore):
        self._store = store
        self._writing: set[asyncio.Task] = set()
        store.ensure_index(self.collection, [("call_id", 1)], unique=True)
        store.ensure_index(self.collection, [("owner_id", 1), ("created_at", 1)])
        store.ensure_index(self.collection, [("expires_at", 1)], expireAfterSeconds=0)

    def record(self, sample: dict[str, Any]) -> None:
        task = asyncio.create_task(self._write(sample))
        self._writing.add(task)
        task.add_done_callback(self._writing.discard)

    async def _write(self, sample: dict[str, Any]) -> None:
        document = {**sample, "expires_at": datetime.now(UTC) + RETENTION}
        try:
            await asyncio.to_thread(self._store.insert_one, self.collection, document)
        except Exception:
            log.warning("Could not save model call %s", sample.get("call_id"), exc_info=True)

    def samples(self, owner_id: str, since: float) -> list[dict[str, Any]]:
        return self._store.find_many(self.collection, {"owner_id": owner_id, "created_at": {"$gte": since}},
                                     projection=dict.fromkeys(FIELDS, True))

    async def close(self) -> None:
        """等待已有的记录写完。"""
        await asyncio.gather(*self._writing)
