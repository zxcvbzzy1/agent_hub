"""知识库的存储、解析、向量服务和检索索引。"""
from __future__ import annotations

from collections.abc import Collection, Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any, Protocol

from domain.knowledge.models import Chunk, Section

Record = dict[str, Any]


class ParseFailed(Exception):
    """资料无法解析，文字会作为失败原因展示给用户。"""


class EmbeddingFailed(Exception):
    """向量服务没有返回可用的结果，文字会展示给用户。"""


@dataclass(frozen=True)
class IndexedChunk:
    """建立索引需要的内容。没有向量时 vector 为空。"""

    position: int
    text: str
    vector: bytes = b""


@dataclass(frozen=True)
class IndexHit:
    document_id: str
    position: int
    score: float


class KnowledgeBaseRepository(Protocol):
    """正在删除的知识库不会再返回，只能通过 list_deleting 找到。"""

    def list_owned(self, owner_id: str) -> list[Record]: ...

    def find(self, owner_id: str, base_id: str) -> Record | None: ...

    def create(self, record: Record) -> Record: ...

    def update(self, base_id: str, changes: Record) -> Record | None: ...

    def list_deleting(self) -> list[Record]: ...

    def delete(self, base_id: str) -> int: ...


class KnowledgeDocumentRepository(Protocol):
    def create(self, record: Record) -> tuple[Record, bool]:
        """同一个知识库里内容相同的资料只保存一份。返回已保存的记录，以及这次是否新建。"""
        ...

    def get(self, document_id: str) -> Record | None: ...

    def list_by_base(self, base_id: str) -> list[Record]: ...

    def list_by_owner(self, owner_id: str) -> list[Record]: ...

    def update(self, document_id: str, changes: Record) -> Record | None:
        """资料已经删除时返回 None，不会重新创建。"""
        ...

    def list_unfinished(self) -> list[str]: ...

    def list_outdated(self, embedding_model: str) -> list[str]:
        """已经可以使用，但向量不是用这个模型算完的资料。"""
        ...

    def delete(self, document_id: str) -> int: ...

    def sha_in_use(self, sha256: str) -> bool: ...


class KnowledgeChunkRepository(Protocol):
    def replace(self, document: Record, chunks: Sequence[Chunk]) -> None: ...

    def count(self, owner_id: str, *, excluding: str = "") -> int: ...

    def page(self, document_id: str, start: int, limit: int) -> list[Chunk]: ...

    def select(self, document_id: str, positions: Collection[int]) -> list[Chunk]: ...

    def for_index(self, document: Record) -> list[IndexedChunk]:
        """向量没有全部算完时不返回向量。"""
        ...

    def without_vector(self, document_id: str, embedding_model: str) -> list[Chunk]: ...

    def save_vectors(self, document_id: str, embedding_model: str, vectors: dict[int, bytes]) -> None: ...

    def delete(self, document_id: str) -> int: ...


class DocumentParser(Protocol):
    def supports(self, name: str) -> bool: ...

    async def parse(self, path: Path, name: str) -> list[Section]:
        """无法解析、超时或没有文字时抛 ParseFailed。"""
        ...


class Embedder(Protocol):
    """model 是向量的标识，不同标识的向量不能互相比较。没有配置向量服务时为空。"""

    model: str

    async def embed(self, texts: Sequence[str]) -> list[bytes]:
        """返回归一化的 float32 向量，顺序与 texts 一致。失败时抛 EmbeddingFailed。"""
        ...

    async def close(self) -> None: ...


class ChunkIndex(Protocol):
    """一个用户的全部资料的内存索引。revision 变化表示资料的内容或向量已经更新。"""

    def revisions(self) -> dict[str, str]: ...

    def put(self, document_id: str, base_id: str, revision: str, chunks: Sequence[IndexedChunk]) -> None: ...

    def remove(self, document_id: str) -> None: ...

    def by_keyword(self, query: str, base_ids: Collection[str], limit: int) -> list[IndexHit]: ...

    def by_vector(self, vector: bytes, base_ids: Collection[str], limit: int) -> list[IndexHit]: ...
