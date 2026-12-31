"""知识库和资料的管理。只有创建者能看到，不是自己的按不存在处理。"""
from __future__ import annotations

import threading
import uuid
from collections.abc import Callable
from dataclasses import asdict
from pathlib import Path
from typing import Any

from application.knowledge.documents import (
    EMBEDDING,
    FAILED,
    READY,
    new_document,
    restarted,
    searchable,
)
from application.ports.files import FileStore
from application.ports.knowledge import (
    DocumentParser,
    KnowledgeBaseRepository,
    KnowledgeChunkRepository,
    KnowledgeDocumentRepository,
    Record,
)
from domain.ctx_data import KnowledgeSource
from domain.errors import StateConflict

MAX_FILE_BYTES = 50 * 1024 * 1024
MAX_PAGE = 100
MAX_NAME = 60
MAX_DESCRIPTION = 500
MAX_FILE_NAME = 200


def _clean_name(value: str) -> str:
    name = " ".join(value.split())
    if not name:
        raise ValueError("请填写知识库名称")
    if len(name) > MAX_NAME:
        raise ValueError(f"知识库名称不能超过 {MAX_NAME} 个字")
    return name


def _clean_description(value: str) -> str:
    # 说明会逐行列给智能体，所以合并成一行。
    text = " ".join(value.split())
    if len(text) > MAX_DESCRIPTION:
        raise ValueError(f"知识库说明不能超过 {MAX_DESCRIPTION} 个字")
    return text


class KnowledgeService:
    def __init__(self, bases: KnowledgeBaseRepository, documents: KnowledgeDocumentRepository,
                 chunks: KnowledgeChunkRepository, files: FileStore, parser: DocumentParser,
                 submit: Callable[[str], None]):
        """submit 把资料交给后台处理。"""
        self._bases, self._documents, self._chunks = bases, documents, chunks
        self._files, self._parser, self._submit = files, parser, submit
        # 内容相同的资料共用一份原文件，登记和删除不能同时进行。
        self._file_lock = threading.Lock()

    # ── 知识库 ───────────────────────────────────────────────────

    def list_bases(self, owner_id: str) -> list[Record]:
        documents = self._documents.list_by_owner(owner_id)
        return [self._summary(base, documents) for base in self._bases.list_owned(owner_id)]

    @staticmethod
    def _summary(base: Record, documents: list[Record]) -> Record:
        items = [item for item in documents if item["base_id"] == base["base_id"]]
        return {**base, "document_count": len(items), "ready_count": sum(map(searchable, items)),
                "size": sum(item["size"] for item in items)}

    def create_base(self, owner_id: str, name: str, description: str = "") -> Record:
        if not owner_id:
            raise ValueError("缺少 owner_id")
        record = self._bases.create({"base_id": uuid.uuid4().hex, "owner_id": owner_id, "name": _clean_name(name),
                                     "description": _clean_description(description), "deleting": False})
        return self._summary(record, [])

    def update_base(self, owner_id: str, base_id: str, *, name: str | None = None,
                    description: str | None = None) -> Record:
        self._base(owner_id, base_id)
        changes: Record = {}
        if name is not None:
            changes["name"] = _clean_name(name)
        if description is not None:
            changes["description"] = _clean_description(description)
        record = self._bases.update(base_id, changes)
        if record is None:
            raise KeyError("知识库不存在")
        return self._summary(record, self._documents.list_by_base(base_id))

    def delete_base(self, owner_id: str, base_id: str) -> None:
        """先标记，中途失败时重启后继续删除，用户不会看到删了一半的知识库。"""
        self._base(owner_id, base_id)
        self._bases.update(base_id, {"deleting": True})
        self._purge(base_id)

    def _purge(self, base_id: str) -> None:
        for document in self._documents.list_by_base(base_id):
            self._remove(document)
        self._bases.delete(base_id)

    def resume_deletions(self) -> None:
        for base in self._bases.list_deleting():
            self._purge(base["base_id"])

    def _base(self, owner_id: str, base_id: str) -> Record:
        base = self._bases.find(owner_id, base_id)
        if base is None:
            raise KeyError("知识库不存在")
        return base

    # ── 资料 ─────────────────────────────────────────────────────

    def list_documents(self, owner_id: str, base_id: str) -> list[Record]:
        self._base(owner_id, base_id)
        return self._documents.list_by_base(base_id)

    def check_upload(self, owner_id: str, base_id: str, name: str) -> str:
        """接收内容之前检查，返回整理后的文件名。"""
        self._base(owner_id, base_id)
        # 名称来自用户，只取最后一段。
        clean = Path(name.replace("\\", "/")).name.replace("\x00", "").strip()
        if not clean or len(clean) > MAX_FILE_NAME:
            raise ValueError(f"文件名不能为空，也不能超过 {MAX_FILE_NAME} 个字")
        if not self._parser.supports(clean):
            raise ValueError("不支持这种格式，请上传 PDF、DOCX、Markdown、TXT、HTML 或 CSV")
        return clean

    def add_document(self, owner_id: str, base_id: str, *, name: str, sha256: str, source: Path) -> tuple[Record, bool]:
        """保存原文件并交给后台处理。返回资料，以及知识库里是否已经有相同的内容。"""
        name = self.check_upload(owner_id, base_id, name)
        base, size = self._base(owner_id, base_id), source.stat().st_size
        if not size:
            raise ValueError("文件是空的")
        with self._file_lock:
            self._files.put(sha256, source)
            document, created = self._documents.create(
                new_document(uuid.uuid4().hex, base, name=name, sha256=sha256, size=size))
        # 上传期间知识库可能已经删除。
        if self._bases.find(owner_id, base_id) is None:
            self._remove(document)
            raise KeyError("知识库不存在")
        if created:
            self._submit(document["document_id"])
        return document, not created

    def delete_document(self, owner_id: str, base_id: str, document_id: str) -> None:
        self._remove(self.document(owner_id, base_id, document_id))

    def _remove(self, document: Record) -> None:
        """先删除记录，后台处理发现记录不存在就会停止。"""
        self._documents.delete(document["document_id"])
        self._chunks.delete(document["document_id"])
        with self._file_lock:
            if not self._documents.sha_in_use(document["sha256"]):
                self._files.delete(document["sha256"])

    def retry(self, owner_id: str, base_id: str, document_id: str) -> Record:
        document = self.document(owner_id, base_id, document_id)
        if document["status"] == FAILED:
            changes = restarted()
        elif document["status"] == READY and document["embedding_error"]:
            changes = {"status": EMBEDDING, "embedding_error": ""}
        else:
            raise StateConflict("这份资料不需要重新处理")
        updated = self._documents.update(document_id, changes)
        if updated is None:
            raise KeyError("资料不存在")
        self._submit(document_id)
        return updated

    def document(self, owner_id: str, base_id: str, document_id: str) -> Record:
        self._base(owner_id, base_id)
        document = self._documents.get(document_id)
        if document is None or document["base_id"] != base_id:
            raise KeyError("资料不存在")
        return document

    def chunks(self, owner_id: str, base_id: str, document_id: str, start: int, limit: int) -> tuple[Record, list[Record]]:
        document = self.document(owner_id, base_id, document_id)
        if start < 0 or not 1 <= limit <= MAX_PAGE:
            raise ValueError("分页参数不正确")
        return document, [asdict(chunk) for chunk in self._chunks.page(document_id, start, limit)]

    def original(self, owner_id: str, base_id: str, document_id: str) -> tuple[Record, Path]:
        document = self.document(owner_id, base_id, document_id)
        path = self._files.path(document["sha256"])
        if not path.is_file():
            raise KeyError("原文件不存在")
        return document, path

    def temporary(self) -> Path:
        return self._files.temporary()

    # ── 运行 ─────────────────────────────────────────────────────

    def sources(self, owner_id: str, scope: dict[str, Any] | None) -> tuple[KnowledgeSource, ...]:
        """会话选择的范围里，现在有资料可查的知识库。选择的都已经删除时为空，不会变成全部。"""
        if not scope or not (scope["all"] or scope["base_ids"]):
            return ()
        return tuple(KnowledgeSource(base["base_id"], base["name"], base["description"])
                     for base in self.list_bases(owner_id)
                     if base["ready_count"] and (scope["all"] or base["base_id"] in scope["base_ids"]))
