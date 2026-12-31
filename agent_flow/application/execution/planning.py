"""计划模式里智能体的调用方式，以及计划事件的记录。"""
from __future__ import annotations

import uuid
from typing import Any

from application.events import RunEvents
from application.execution.executor import AgentExecutionService
from application.ports.agents import AgentRunner, AgentTextModel, Observer
from domain.agent.agent import Agent
from domain.agent.prompts import PLAN_SUMMARY

SUMMARY_ROLE = "plan_summary"


class PlanProgress:
    """保存计划快照并发布事件，同时让一个步骤的事件使用同一个执行编号。"""

    def __init__(self, run_id: str, states, events: RunEvents):
        self._run_id, self._states, self._events = run_id, states, events
        self._executions: dict[str, str] = {}

    def execution_id(self, step_id: str) -> str:
        return self._executions.setdefault(step_id, str(uuid.uuid4()))

    async def publish(self, name: str, payload: dict[str, Any]) -> None:
        if payload.get("plan"):
            await self._states.update(self._run_id, {"plan": payload["plan"]})
        step_id = payload.get("step_id") or (payload.get("step") or {}).get("step_id", "")
        extra = {"execution_id": self.execution_id(step_id)} if step_id else {}
        await self._events.publish(self._run_id, name, {**payload, **extra})


class AgentPlanCrew:
    def __init__(self, runner: AgentRunner, executor: AgentExecutionService, model: AgentTextModel,
                 events: RunEvents, observer: Observer, progress: PlanProgress):
        self._runner, self._executor, self._model = runner, executor, model
        self._events, self._observer, self._progress = events, observer, progress

    async def generate_plan(self, planner: Agent, state: dict, executor_ids: list[str]) -> list[dict]:
        async with self._events.execution(planner, phase="generate_plan"):
            with self._observer.agent(planner, "generate_plan"):
                return await self._runner.generate_plan(planner, state, executor_ids)

    async def replan(self, planner: Agent, state: dict) -> dict[str, Any]:
        async with self._events.execution(planner, phase="replan"):
            with self._observer.agent(planner, "replan"):
                return await self._runner.replan(planner, state)

    async def summarize(self, planner: Agent, state: dict) -> str:
        async with self._events.execution(planner, phase="summarize"):
            with self._observer.agent(planner, "summarize"):
                merged = {**planner.states, **state}
                await planner.context_engine.prepare(merged)
                final = await self._model.complete(planner, [
                    {"role": "system", "content": f"{planner.system_prompt()}\n\n{PLAN_SUMMARY}"},
                    {"role": "user", "content": planner.context_engine.build(merged)},
                    *({"role": "user", "content": text} for text in planner.guidance or [])], role=SUMMARY_ROLE)
                await self._events.publish_agent(planner, "planner.final", {"planner_id": planner.id, "final": final})
                return final

    async def execute(self, executor: Agent, prompt: str, step_id: str) -> None:
        async with self._events.execution(executor, step_id=step_id,
                                          execution_id=self._progress.execution_id(step_id)):
            with self._observer.agent(executor, "execute"):
                await self._executor.execute(executor, prompt)


