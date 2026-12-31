"""计划和步骤。"""
from __future__ import annotations

import time
import uuid
from dataclasses import dataclass, field
from typing import Literal, get_args

PlanStatus = Literal["pending", "in_progress", "done", "failed", "skipped"]
# 每批步骤完成后的决定：继续原计划、调整计划、提前结束。
ReplanAction = Literal["continue", "replan", "finish"]
REPLAN_ACTIONS: tuple[ReplanAction, ...] = get_args(ReplanAction)


@dataclass
class PlanStep:
    # 步骤唯一标识，用于依赖引用、replan 定位和状态追踪。
    step_id: str
    # 步骤短标题，用于人类阅读和 prompt 摘要。
    title: str
    # 执行前的任务说明，即这个步骤要让 executor 做什么。
    instruction: str = ""
    # 负责执行该步骤的 executor id。
    executor_id: str = ""
    # 依赖的 step_id 列表；依赖步骤 done 后本步骤才可调度。
    depends_on: list[str] = field(default_factory=list)
    # 执行后的完整观察结果，供后续步骤、replan 和 summary 使用。
    result_observation: str = ""
    # 调度状态：pending/in_progress/done/failed/skipped。
    status: PlanStatus = "pending"
    # 当前状态的简短原因，例如失败原因、跳过原因、执行完成原因。
    status_reason: str = ""
    # 步骤创建时间。
    created_at: float = field(default_factory=time.time)
    # 步骤最后更新时间。
    updated_at: float = field(default_factory=time.time)

    def to_dict(self) -> dict:
        return {
            "step_id":    self.step_id,
            "title":      self.title,
            "instruction": self.instruction,
            "executor_id": self.executor_id,
            "depends_on":  self.depends_on,
            "result_observation": self.result_observation,
            "status":     self.status,
            "status_reason": self.status_reason,
            "created_at": self.created_at,
            "updated_at": self.updated_at,
        }


@dataclass
class Plan:
    steps:     list[PlanStep] = field(default_factory=list)
    finished:  bool           = False
    summary:   str            = ""
    created_at: float         = field(default_factory=time.time)

    # ── 操作 ──────────────────────────────────────────────────────

    def add_steps(self, step_dicts: list[dict]) -> None:
        for s in step_dicts:
            self.steps.append(PlanStep(
                step_id=s.get("step_id", str(uuid.uuid4())[:8]),
                title=s.get("title", ""),
                instruction=s.get("instruction", ""),
                executor_id=s.get("executor_id", ""),
                depends_on=s.get("depends_on", []),
                result_observation=s.get("result_observation", ""),
            ))

    def to_dict(self) -> dict:
        return {
            "steps":    [s.to_dict() for s in self.steps],
            "finished": self.finished,
            "summary":  self.summary,
        }


def plan_from_dict(plan_dict: dict) -> Plan:
    plan = Plan()
    for s in plan_dict.get("steps", []):
        step = PlanStep(
            step_id=s["step_id"],
            title=s["title"],
            instruction=s.get("instruction", ""),
            executor_id=s.get("executor_id", ""),
            depends_on=s.get("depends_on", []),
            result_observation=s.get("result_observation", ""),
            status=s.get("status", "pending"),
            status_reason=s.get("status_reason", ""),
            created_at=s.get("created_at", 0),
            updated_at=s.get("updated_at", 0),
        )
        plan.steps.append(step)
    plan.finished = plan_dict.get("finished", False)
    plan.summary  = plan_dict.get("summary", "")
    return plan
