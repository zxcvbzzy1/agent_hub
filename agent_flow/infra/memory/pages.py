"""记忆管理界面的分页查询。"""
from __future__ import annotations

import re
from typing import Any

from application.ports.memory import MemoryBlockFilter
from infra.memory.mongodb import BLOCKS
from infra.persistence.mongodb import DocumentStore

Query = dict[str, Any]


class MongoMemoryPages:
    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(BLOCKS, [("user_id", 1), ("updated_at", -1), ("block_id", 1)])

    def page_blocks(self, condition: MemoryBlockFilter, *, page: int, page_size: int) -> tuple[list[Query], int]:
        query = {"$and": self._clauses(condition)}
        rows = self._store.find_many(
            BLOCKS, query, sort=[("updated_at", -1), ("block_id", 1)], skip=(page - 1) * page_size,
            limit=page_size, projection={"_usage_run_ids": False})
        return rows, self._store.count(BLOCKS, query)

    def _clauses(self, condition: MemoryBlockFilter) -> list[Query]:
        clauses = [{"user_id": condition.user_id}, *self._status(condition)]
        if condition.text:
            pattern = {"$regex": re.escape(condition.text), "$options": "i"}
            clauses.append({"$or": [{"content": pattern}, {"tags": pattern}]})
        if condition.conversation_id:
            matching = [sid for sid, source in condition.sources.items()
                        if source.get("conversation_id") == condition.conversation_id]
            clauses.append({"$or": [{"conversation_id": condition.conversation_id},
                                    {"evidence_source_ids": {"$in": matching}}]})
        return clauses

    @staticmethod
    def _status(condition: MemoryBlockFilter) -> list[Query]:
        """与领域规则 effective_status 对应的查询。"""
        status, sources, now = condition.status, condition.sources, condition.now
        completed = list(condition.completed_batches)
        deleted = [sid for sid, s in sources.items() if s.get("deleted_at") is not None]
        ready = [sid for sid, s in sources.items() if s.get("deleted_at") is None and s["index_status"] == "ready"]
        unavailable = [sid for sid in sources if sid not in ready]
        not_deleted = {"source_id": {"$nin": deleted}, "evidence_source_ids": {"$nin": deleted}}
        published = {"$or": [{"batch_id": None}, {"batch_id": {"$in": completed}}]}
        unexpired = {"$or": [{"expires_at": None}, {"expires_at": {"$gt": now}}]}
        if status == "all":
            return []
        if status == "deleted":
            return [{"$or": [{"status": "deleted"}, {"source_id": {"$in": deleted}},
                             {"evidence_source_ids": {"$in": deleted}}]}]
        if status == "active":
            return [not_deleted, {"status": "active", "source_id": {"$in": ready},
                                  "evidence_source_ids": {"$nin": unavailable}}, unexpired, published]
        if status == "expired":
            return [not_deleted, {"$or": [{"status": "expired"}, {
                "status": "active", "expires_at": {"$ne": None, "$lte": now}}]}]
        if status == "unavailable":
            return [not_deleted, {"status": "active"}, unexpired, {"$or": [
                {"source_id": {"$nin": ready + deleted}}, {"evidence_source_ids": {"$in": unavailable}},
                {"batch_id": {"$ne": None, "$nin": completed}}]}]
        return [not_deleted, {"status": status}]
