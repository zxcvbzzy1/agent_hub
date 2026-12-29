"""主智能体请其他智能体参与时的范围和上限。"""
from __future__ import annotations

import asyncio

from domain.agent.definition import AgentDefinition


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
        self._count = 0
        self._slots = asyncio.Semaphore(max_parallel)

    def resolve(self, agent_id: str) -> AgentDefinition:
        if agent_id not in self.available:
            raise ValueError(f"不能请这个智能体: {agent_id}。可选: {', '.join(self.available) or '无'}")
        return self.available[agent_id]

    def reserve(self) -> asyncio.Semaphore:
        if self._count >= self.max_total:
            raise ValueError(f"本次任务最多请 {self.max_total} 次智能体，已经用完，请自己完成剩余部分")
        self._count += 1
        return self._slots

    def joined(self, agent_id: str) -> None:
        self.invited.append(agent_id)

    def missing(self) -> list[AgentDefinition]:
        return [self.available[agent_id] for agent_id in self.required if agent_id not in self.invited]
