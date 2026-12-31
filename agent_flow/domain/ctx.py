"""智能体的上下文对象。domain 里的各个包只依赖这里，互相不导入。"""
from __future__ import annotations

from abc import ABC, abstractmethod
from dataclasses import dataclass, field

from domain.ctx_data import MaterialData, PlanData, RunScope, TaskData


@dataclass
class Ctx:
    """一个智能体在一次运行里的上下文。变量统一命名为 c。

    每组数据只由一处写入，其他地方只读，由 scripts/check_agent_flow_rules.py 检查：
    run       application/runs 创建，之后不变，所有智能体共用
    material  application/execution
    task      domain/agent/agent.py
    plan      domain/agent/plan
    """

    run: RunScope
    material: MaterialData = field(default_factory=MaterialData)
    task: TaskData = field(default_factory=TaskData)
    plan: PlanData = field(default_factory=PlanData)


class ContextProvider(ABC):
    """提示词里的一节。只读取 Ctx 和短期记忆并格式化，不做存储和管理。"""

    name: str
    enabled: bool = True

    @abstractmethod
    def get(self, c: Ctx) -> list[str]:
        ...
