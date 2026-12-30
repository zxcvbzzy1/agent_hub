"""资料记录的状态和检索需要的字段。"""
from __future__ import annotations

import time
from typing import Any

WAITING, PARSING, EMBEDDING, READY, FAILED = "waiting", "parsing", "embedding", "ready", "failed"
UNFINISHED = (WAITING, PARSING, EMBEDDING)
# 片段保存以后就能用关键词检索，不需要等向量算完。
SEARCHABLE = (EMBEDDING, READY)


def new_document(document_id: str, base: dict[str, Any], *, name: str, sha256: str, size: int) -> dict[str, Any]:
    return {"document_id": document_id, "base_id": base["base_id"], "owner_id": base["owner_id"], "name": name,
            "sha256": sha256, "size": size, **restarted()}


def restarted() -> dict[str, Any]:
    """从头处理时的状态。"""
    return {"status": WAITING, "error": "", "chunk_count": 0, "page_count": 0, "parsed_at": 0.0,
            "embedding_model": "", "embedding_error": ""}


def parsed(*, chunk_count: int, page_count: int, embedding: bool) -> dict[str, Any]:
    return {"status": EMBEDDING if embedding else READY, "chunk_count": chunk_count, "page_count": page_count,
            "parsed_at": time.time()}


def searchable(document: dict[str, Any]) -> bool:
    return document["status"] in SEARCHABLE and document["chunk_count"] > 0


def revision(document: dict[str, Any]) -> str:
    """片段或向量变化后，内存里的索引需要重新读取。"""
    return f"{document['parsed_at']}/{document['embedding_model']}"
