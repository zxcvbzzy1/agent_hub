"""后台处理上传的资料：解析、切分、计算向量。重启后继续处理没有完成的资料。"""
from __future__ import annotations

import asyncio
import contextlib
import logging
from collections.abc import Sequence
from typing import Any

from application.knowledge.documents import EMBEDDING, FAILED, PARSING, READY, UNFINISHED, parsed
from application.ports.files import FileStore
from application.ports.knowledge import (
    DocumentParser,
    Embedder,
    EmbeddingFailed,
    KnowledgeChunkRepository,
    KnowledgeDocumentRepository,
    ParseFailed,
    Record,
)
from domain.knowledge.chunking import split_sections
from domain.knowledge.models import Chunk, searchable_text

log = logging.getLogger(__name__)
MAX_CHUNKS_PER_USER = 10_000
WORKERS = 2
# 向量服务一次能处理的条数各不相同，阿里云的上限最小，是 10 条。
EMBED_BATCH = 10
EMBED_CONCURRENCY = 4


class KnowledgeProcessor:
    def __init__(self, documents: KnowledgeDocumentRepository, chunks: KnowledgeChunkRepository, files: FileStore,
                 parser: DocumentParser, embedder: Embedder):
        self._documents, self._chunks = documents, chunks
        self._files, self._parser, self._embedder = files, parser, embedder
        self._queue: asyncio.Queue[str] = asyncio.Queue()
        self._workers: list[asyncio.Task[None]] = []
        self._loop: asyncio.AbstractEventLoop | None = None

    async def start(self) -> None:
        self._loop = asyncio.get_running_loop()
        for document_id in await asyncio.to_thread(self._unfinished):
            self._queue.put_nowait(document_id)
        self._workers = [asyncio.create_task(self._work(), name=f"knowledge-{index}") for index in range(WORKERS)]

    def _unfinished(self) -> list[str]:
        """上次没有处理完的，以及更换向量模型后需要重新计算的。"""
        pending = self._documents.list_unfinished()
        if self._embedder.model:
            outdated = self._documents.list_outdated(self._embedder.model)
            for document_id in outdated:
                self._documents.update(document_id, {"status": EMBEDDING, "embedding_error": ""})
            pending += outdated
        return pending

    async def close(self) -> None:
        for worker in self._workers:
            worker.cancel()
        for worker in self._workers:
            with contextlib.suppress(asyncio.CancelledError):
                await worker
        self._workers = []
        await self._embedder.close()

    def submit(self, document_id: str) -> None:
        """可以从任何线程调用。"""
        if self._loop is None:
            raise RuntimeError("知识库的后台处理还没有启动")
        self._loop.call_soon_threadsafe(self._queue.put_nowait, document_id)

    async def _work(self) -> None:
        while True:
            document_id = await self._queue.get()
            try:
                await self._process(document_id)
            except Exception:
                log.exception("Could not process knowledge document %s", document_id)
                await self._fail(document_id, "处理时出现内部错误，请重试")

    async def _fail(self, document_id: str, reason: str) -> None:
        try:
            await self._update(document_id, {"status": FAILED, "error": reason})
        except Exception:
            # 数据库不可用时状态保持不变，重启后会继续处理。
            log.exception("Could not save the state of knowledge document %s", document_id)

    async def _update(self, document_id: str, changes: Record) -> Record | None:
        return await asyncio.to_thread(self._documents.update, document_id, changes)

    async def _process(self, document_id: str) -> None:
        document = await asyncio.to_thread(self._documents.get, document_id)
        if document is None or document["status"] not in UNFINISHED:
            return
        if not document["chunk_count"]:
            document = await self._parse(document)
        if document is not None and document["status"] == EMBEDDING:
            await self._embed(document)

    async def _parse(self, document: Record) -> Record | None:
        """返回可以计算向量的资料。已经失败或删除时返回 None。"""
        document_id = document["document_id"]
        if await self._update(document_id, {"status": PARSING}) is None:
            return None
        try:
            sections = await self._parser.parse(self._files.path(document["sha256"]), document["name"])
            chunks = await asyncio.to_thread(split_sections, sections)
            if not chunks:
                raise ParseFailed("没有读到文字")
            await self._check_quota(document, len(chunks))
        except ParseFailed as exc:
            await self._fail(document_id, str(exc))
            return None
        await asyncio.to_thread(self._chunks.replace, document, chunks)
        updated = await self._update(document_id, parsed(
            chunk_count=len(chunks), page_count=max(item.page for item in sections), embedding=bool(self._embedder.model)))
        if updated is None:
            # 处理期间资料被删除，刚写入的片段也要删除。
            await asyncio.to_thread(self._chunks.delete, document_id)
        return updated

    async def _check_quota(self, document: Record, added: int) -> None:
        used = await asyncio.to_thread(self._chunks.count, document["owner_id"], excluding=document["document_id"])
        if used + added > MAX_CHUNKS_PER_USER:
            raise ParseFailed(f"资料太多：这份有 {added} 段，已有 {used} 段，每个用户最多 {MAX_CHUNKS_PER_USER} 段")

    async def _embed(self, document: Record) -> None:
        """只计算缺少的向量。失败时资料仍然可以用关键词检索，用户可以再试。"""
        document_id, model = document["document_id"], self._embedder.model
        if not model:
            await self._update(document_id, {"status": READY})
            return
        chunks = await asyncio.to_thread(self._chunks.without_vector, document_id, model)
        batches = [chunks[start:start + EMBED_BATCH] for start in range(0, len(chunks), EMBED_BATCH)]
        error = ""
        for start in range(0, len(batches), EMBED_CONCURRENCY):
            group = batches[start:start + EMBED_CONCURRENCY]
            results = await asyncio.gather(*(self._embed_batch(document, item) for item in group), return_exceptions=True)
            error = next((_reason(item) for item in results if isinstance(item, BaseException)), "")
            if error or await asyncio.to_thread(self._documents.get, document_id) is None:
                break
        done: dict[str, Any] = {"embedding_error": error} if error else {"embedding_model": model, "embedding_error": ""}
        await self._update(document_id, {"status": READY, **done})

    async def _embed_batch(self, document: Record, chunks: Sequence[Chunk]) -> None:
        vectors = await self._embedder.embed(
            [searchable_text(document["name"], item.heading, item.text) for item in chunks])
        await asyncio.to_thread(self._chunks.save_vectors, document["document_id"], self._embedder.model,
                                {item.position: vector for item, vector in zip(chunks, vectors)})


def _reason(error: BaseException) -> str:
    if isinstance(error, EmbeddingFailed):
        return str(error)
    if not isinstance(error, Exception):
        raise error
    log.error("Embedding failed", exc_info=error)
    return "计算向量时出现内部错误"
