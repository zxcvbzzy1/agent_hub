"""把现有工具交给 SDK 使用，以及提交计划用的工具。"""
from __future__ import annotations

import asyncio
import json
from collections.abc import Callable
from typing import Any

from agents import FunctionTool, FunctionToolResult, RunContextWrapper, ToolsToFinalOutputResult
from agents.tool_context import ToolContext

from application.ports.agents import ToolCalls
from domain.agent.plan.model import REPLAN_ACTIONS
from domain.tool import Tool
from infra.agents_sdk.session import TurnSession

_STEPS_SCHEMA = {
    "type": "array",
    "items": {"type": "object", "properties": {
        "step_id": {"type": "string", "description": "步骤编号，不能重复"},
        "title": {"type": "string", "description": "步骤标题"},
        "instruction": {"type": "string", "description": "步骤执行说明"},
        "executor_id": {"type": "string", "description": "可用 executor_id 之一"},
        "depends_on": {"type": "array", "items": {"type": "string"}, "description": "依赖的 step_id"}},
        "required": ["step_id", "title", "instruction", "executor_id"]}}
SUBMIT_PLAN_SCHEMA = {"type": "object", "properties": {"steps": {**_STEPS_SCHEMA, "minItems": 1}}, "required": ["steps"]}
SUBMIT_DECISION_SCHEMA = {"type": "object", "properties": {
    "action": {"type": "string", "enum": list(REPLAN_ACTIONS)},
    "reason": {"type": "string", "description": "判断的理由"},
    "steps": {**_STEPS_SCHEMA, "description": "action 为 replan 时必填"}}, "required": ["action", "reason"]}


def _arguments(raw: str) -> dict[str, Any]:
    value = json.loads(raw) if raw.strip() else {}
    if not isinstance(value, dict):
        raise ValueError("参数必须是 JSON 对象")
    return value


def function_tools(tools: list[Tool], calls: ToolCalls, session: TurnSession) -> list[FunctionTool]:
    return [_function_tool(tool, calls, session) for tool in tools]


def _function_tool(tool: Tool, calls: ToolCalls, session: TurnSession) -> FunctionTool:
    async def invoke(context: ToolContext, raw: str) -> str:
        session.ensure_active()
        try:
            arguments = _arguments(raw)
        except ValueError as exc:
            return f"工具参数不正确，请修正后重试：{exc}"
        try:
            result = await calls.invoke(session.agent, tool.name, arguments, think=session.think,
                                        reasoning=session.note, call_id=context.tool_call_id)
        except (asyncio.CancelledError, Exception) as exc:
            session.interrupted = session.interrupted or exc
            raise
        return result.respond

    return FunctionTool(name=tool.name, description=tool.description, on_invoke_tool=invoke, strict_json_schema=False,
                        params_json_schema={"type": "object", "properties": {}, **tool.input_schema})


class Submission:
    """planner 通过工具提交结果，提交成功后推理立即结束。"""

    def __init__(self, name: str, description: str, schema: dict[str, Any], check: Callable[[dict[str, Any]], str | None]):
        self.value: dict[str, Any] | None = None
        self.name, self._check = name, check
        self.tool = FunctionTool(name=name, description=description, params_json_schema=schema,
                                 on_invoke_tool=self._submit, strict_json_schema=False)

    async def _submit(self, _: ToolContext, raw: str) -> str:
        try:
            value = _arguments(raw)
        except ValueError as exc:
            return f"提交失败，参数不正确：{exc}"
        problem = self._check(value)
        if problem:
            return f"提交失败：{problem}"
        self.value = value
        return "已提交"

    def finished(self, _: RunContextWrapper[Any], __: list[FunctionToolResult]) -> ToolsToFinalOutputResult:
        return ToolsToFinalOutputResult(is_final_output=self.value is not None, final_output="")


def _valid_steps(value: dict[str, Any]) -> bool:
    steps = value.get("steps")
    return isinstance(steps, list) and bool(steps) and all(isinstance(step, dict) for step in steps)


def plan_submission() -> Submission:
    return Submission("submit_plan", "提交最终计划。信息足够后调用一次，不要用文字输出计划。", SUBMIT_PLAN_SCHEMA,
                      lambda value: None if _valid_steps(value) else "steps 必须是非空的步骤列表")


def decision_submission() -> Submission:
    def check(value: dict[str, Any]) -> str | None:
        if value.get("action") not in REPLAN_ACTIONS:
            return f"action 必须是 {'、'.join(REPLAN_ACTIONS)} 之一"
        return "action 为 replan 时必须提供 steps" if value["action"] == "replan" and not _valid_steps(value) else None
    return Submission("submit_decision", "提交对当前计划的判断，每次只提交一次。", SUBMIT_DECISION_SCHEMA, check)
