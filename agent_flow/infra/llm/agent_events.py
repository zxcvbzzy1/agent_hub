"""两种工具调用方式共用的调用角色和运行事件，保证前端看到的内容一致。"""
from __future__ import annotations

from typing import Any

from application.ports.agents import ModelCalls
from domain.agent.agent import Agent

EXECUTOR_ROLE = "executor_think"
PLAN_ROLE = "plan_generate"
REPLAN_ROLE = "plan_replan"
REPLAN_ACTIONS = ("continue", "replan", "finish")


class AgentEvents:
    def __init__(self, calls: ModelCalls):
        self._calls = calls

    async def think(self, agent: Agent, text: str) -> None:
        if text:
            await self._calls.publish(agent, "agent.think", {"think": text})

    async def tool_reasoning(self, agent: Agent, tool_name: str, arguments: Any, reasoning: str) -> None:
        if reasoning:
            await self._calls.publish(agent, "agent.tool.reasoning", {
                "tool_name": tool_name, "reasoning": reasoning, "arguments": arguments})

    async def finish(self, agent: Agent, final: str, reason: str) -> None:
        agent.finish(final, reason)
        await self._calls.publish(agent, "agent.final", {
            "finish_reason": reason, "final": agent.states["final"]})

    async def plan_generated(self, planner: Agent, data: dict[str, Any]) -> None:
        await self._calls.publish(planner, "planner.plan.generated", {
            "planner_id": planner.id, "steps": data.get("steps", []), "raw": data})

    async def replan_decided(self, planner: Agent, data: dict[str, Any]) -> None:
        await self._calls.publish(planner, "planner.replan.reasoning", {
            "planner_id": planner.id, "action": data.get("action", ""), "reason": data.get("reason", ""),
            "steps": data.get("steps", []), "raw": data})


def image_blocks(agent: Agent) -> list[dict[str, Any]]:
    """模型服务接受的图片格式，同一张图只发一次。"""
    return [{"type": "file", "file_id": file_id} for file_id in dict.fromkeys(agent.image_files.values())]
