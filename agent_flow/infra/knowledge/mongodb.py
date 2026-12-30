"""知识库、资料和片段的 MongoDB 存储。"""
from __future__ import annotations

from collections.abc import Collection, Sequence
from typing import Any

from pymongo.errors import DuplicateKeyError

from application.ports.knowledge import IndexedChunk
from domain.knowledge.models import Chunk, searchable_text
from infra.persistence.mongodb import DocumentStore

Record = dict[str, Any]
BASES, DOCUMENTS, CHUNKS = "knowledge_bases", "knowledge_documents", "knowledge_chunks"
_WITHOUT_VECTOR = {"vector": False}


class MongoKnowledgeBases:
    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(BASES, [("base_id", 1)], unique=True)
        store.ensure_index(BASES, [("owner_id", 1), ("created_at", 1)])

    def list_owned(self, owner_id: str) -> list[Record]:
        return self._store.find_many(BASES, {"owner_id": owner_id, "deleting": False},
                                     sort=[("created_at", 1), ("base_id", 1)])

    def find(self, owner_id: str, base_id: str) -> Record | None:
        return self._store.find_one(BASES, {"base_id": base_id, "owner_id": owner_id, "deleting": False})

    def create(self, record: Record) -> Record:
        return self._store.insert_one(BASES, record)

    def update(self, base_id: str, changes: Record) -> Record | None:
        return self._store.update_one(BASES, {"base_id": base_id}, changes)

    def list_deleting(self) -> list[Record]:
        return self._store.find_many(BASES, {"deleting": True})

    def delete(self, base_id: str) -> int:
        return self._store.delete_one(BASES, {"base_id": base_id})


class MongoKnowledgeDocuments:
    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(DOCUMENTS, [("document_id", 1)], unique=True)
        store.ensure_index(DOCUMENTS, [("base_id", 1), ("sha256", 1)], unique=True)
        store.ensure_index(DOCUMENTS, [("owner_id", 1), ("created_at", 1)])
        store.ensure_index(DOCUMENTS, [("sha256", 1)])
        store.ensure_index(DOCUMENTS, [("status", 1), ("created_at", 1)])

    def create(self, record: Record) -> tuple[Record, bool]:
        try:
            return self._store.insert_one(DOCUMENTS, record), True
        except DuplicateKeyError:
            existing = self._store.find_one(DOCUMENTS, {"base_id": record["base_id"], "sha256": record["sha256"]})
            if existing is None:
                raise
            return existing, False

    def get(self, document_id: str) -> Record | None:
        return self._store.find_one(DOCUMENTS, {"document_id": document_id})

    def list_by_base(self, base_id: str) -> list[Record]:
        return self._store.find_many(DOCUMENTS, {"base_id": base_id}, sort=[("created_at", -1), ("document_id", 1)])

    def list_by_owner(self, owner_id: str) -> list[Record]:
        return self._store.find_many(DOCUMENTS, {"owner_id": owner_id}, sort=[("created_at", 1), ("document_id", 1)])

    def update(self, document_id: str, changes: Record) -> Record | None:
        return self._store.update_one(DOCUMENTS, {"document_id": document_id}, changes)

    def list_unfinished(self) -> list[str]:
        return self._ids({"status": {"$in": ["waiting", "parsing", "embedding"]}})

    def list_outdated(self, embedding_model: str) -> list[str]:
        return self._ids({"status": "ready", "embedding_model": {"$ne": embedding_model}})

    def _ids(self, query: Record) -> list[str]:
        rows = self._store.find_many(DOCUMENTS, query, sort=[("created_at", 1)], projection={"document_id": True})
        return [row["document_id"] for row in rows]

    def delete(self, document_id: str) -> int:
        return self._store.delete_one(DOCUMENTS, {"document_id": document_id})

    def sha_in_use(self, sha256: str) -> bool:
        return self._store.find_one(DOCUMENTS, {"sha256": sha256}) is not None


def _chunk(row: Record) -> Chunk:
    return Chunk(row["position"], row["text"], row["heading"], row["page"])


class MongoKnowledgeChunks:
    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(CHUNKS, [("document_id", 1), ("position", 1)], unique=True)
        store.ensure_index(CHUNKS, [("owner_id", 1), ("document_id", 1)])

    def replace(self, document: Record, chunks: Sequence[Chunk]) -> None:
        self.delete(document["document_id"])
        self._store.insert_many(CHUNKS, [
            {"document_id": document["document_id"], "owner_id": document["owner_id"], "position": item.position,
             "heading": item.heading, "page": item.page, "text": item.text, "embedding_model": "", "vector": b""}
            for item in chunks])

    def count(self, owner_id: str, *, excluding: str = "") -> int:
        return self._store.count(CHUNKS, {"owner_id": owner_id, "document_id": {"$ne": excluding}})

    def _find(self, query: Record, limit: int | None = None) -> list[Chunk]:
        return [_chunk(row) for row in self._store.find_many(
            CHUNKS, query, sort=[("position", 1)], limit=limit, projection=_WITHOUT_VECTOR)]

    def page(self, document_id: str, start: int, limit: int) -> list[Chunk]:
        return self._find({"document_id": document_id, "position": {"$gte": start}}, limit)

    def select(self, document_id: str, positions: Collection[int]) -> list[Chunk]:
        return self._find({"document_id": document_id, "position": {"$in": list(positions)}})

    def for_index(self, document: Record) -> list[IndexedChunk]:
        rows = self._store.find_many(CHUNKS, {"document_id": document["document_id"]}, sort=[("position", 1)])
        model = document["embedding_model"]
        return [IndexedChunk(row["position"], searchable_text(document["name"], row["heading"], row["text"]),
                             bytes(row["vector"]) if model and row["embedding_model"] == model else b"") for row in rows]

    def without_vector(self, document_id: str, embedding_model: str) -> list[Chunk]:
        return self._find({"document_id": document_id, "embedding_model": {"$ne": embedding_model}})

    def save_vectors(self, document_id: str, embedding_model: str, vectors: dict[int, bytes]) -> None:
        self._store.set_many(CHUNKS, [
            ({"document_id": document_id, "position": position}, {"vector": vector, "embedding_model": embedding_model})
            for position, vector in vectors.items()])

    def delete(self, document_id: str) -> int:
        return self._store.delete_many(CHUNKS, {"document_id": document_id})
