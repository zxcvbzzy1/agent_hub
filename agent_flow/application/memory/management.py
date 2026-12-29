"""用户对自己长期记忆的查看、检索和管理。会话名称由调用方按编号补充。"""
from __future__ import annotations

import re
import time

from application.memory.service import LongTermMemoryService
from application.ports.repositories import MemoryBlockPages, MemorySettings
from domain.memory.long.models import MemoryScope
from domain.memory.long.processing import ProcessingConfig
from domain.memory.long.retrieval import RecallOptions, effective_status
from domain.memory.long.settings import RetrievalSettings

SUMMARY_FIELDS = (
    "block_id", "memory_id", "version", "source_id", "conversation_id", "section_kind", "memory_type", "tags",
    "token_count", "token_count_method", "usage_count", "updated_at", "file_path", "start_line", "end_line",
    "run_status", "expires_at", "batch_id", "evidence_refs")


class MemoryManagementService:
    def __init__(self, memory: LongTermMemoryService, pages: MemoryBlockPages, preferences: MemorySettings):
        self.memory, self.repository = memory, memory.repository
        self.pages, self.preferences = pages, preferences

    def _source(self, user_id, source_id):
        source = self.repository.get_source(source_id)
        if not source or source["user_id"] != user_id:
            raise KeyError("记忆来源不存在")
        return source

    def _summary(self, block, source, now, *, sources=None, completed=None):
        return {**{key: block.get(key) for key in SUMMARY_FIELDS}, "summary": block["content"][:240],
                "status": effective_status(block, source, now, sources=sources, completed_batches=completed)}

    def list_blocks(self, user_id, *, q="", status="active", conversation_id="", page=1, page_size=20):
        now = time.time()
        sources = {s["source_id"]: s for s in self.repository.sources({"user_id": user_id})}
        completed = self.repository.completed_batches(user_id)
        clauses = [{"user_id": user_id}, *self._status_clauses(status, sources, completed, now)]
        if q.strip():
            pattern = {"$regex": re.escape(q.strip()), "$options": "i"}
            clauses.append({"$or": [{"content": pattern}, {"tags": pattern}]})
        if conversation_id:
            matching = [sid for sid, source in sources.items() if source.get("conversation_id") == conversation_id]
            clauses.append({"$or": [{"conversation_id": conversation_id}, {"evidence_source_ids": {"$in": matching}}]})
        rows, total = self.pages.page_blocks({"$and": clauses}, page=page, page_size=page_size)
        return {"items": [self._summary(b, sources.get(b["source_id"]), now, sources=sources, completed=completed)
                          for b in rows], "total": total, "page": page, "page_size": page_size}

    @staticmethod
    def _status_clauses(status, sources, completed, now):
        deleted = [sid for sid, s in sources.items() if s.get("deleted_at") is not None]
        ready = [sid for sid, s in sources.items() if s.get("deleted_at") is None and s["index_status"] == "ready"]
        unavailable = [sid for sid in sources if sid not in ready]
        not_deleted = {"source_id": {"$nin": deleted}, "evidence_source_ids": {"$nin": deleted}}
        published = {"$or": [{"batch_id": None}, {"batch_id": {"$in": list(completed)}}]}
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
                {"batch_id": {"$ne": None, "$nin": list(completed)}}]}]
        return [not_deleted, {"status": status}]

    def block_detail(self, user_id, block_id):
        rows = self.repository.blocks({"user_id": user_id, "block_id": block_id})
        if not rows:
            raise KeyError("记忆不存在")
        block = rows[0]
        source = self._source(user_id, block["source_id"])
        now = time.time()
        related_ids = block.get("derived_from_block_ids", []) + block.get("superseded_by_block_ids", [])
        related = self.repository.blocks({"user_id": user_id, "$or": [
            {"memory_id": block["memory_id"]}, {"block_id": {"$in": related_ids}}]})
        related_sources = {s["source_id"]: s for s in self.repository.sources({"user_id": user_id})}
        completed = self.repository.completed_batches(user_id)
        evidence = []
        for ref in block.get("evidence_refs", []):
            # Check every reference, including references beyond the compatibility anchor.
            self._source(user_id, ref["source_id"])
            evidence.append(dict(ref))
        return {"item": {**block, **self._summary(block, source, now, sources=related_sources, completed=completed),
                         "evidence_refs": evidence}, "source": source,
                "related": [self._summary(b, related_sources.get(b["source_id"]), now,
                    sources=related_sources, completed=completed) for b in related
                            if b["block_id"] != block_id and b["source_id"] in related_sources]}

    def source_detail(self, user_id, source_id):
        source = self._source(user_id, source_id)
        return {"item": {**source, "content": self.memory.files.read(source["file_path"])}}

    def delete_block(self, user_id, block_id):
        return {"deleted": self.memory.delete_memory(user_id, block_id)}

    def document(self, user_id):
        if not self.memory.documents:
            return {"item": {"content": "", "revision": 0, "status": "empty", "pending_count": 0}}
        return {"item": self.memory.documents.detail(user_id)}

    def conversations(self, user_id):
        """产生过记忆的会话编号。"""
        return sorted({source["conversation_id"] for source in self.repository.sources({"user_id": user_id})})

    def settings(self, user_id):
        stored = self.preferences.retrieval(user_id)
        return {"item": RetrievalSettings(**(stored or {})).to_dict(),
                "defaults": RetrievalSettings().to_dict()}

    def save_settings(self, user_id, config: RetrievalSettings):
        if not user_id:
            raise ValueError("缺少用户身份")
        self.preferences.save_retrieval(user_id, config.to_dict())
        return {"item": config.to_dict()}

    def recall_test(self, user_id, query, config=None):
        if not query.strip():
            raise ValueError("请输入用于召回的问题")
        options = RecallOptions(**config.to_dict()) if config else None
        result = self.memory.recall_result(MemoryScope(user_id), query.strip(), config=options).to_dict()
        return {"item": result}

    def _processing(self):
        if not self.memory.processing:
            raise ValueError("当前服务未启用记忆生成")
        return self.memory.processing

    def processing_settings(self, user_id):
        processor = self._processing()
        snapshot = processor.repository.settings(user_id)
        return {"item": snapshot["config"], "revision": snapshot["revision"],
                "defaults": ProcessingConfig().to_dict(), "max_wait_hours": 24,
                "server": processor.readiness()}

    def save_processing_settings(self, user_id, config: ProcessingConfig):
        self._processing().repository.save_settings(user_id, config.to_dict())
        return self.processing_settings(user_id)

    def batches(self, user_id, page=1, page_size=20):
        return self._processing().repository.page_batches(user_id, page, page_size)

    def batch_detail(self, user_id, batch_id):
        repository = self._processing().repository
        rows = repository.batches({"user_id": user_id, "batch_id": batch_id})
        if not rows:
            raise KeyError(batch_id)
        batch = {k: v for k, v in rows[0].items()
                 if k not in {"steps", "owner", "publication_blocks", "outcome", "extraction_groups"}}
        candidates = repository.candidates(batch_id)
        batch["candidate_count"] = len(candidates)
        batch["classified_count"] = sum(c["status"] in {"accepted", "rejected"} for c in candidates)
        batch["accepted_count"] = sum(c["status"] == "accepted" for c in candidates)
        # Live candidates come from Redis; terminal diagnostics come from MongoDB.
        batch["candidates"] = [{k: v for k, v in c.items() if k != "content"} | {"summary": c["content"][:240]}
                               for c in candidates[:100]]
        batch["candidates_truncated"] = len(candidates) > 100
        batch["sources"] = [{k: source[k] for k in ("source_id", "run_id", "conversation_id", "run_status")}
                            for source in (self._source(user_id, sid) for sid in batch["source_ids"])]
        return {"item": batch}

    def retry_batch(self, user_id, batch_id):
        self._processing().repository.retry(user_id, batch_id)
        return self.batch_detail(user_id, batch_id)

    def delete_batch(self, user_id, batch_id):
        return self._processing().delete_batch(user_id, batch_id)
