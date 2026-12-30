"""把解析后的原文切成适合检索的片段。"""
from __future__ import annotations

import re
from collections.abc import Iterable, Iterator

from domain.knowledge.models import Chunk, Section
from domain.memory.long.chunking import EstimatedTokenCounter, LineChunker

TARGET_TOKENS = 500
# 一个字符最多算 1 个 token，所以不超过这个长度的行不需要再切。
MAX_LINE_CHARS = TARGET_TOKENS
_SENTENCE = re.compile(r".+?(?:[。！？；!?;]+|\.(?=\s)|$)")
_BLANK_LINES = re.compile(r"\n{3,}")


def _pieces(line: str) -> Iterator[str]:
    """过长的行先按句子切开，没有标点时按长度切。"""
    if len(line) <= MAX_LINE_CHARS:
        yield line
        return
    current = ""
    for sentence in _SENTENCE.findall(line):
        for start in range(0, len(sentence), MAX_LINE_CHARS):
            part = sentence[start:start + MAX_LINE_CHARS]
            if current and len(current) + len(part) > MAX_LINE_CHARS:
                yield current
                current = ""
            current += part
    if current:
        yield current


def _normalize(text: str) -> str:
    lines = (piece for line in text.splitlines() for piece in _pieces(line.rstrip()))
    return _BLANK_LINES.sub("\n\n", "\n".join(lines)).strip()


def split_sections(sections: Iterable[Section]) -> list[Chunk]:
    """标题和页码变化时重新开始一段，所以每段只有一个标题和一个页码。"""
    chunker = LineChunker(EstimatedTokenCounter(), TARGET_TOKENS)
    chunks: list[Chunk] = []
    for section in sections:
        text = _normalize(section.text)
        if not text:
            continue
        for item in chunker.split(text, {"start_line": 1, "end_line": len(text.splitlines())}):
            chunks.append(Chunk(len(chunks), item["content"].strip("\n"), section.heading, section.page))
    return chunks
