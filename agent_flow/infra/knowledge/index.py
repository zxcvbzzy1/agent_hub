"""一个用户全部资料的内存索引，用 numpy 数组保存。

关键词的算法和参数与 domain.retrieval.BM25Index 相同，分数一致。BM25Index 给每段文字各存一个字典，
知识库的段数多，占用的内存大约是这里的四倍，检索时间是一百倍以上，所以没有直接使用。
"""
from __future__ import annotations

import threading
from collections import Counter
from collections.abc import Collection, Sequence
from dataclasses import dataclass

import numpy as np

from application.ports.knowledge import IndexedChunk, IndexHit
from domain.retrieval import tokenize

K1, B = 1.5, 0.75


@dataclass(frozen=True)
class _Document:
    base_id: str
    revision: str
    positions: np.ndarray
    # 每个词在每段里出现的次数，三个数组一一对应。chunks 是段在这份资料里的序号。
    terms: np.ndarray
    chunks: np.ndarray
    counts: np.ndarray
    lengths: np.ndarray
    # 没有向量时为 None。
    vectors: np.ndarray | None


@dataclass(frozen=True)
class _Merged:
    """全部资料合在一起的只读结果。starts[t] 到 starts[t + 1] 是词 t 的倒排表。"""

    owners: list[str]
    owner_of: np.ndarray
    positions: np.ndarray
    base_of: list[str]
    starts: np.ndarray
    chunks: np.ndarray
    counts: np.ndarray
    lengths: np.ndarray
    average: float
    vectors: np.ndarray | None
    vector_chunks: np.ndarray

    def allowed(self, base_ids: Collection[str]) -> np.ndarray:
        return np.array([base in base_ids for base in self.base_of], dtype=bool)[self.owner_of]

    def hits(self, chunks: np.ndarray, scores: np.ndarray, limit: int) -> list[IndexHit]:
        # 分数相同时按资料和位置的顺序，保证每次结果一样。
        order = np.argsort(-scores, kind="stable")[:limit]
        return [IndexHit(self.owners[self.owner_of[chunk]], int(self.positions[chunk]), float(score))
                for chunk, score in zip(chunks[order], scores[order])]


class NumpyChunkIndex:
    def __init__(self) -> None:
        self._vocabulary: dict[str, int] = {}
        self._documents: dict[str, _Document] = {}
        self._merged: _Merged | None = None
        self._lock = threading.Lock()

    def revisions(self) -> dict[str, str]:
        with self._lock:
            return {document_id: item.revision for document_id, item in self._documents.items()}

    def put(self, document_id: str, base_id: str, revision: str, chunks: Sequence[IndexedChunk]) -> None:
        document = self._encode(base_id, revision, chunks)
        with self._lock:
            self._documents[document_id] = document
            self._merged = None

    def remove(self, document_id: str) -> None:
        with self._lock:
            self._documents.pop(document_id, None)
            self._merged = None

    def _encode(self, base_id: str, revision: str, chunks: Sequence[IndexedChunk]) -> _Document:
        terms: list[int] = []
        rows: list[int] = []
        counts: list[int] = []
        lengths = []
        for row, chunk in enumerate(chunks):
            found = Counter(tokenize(chunk.text))
            lengths.append(sum(found.values()))
            terms += [self._vocabulary.setdefault(term, len(self._vocabulary)) for term in found]
            rows += [row] * len(found)
            counts += found.values()
        vectors = None
        # 长度不一致说明不是同一个模型算出来的，不能放在一起比较。
        if chunks and chunks[0].vector and len({len(chunk.vector) for chunk in chunks}) == 1:
            vectors = np.frombuffer(b"".join(chunk.vector for chunk in chunks), dtype=np.float32).reshape(len(chunks), -1)
        return _Document(base_id, revision, np.array([chunk.position for chunk in chunks], dtype=np.int32),
                         np.array(terms, dtype=np.int32), np.array(rows, dtype=np.int32),
                         np.array(counts, dtype=np.uint16), np.array(lengths, dtype=np.float32), vectors)

    def _current(self) -> _Merged | None:
        with self._lock:
            if self._merged is None and self._documents:
                self._merged = _merge(self._documents, len(self._vocabulary))
            return self._merged

    def by_keyword(self, query: str, base_ids: Collection[str], limit: int) -> list[IndexHit]:
        merged = self._current()
        if merged is None or not merged.average:
            return []
        total, scores = len(merged.lengths), np.zeros(len(merged.lengths), dtype=np.float64)
        weight = K1 * (1 - B + B * merged.lengths / merged.average)
        for term in {self._vocabulary.get(word, -1) for word in tokenize(query)}:
            if not 0 <= term < len(merged.starts) - 1:
                continue
            part = slice(merged.starts[term], merged.starts[term + 1])
            chunks, counts = merged.chunks[part], merged.counts[part].astype(np.float64)
            idf = np.log1p((total - len(chunks) + 0.5) / (len(chunks) + 0.5))
            scores[chunks] += idf * counts * (K1 + 1) / (counts + weight[chunks])
        found = np.flatnonzero((scores > 0) & merged.allowed(base_ids))
        return merged.hits(found, scores[found], limit)

    def by_vector(self, vector: bytes, base_ids: Collection[str], limit: int) -> list[IndexHit]:
        merged, target = self._current(), np.frombuffer(vector, dtype=np.float32)
        if merged is None or merged.vectors is None or merged.vectors.shape[1] != len(target):
            return []
        # 向量已经归一化，点积就是余弦相似度。
        chosen = merged.allowed(base_ids)[merged.vector_chunks]
        return merged.hits(merged.vector_chunks[chosen], (merged.vectors @ target)[chosen], limit)


def _merge(documents: dict[str, _Document], vocabulary: int) -> _Merged:
    items = list(documents.values())
    sizes = [len(item.positions) for item in items]
    offsets = np.concatenate([[0], np.cumsum(sizes)]).astype(np.int32)
    terms = np.concatenate([item.terms for item in items])
    order = np.argsort(terms, kind="stable")
    chunks = np.concatenate([item.chunks + offset for item, offset in zip(items, offsets)])[order]
    lengths = np.concatenate([item.lengths for item in items])
    starts = np.concatenate([[0], np.cumsum(np.bincount(terms, minlength=vocabulary))])
    # 换模型的过程中可能有两种长度的向量，只用最多的那种。
    widths = Counter(item.vectors.shape[1] for item in items if item.vectors is not None)
    width = widths.most_common(1)[0][0] if widths else 0
    usable = [(item, offset) for item, offset in zip(items, offsets)
              if item.vectors is not None and item.vectors.shape[1] == width]
    return _Merged(
        owners=list(documents), owner_of=np.repeat(np.arange(len(items), dtype=np.int32), sizes),
        positions=np.concatenate([item.positions for item in items]), base_of=[item.base_id for item in items],
        starts=starts, chunks=chunks, counts=np.concatenate([item.counts for item in items])[order], lengths=lengths,
        average=float(lengths.mean()) if len(lengths) else 0.0,
        vectors=np.concatenate([item.vectors for item, _ in usable]) if usable else None,
        vector_chunks=np.concatenate([np.arange(len(item.positions), dtype=np.int32) + offset for item, offset in usable])
        if usable else np.zeros(0, dtype=np.int32))
