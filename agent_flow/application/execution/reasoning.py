"""推理过程的运行事件。两种工具调用方式共用，保证前端看到的内容一致。"""
from __future__ import annotations

from typing import Any

from application.events import RunEvents
from domain.agent.agent import Agent


class ReasoningReporter:
    def __init__(self, events: RunEvents):
        self._events = events

    async def think(self, agent: Agent, text: str) -> None:
        if text:
            await self._events.publish_agent(agent, "agent.think", {"think": text})

    async def tool_reasoning(self, agent: Agent, tool_name: str, arguments: Any, reasoning: str) -> None:
        if reasoning:
            await self._events.publish_agent(agent, "agent.tool.reasoning", {
                "tool_name": tool_name, "reasoning": reasoning, "arguments": arguments})

    async def finish(self, agent: Agent, final: str, reason: str) -> None:
        agent.finish(final, reason)
        await self._events.publish_agent(agent, "agent.final", {
            "finish_reason": reason, "final": agent.ctx.task.final})

    async def plan_generated(self, planner: Agent, data: dict[str, Any]) -> None:
        await self._events.publish_agent(planner, "planner.plan.generated", {
            "planner_id": planner.id, "steps": data.get("steps", []), "raw": data})

    async def replan_decided(self, planner: Agent, data: dict[str, Any]) -> None:
        await self._events.publish_agent(planner, "planner.replan.reasoning", {
            "planner_id": planner.id, "action": data.get("action", ""), "reason": data.get("reason", ""),
            "steps": data.get("steps", []), "raw": data})
