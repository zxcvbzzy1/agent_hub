"""知识库里的数据。"""
from __future__ import annotations

from dataclasses import dataclass, field


@dataclass(frozen=True)
class Section:
    """解析后的一段原文。没有页码的格式 page 为 0。"""

    text: str
    heading: str = ""
    page: int = 0


@dataclass(frozen=True)
class Chunk:
    """检索和引用的最小单位，position 是它在资料里的顺序。"""

    position: int
    text: str
    heading: str = ""
    page: int = 0


@dataclass(frozen=True)
class KnowledgeSource:
    """这次运行可以查的一个知识库。"""

    base_id: str
    name: str
    description: str = ""


@dataclass(frozen=True)
class KnowledgeHit:
    """检索到的一段资料。没有被某种方式命中时，对应的分数为 None。"""

    base_id: str
    document_id: str
    document_name: str
    chunk: Chunk
    keyword_score: float | None = None
    similarity: float | None = None

    @property
    def link(self) -> str:
        return document_link(self.base_id, self.document_id, self.chunk.position)


@dataclass(frozen=True)
class SearchResult:
    hits: list[KnowledgeHit] = field(default_factory=list)
    # 例如向量服务不可用，这次只用了关键词。
    notice: str = ""


def document_link(base_id: str, document_id: str, position: int) -> str:
    """前端打开资料并定位到这一段的地址。"""
    return f"/knowledge/{base_id}?doc={document_id}&chunk={position}"


def searchable_text(document_name: str, chunk_heading: str, text: str) -> str:
    """参与检索的内容。带上资料名和标题，只在标题里出现的词也能找到正文。"""
    return "\n".join(part for part in (document_name, chunk_heading, text) if part)
