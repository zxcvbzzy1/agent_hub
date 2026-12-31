"""系统代替智能体向用户提问。走正常的 ask_user 工具，回答会留在智能体的反馈里。"""
from __future__ import annotations

import json
from typing import Any, Protocol

from domain.agent.agent import Agent
from domain.execution import ensure_execution_active
from domain.tool import ASK_USER_TOOL, ToolResult


class SystemToolCalls(Protocol):
    async def invoke_system(self, agent: Agent, name: str, arguments: dict[str, Any], reasoning: str) -> ToolResult: ...


class SystemQuestions:
    def __init__(self, tools: SystemToolCalls):
        self._tools = tools

    async def ask(self, agent: Agent, questions: list[dict[str, Any]]) -> dict[str, Any]:
        await ensure_execution_active()
        result = await self._tools.invoke_system(agent, ASK_USER_TOOL, {"questions": questions}, "需要用户澄清后继续")
        await ensure_execution_active()
        if not result.success:
            raise RuntimeError(f"人工澄清不可用：{result.respond}")
        return json.loads(result.respond)

    async def clarify_replan(self, planner: Agent, error: str) -> str:
        """重规划多次不合法时由用户决定，返回 continue 或 replan。"""
        result = await self.ask(planner, [{
            "question": f"重规划连续三次依赖校验失败，原计划尚未变更。{error}。接下来如何处理？",
            "type": "single", "options": ["保留原计划继续", "补充要求后重新规划"]}])
        if result["answers"][0].get("selected_option_ids") == ["o1"]:
            return "continue"
        planner.record_error("replan_clarification", "用户要求重新规划，请结合刚才 ask_user 的回答修正候选图。")
        return "replan"
