"""主智能体请其他智能体参与时的范围和上限，以及每次委派的进展。"""
from __future__ import annotations

import asyncio
import time
from collections.abc import Callable
from dataclasses import dataclass, field

from domain.agent.definition import AgentDefinition

QUEUED = "queued"
RUNNING = "running"
FINISHED = "finished"
FAILED = "failed"
STOPPED = "stopped"
_LABELS = {QUEUED: "排队中", RUNNING: "执行中", FINISHED: "已完成", FAILED: "执行失败", STOPPED: "已停止"}


@dataclass(eq=False)
class Delegation:
    """交给另一个智能体的一次任务，在后台执行。"""

    delegation_id: str
    name: str
    status: str = QUEUED
    result: str = ""
    # 结果已经交给主智能体。
    read: bool = False
    # 已经提醒过主智能体来读取结果。
    notified: bool = False
    created_at: float = field(default_factory=time.monotonic)
    worker: asyncio.Task | None = None
    # 正在由我们停止，区别于它自己取消了任务。
    stopping: bool = False

    @property
    def active(self) -> bool:
        return self.status in {QUEUED, RUNNING}

    @property
    def title(self) -> str:
        return f"{self.delegation_id}「{self.name}」"

    def describe(self) -> str:
        """给主智能体看的状态，已经结束的附上结果。"""
        if self.active:
            return f"- {self.title}：{_LABELS[self.status]}，已经过 {time.monotonic() - self.created_at:.0f} 秒"
        return f"## {self.title}：{_LABELS[self.status]}\n{self.result or '（没有返回内容）'}"


class DelegationScope:
    """一次运行内共用。被请来的智能体没有这个对象，因此不能再请别人。"""

    def __init__(self, available: list[AgentDefinition], *, required: list[str] = (),
                 max_parallel: int = 3, max_total: int = 10):
        self.available = {item.agent_id: item for item in available}
        self.required = tuple(dict.fromkeys(required))
        unknown = [agent_id for agent_id in self.required if agent_id not in self.available]
        if unknown:
            raise ValueError(f"必须参与的智能体不在可用名单里: {unknown}")
        # 用户点名的智能体至少各有一次机会。
        self.max_total = max(max_total, len(self.required))
        self.invited: list[str] = []
        self.delegations: dict[str, Delegation] = {}
        self.slots = asyncio.Semaphore(max_parallel)
        # 智能体自己取消了任务时调用，由执行过程设置。
        self.on_cancelled: Callable[[asyncio.CancelledError], None] = lambda exc: None
        self._reminded = False

    def resolve(self, agent_id: str) -> AgentDefinition:
        if agent_id not in self.available:
            raise ValueError(f"不能请这个智能体: {agent_id}。可选: {', '.join(self.available) or '无'}")
        return self.available[agent_id]

    def missing(self) -> list[AgentDefinition]:
        return [self.available[agent_id] for agent_id in self.required if agent_id not in self.invited]

    # ── 委派的进展 ───────────────────────────────────────────────

    def add(self, agent_id: str, name: str) -> Delegation:
        if len(self.delegations) >= self.max_total:
            raise ValueError(f"本次任务最多请 {self.max_total} 次智能体，已经用完，请自己完成剩余部分")
        item = Delegation(f"d{len(self.delegations) + 1}", name)
        self.delegations[item.delegation_id] = item
        self.invited.append(agent_id)
        self._reminded = False
        return item

    def find(self, delegation_id: str) -> Delegation:
        if delegation_id not in self.delegations:
            raise ValueError(f"没有这个委派: {delegation_id}。可选: {', '.join(self.delegations) or '无'}")
        return self.delegations[delegation_id]

    def active(self) -> list[Delegation]:
        return [item for item in self.delegations.values() if item.active]

    def unread(self) -> list[Delegation]:
        """已经结束，但结果还没有交给主智能体的。"""
        return [item for item in self.delegations.values() if not item.active and not item.read]

    def take_results(self) -> list[Delegation]:
        items = self.unread()
        for item in items:
            item.read = True
        self._reminded = False
        return items

    def notice(self) -> str:
        """主智能体忙自己的事时，提醒它有新的结果。每个结果只提醒一次。"""
        items = [item for item in self.unread() if not item.notified]
        for item in items:
            item.notified = True
        return "、".join(f"{item.title}{_LABELS[item.status]}" for item in items)

    def reminder(self) -> str | None:
        """主智能体准备结束、但还有委派没有处理时提醒一次。之后仍然结束，就停止没有完成的。"""
        items = [*self.active(), *self.unread()]
        if not items or self._reminded:
            return None
        self._reminded = True
        names = "、".join(f"{item.title}{_LABELS[item.status]}" for item in items)
        return (f"还有委派没有处理：{names}。需要它们的结果时，用 wait_agents 等待并读取，不要只输出文字。"
                "确定不再需要时，直接给出完整的最终结果，还没有完成的会被停止。")
