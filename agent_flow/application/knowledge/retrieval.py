"""检索：关键词和向量各取一份排名，合并后返回。"""
from __future__ import annotations

import asyncio
import logging
from collections.abc import Callable, Collection
from dataclasses import asdict, dataclass, field

from application.knowledge.documents import revision, searchable
from application.ports.knowledge import (
    ChunkIndex,
    Embedder,
    EmbeddingFailed,
    IndexHit,
    KnowledgeChunkRepository,
    KnowledgeDocumentRepository,
    Record,
)
from domain.knowledge.models import Chunk, KnowledgeHit, SearchResult
from domain.knowledge.ranking import merge_rankings, within_budget

log = logging.getLogger(__name__)
CANDIDATES = 30
MAX_HITS = 8
MAX_TOKENS = 4000
MAX_QUERY = 2000
QUERY_TIMEOUT = 10
# 超过这个时间没有检索就释放内存，下次检索时重新读取。
IDLE_SECONDS = 30 * 60


@dataclass
class _Loaded:
    index: ChunkIndex
    lock: asyncio.Lock = field(default_factory=asyncio.Lock)
    expiry: asyncio.TimerHandle | None = None


class KnowledgeRetriever:
    def __init__(self, documents: KnowledgeDocumentRepository, chunks: KnowledgeChunkRepository, embedder: Embedder,
                 new_index: Callable[[], ChunkIndex]):
        self._documents, self._chunks, self._embedder = documents, chunks, embedder
        self._new_index = new_index
        self._loaded: dict[str, _Loaded] = {}

    async def search(self, owner_id: str, base_ids: Collection[str], query: str) -> SearchResult:
        """只在用户自己的知识库里查。base_ids 里不属于用户的编号不会有结果。"""
        query = query.strip()
        if not query:
            raise ValueError("请填写要查找的内容")
        if len(query) > MAX_QUERY:
            raise ValueError(f"查找内容不能超过 {MAX_QUERY} 个字")
        item, bases = self._acquire(owner_id), frozenset(base_ids)
        async with item.lock:
            documents = await asyncio.to_thread(self._refresh, item.index, owner_id)
        by_keyword, (by_vector, notice) = await asyncio.gather(
            asyncio.to_thread(item.index.by_keyword, query, bases, CANDIDATES),
            self._by_vector(item.index, documents, bases, query))
        hits = await asyncio.to_thread(self._hits, documents, by_keyword, by_vector)
        return SearchResult(hits, notice)

    async def search_records(self, owner_id: str, base_ids: Collection[str], query: str) -> Record:
        """给界面使用的检索结果：hits 和 notice，字段与 SearchResult 相同。"""
        return asdict(await self.search(owner_id, base_ids, query))

    def close(self) -> None:
        for item in self._loaded.values():
            if item.expiry:
                item.expiry.cancel()
        self._loaded.clear()

    # ── 索引 ─────────────────────────────────────────────────────

    def _acquire(self, owner_id: str) -> _Loaded:
        item = self._loaded.setdefault(owner_id, _Loaded(self._new_index()))
        if item.expiry:
            item.expiry.cancel()
        item.expiry = asyncio.get_running_loop().call_later(IDLE_SECONDS, self._loaded.pop, owner_id, None)
        return item

    def _refresh(self, index: ChunkIndex, owner_id: str) -> dict[str, Record]:
        """只读取新增和变化的资料。每次检索前比较一次，所以不需要在修改资料时通知这里。"""
        documents = {item["document_id"]: item for item in self._documents.list_by_owner(owner_id) if searchable(item)}
        current = index.revisions()
        for document_id in current.keys() - documents.keys():
            index.remove(document_id)
        for document_id, document in documents.items():
            wanted = revision(document)
            if current.get(document_id) != wanted:
                index.put(document_id, document["base_id"], wanted, self._chunks.for_index(document))
        return documents

    async def _by_vector(self, index: ChunkIndex, documents: dict[str, Record], bases: frozenset[str],
                         query: str) -> tuple[list[IndexHit], str]:
        """向量服务出错时只用关键词，并在结果里说明。"""
        model = self._embedder.model
        if not model or not any(item["embedding_model"] == model and item["base_id"] in bases
                                for item in documents.values()):
            return [], ""
        try:
            async with asyncio.timeout(QUERY_TIMEOUT):
                vector = (await self._embedder.embed([query]))[0]
        except (EmbeddingFailed, TimeoutError) as exc:
            log.warning("Knowledge search continues without vectors: %s", exc or "timeout")
            return [], "向量服务暂时不可用，这次只用了关键词"
        return await asyncio.to_thread(index.by_vector, vector, bases, CANDIDATES), ""

    def _hits(self, documents: dict[str, Record], by_keyword: list[IndexHit],
              by_vector: list[IndexHit]) -> list[KnowledgeHit]:
        keyword = {(hit.document_id, hit.position): hit.score for hit in by_keyword}
        vector = {(hit.document_id, hit.position): hit.score for hit in by_vector}
        keys = merge_rankings(list(keyword), list(vector))[:MAX_HITS]
        texts = self._texts(keys)
        hits = [KnowledgeHit(documents[key[0]]["base_id"], key[0], documents[key[0]]["name"], texts[key],
                             keyword.get(key), vector.get(key)) for key in keys if key in texts and key[0] in documents]
        return within_budget(((hit, hit.chunk.text) for hit in hits), MAX_TOKENS)

    def _texts(self, keys: list[tuple[str, int]]) -> dict[tuple[str, int], Chunk]:
        wanted: dict[str, list[int]] = {}
        for document_id, position in keys:
            wanted.setdefault(document_id, []).append(position)
        return {(document_id, chunk.position): chunk for document_id, positions in wanted.items()
                for chunk in self._chunks.select(document_id, positions)}

    # ── 读取前后文 ───────────────────────────────────────────────

    async def read(self, owner_id: str, base_ids: Collection[str], document_id: str, start: int,
                   count: int) -> tuple[Record, list[Chunk]]:
        """按顺序读取资料的一部分，总长度与检索结果的上限相同。"""
        document = await asyncio.to_thread(self._documents.get, document_id)
        if (document is None or document["owner_id"] != owner_id or document["base_id"] not in base_ids
                or not searchable(document)):
            raise KeyError("资料不存在，或者不在这次可以查的范围里")
        chunks = await asyncio.to_thread(self._chunks.page, document_id, max(start, 0), min(max(count, 1), MAX_HITS))
        return document, within_budget(((chunk, chunk.text) for chunk in chunks), MAX_TOKENS)
