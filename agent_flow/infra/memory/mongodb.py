from __future__ import annotations

import time

from domain.memory.long.processing import ProcessingLeaseLost
from infra.persistence.mongodb import DocumentStore

SOURCES = "long_memory_sources"
BLOCKS = "long_memory_blocks"


class MongoMemoryRepository:
    def __init__(self, store: DocumentStore, *, ensure_indexes: bool = True):
        self.store = store
        if ensure_indexes:
            store.ensure_index(SOURCES, [("source_id", 1)], unique=True)
            store.ensure_index(BLOCKS, [("block_id", 1)], unique=True)
            store.ensure_index(BLOCKS, [("memory_id", 1), ("version", 1)], unique=True)
            store.ensure_index(BLOCKS, [("user_id", 1), ("status", 1), ("expires_at", 1)])
            store.ensure_index(BLOCKS, [("source_id", 1)])
            store.ensure_index(BLOCKS, [("derived_from_block_ids", 1)])
            store.ensure_index(BLOCKS, [("evidence_source_ids", 1)])
            store.ensure_index(BLOCKS, [("batch_id", 1)])
            store.ensure_index(SOURCES, [("index_status", 1), ("user_id", 1), ("created_at", 1)])
            for name in ("run_id", "message_id", "conversation_id", "room_id"):
                store.ensure_index(SOURCES, [(name, 1)])

    def get_source(self, source_id: str) -> dict | None:
        return self.store.find_one(SOURCES, {"source_id": source_id})

    def completed_batches(self, user_id: str) -> set[str]:
        deleted = {b["batch_id"] for b in self.store.find_many("long_memory_batch_deletions", {"user_id": user_id})}
        return {b["batch_id"] for b in self.store.find_many("long_memory_batches",
                {"user_id": user_id, "status": "completed"}, projection={"steps": False})} - deleted

    def users_with_sources(self) -> list[str]:
        return sorted({row["user_id"] for row in self.store.find_many(SOURCES, projection={"user_id": True})})

    def user_sources(self, user_id: str) -> list[dict]:
        return self.store.find_many(SOURCES, {"user_id": user_id})

    def queued_sources(self, user_id: str | None = None) -> list[dict]:
        query = {"index_status": "queued"} if user_id is None else {"user_id": user_id, "index_status": "queued"}
        return self.store.find_many(SOURCES, query)

    def sources_in(self, scope: dict[str, str]) -> list[dict]:
        return self.store.find_many(SOURCES, scope)

    def put_source(self, document: dict) -> dict:
        return self.store.update_operators(SOURCES, {"source_id": document["source_id"]},
                                           {"$setOnInsert": document}, upsert=True)

    def update_source(self, source_id: str, changes: dict) -> None:
        self.store.update_one(SOURCES, {"source_id": source_id}, changes)

    def _blocks(self, query: dict) -> list[dict]:
        return self.store.find_many(BLOCKS, query, projection={"_usage_run_ids": False})

    def get_block(self, block_id: str) -> dict | None:
        return next(iter(self._blocks({"block_id": block_id})), None)

    def active_blocks(self, user_id: str) -> list[dict]:
        return self._blocks({"user_id": user_id, "status": "active"})

    def source_blocks(self, source_id: str) -> list[dict]:
        return self._blocks({"source_id": source_id})

    def evidence_blocks(self, source_id: str) -> list[dict]:
        return self._blocks({"$or": [{"source_id": source_id}, {"evidence_source_ids": source_id}]})

    def derived_blocks(self, block_id: str) -> list[dict]:
        return self._blocks({"derived_from_block_ids": block_id})

    def related_blocks(self, user_id: str, memory_id: str, block_ids: list[str]) -> list[dict]:
        return self._blocks({"user_id": user_id, "$or": [{"memory_id": memory_id}, {"block_id": {"$in": block_ids}}]})

    def batch_blocks(self, user_id: str, batch_id: str, source_ids: list[str]) -> list[dict]:
        return self._blocks({"user_id": user_id, "$or": [
            {"batch_id": batch_id}, {"source_id": {"$in": source_ids}}, {"evidence_source_ids": {"$in": source_ids}}]})

    def put_block(self, document: dict) -> dict:
        def deleted():
            return document.get("batch_id") and self.store.find_one(
                "long_memory_batch_deletions", {"batch_id": document["batch_id"]})
        if deleted():
            raise ProcessingLeaseLost("已删除批次不能发布记忆")
        result = self.store.update_operators(BLOCKS, {"block_id": document["block_id"]},
                                             {"$setOnInsert": document}, upsert=True)
        if deleted():
            self.delete_blocks([document["block_id"]])
            raise ProcessingLeaseLost("已删除批次不能发布记忆")
        return result

    def update_block(self, block_id: str, changes: dict) -> None:
        self.store.update_one(BLOCKS, {"block_id": block_id}, changes)

    def delete_blocks(self, block_ids: list[str]) -> None:
        self.store.delete_many(BLOCKS, {"block_id": {"$in": block_ids}})

    def mark_used(self, block_ids: list[str], run_id: str) -> None:
        # Atomic per block/run: multiple executors or repeated preparation count once.
        for block_id in set(block_ids):
            self.store.update_operators(BLOCKS, {"block_id": block_id, "_usage_run_ids": {"$ne": run_id}},
                {"$inc": {"usage_count": 1}, "$set": {"last_used_at": time.time()},
                 "$addToSet": {"_usage_run_ids": run_id}})
