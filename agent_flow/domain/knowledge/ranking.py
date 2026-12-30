"""合并关键词和向量两份排名，并控制返回给模型的总长度。"""
from __future__ import annotations

from collections.abc import Hashable, Iterable, Sequence
from typing import TypeVar

from domain.memory.long.chunking import EstimatedTokenCounter

# 倒数排名融合的常用取值，减小前几名之间的差距。
RANK_OFFSET = 60
Key = TypeVar("Key", bound=Hashable)
Item = TypeVar("Item")


def merge_rankings(*rankings: Sequence[Key]) -> list[Key]:
    """倒数排名融合。两种方式的分数不能直接相加，所以只用名次；都命中的排在前面。"""
    scores: dict[Key, float] = {}
    for ranking in rankings:
        for rank, key in enumerate(ranking, start=1):
            scores[key] = scores.get(key, 0.0) + 1 / (RANK_OFFSET + rank)
    # 排序是稳定的，分数相同时保持先出现的在前。
    return sorted(scores, key=scores.__getitem__, reverse=True)


def within_budget(items: Iterable[tuple[Item, str]], limit: int) -> list[Item]:
    """按顺序取到总长度上限为止，至少返回一项。"""
    counter, used, kept = EstimatedTokenCounter(), 0, []
    for item, text in items:
        used += counter.count(text)
        if kept and used > limit:
            break
        kept.append(item)
    return kept
