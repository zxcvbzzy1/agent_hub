"""运行的状态：有哪几种、可以怎样变化、是否还在进行。数据库条件和 Redis 脚本也从这里取值。"""
from __future__ import annotations

PENDING = "pending"        # 已经创建，还没有开始
RUNNING = "running"
FINISHED = "finished"
FAILED = "failed"
CANCELLED = "cancelled"

# 每种状态可以变成哪些状态。不能再变化的就是结束状态。
TRANSITIONS: dict[str, frozenset[str]] = {
    PENDING: frozenset({RUNNING, FAILED, CANCELLED}),
    RUNNING: frozenset({FINISHED, FAILED, CANCELLED}),
    FINISHED: frozenset(),
    FAILED: frozenset(),
    CANCELLED: frozenset(),
}
ACTIVE_STATUSES = frozenset(status for status, targets in TRANSITIONS.items() if targets)
FINAL_STATUSES = frozenset(TRANSITIONS) - ACTIVE_STATUSES


def is_active(status: str | None) -> bool:
    """还在进行。没有状态时按已经结束处理。"""
    return status in ACTIVE_STATUSES


def is_final(status: str | None) -> bool:
    return status in FINAL_STATUSES


def sources_of(status: str) -> frozenset[str]:
    """哪些状态可以变成 status。"""
    return frozenset(source for source, targets in TRANSITIONS.items() if status in targets)
