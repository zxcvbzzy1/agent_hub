"""用 SDK 运行智能体。权限、审批、事件和超时重试仍由现有的适配器处理。"""
from __future__ import annotations

from typing import Any

from agents import Agent as SdkAgent
from agents import RunConfig, Runner

from application.ports.agents import Guidance, ModelCalls, ToolCalls
from application.ports.training import TurnRecorder
from domain.agent.agent import Agent
from domain.agent.prompts import PLAN_EXPLORATION, REPLAN_TASK, plan_task
from infra.agents_sdk.model import GatewayModel, model_settings
from infra.agents_sdk.session import TurnSession
from infra.agents_sdk.tools import Submission, decision_submission, function_tools, plan_submission
from infra.agents_sdk.window import ConversationWindow
from infra.llm.agent_events import EXECUTOR_ROLE, PLAN_ROLE, REPLAN_ROLE, AgentEvents
from infra.llm.text_model import ModelDirectory

# 这些内容在原生方式里由工具定义和工具消息表达，不再写进提示词。
NATIVE_SECTIONS = frozenset({"available_tools", "tool_output", "task"})
MAX_REMINDERS = 3
EMPTY_REMINDER = "刚才没有输出任何内容。请继续完成任务，或直接给出最终结果。"


class NativeAgentRunner:
    def __init__(self, models: ModelDirectory, calls: ModelCalls, tools: ToolCalls, recorder: TurnRecorder,
                 guidance: Guidance, *, max_turns: int = 100, tracing: bool = False):
        self._models, self._calls, self._tools, self._recorder = models, calls, tools, recorder
        self._events, self._guidance = AgentEvents(calls), guidance
        self._max_turns, self._tracing = max_turns, tracing

    async def run(self, agent: Agent) -> None:
        def pending(final: str) -> str | None:
            if not final.strip():
                return EMPTY_REMINDER
            return agent.completion_check() if agent.completion_check else None

        final = await self._converse(agent, EXECUTOR_ROLE, agent.system_prompt(), agent.states, pending)
        if not final.strip():
            raise RuntimeError("模型多次没有返回内容")
        await self._events.finish(agent, final, "执行完成")

    async def generate_plan(self, planner: Agent, state: dict[str, Any], executor_ids: list[str]) -> list[dict]:
        data = await self._submit(planner, PLAN_ROLE, plan_task(executor_ids), state, plan_submission())
        if data is None:
            raise RuntimeError("模型没有提交计划")
        await self._events.plan_generated(planner, data)
        return data["steps"]

    async def replan(self, planner: Agent, state: dict[str, Any]) -> dict[str, Any]:
        data = await self._submit(planner, REPLAN_ROLE, REPLAN_TASK, state, decision_submission())
        if data is None:
            # 没有给出判断时保持原计划，不影响已经完成的步骤。
            data = {"action": "continue", "reason": "模型没有提交判断"}
        await self._events.replan_decided(planner, data)
        return data

    async def _submit(self, planner: Agent, role: str, task: str, state: dict[str, Any],
                      submission: Submission) -> dict[str, Any] | None:
        system = "\n\n".join([planner.system_prompt(), task, PLAN_EXPLORATION, f"完成后调用 {submission.name} 提交。"])

        def pending(_: str) -> str | None:
            return None if submission.value is not None else f"请调用 {submission.name} 工具提交结果，不要只输出文字。"

        await self._converse(planner, role, system, {**planner.states, **state}, pending, submission)
        return submission.value

    async def _converse(self, agent: Agent, role: str, system: str, state: dict[str, Any], pending,
                        submission: Submission | None = None) -> str:
        """运行到模型给出结果。pending 返回文字时，把它作为提醒再继续，最多提醒 3 次。"""
        gateway = self._models.gateway(agent)
        session = TurnSession(agent, role, self._tools.available(agent))
        model = GatewayModel(gateway, self._calls, session, self._recorder.begin(agent, role, gateway.model))
        sdk_agent = SdkAgent(
            name=agent.name, instructions=system, model=model,
            model_settings=model_settings(gateway), tools=function_tools(session.tools, self._tools, session))
        if submission is not None:
            sdk_agent.tools.append(submission.tool)
            sdk_agent.tool_use_behavior = submission.finished
        config = RunConfig(
            tracing_disabled=not self._tracing, workflow_name=agent.name, tool_not_found_behavior="return_error_to_model",
            call_model_input_filter=ConversationWindow(session, self._calls, gateway, self._guidance).filter)
        items: Any = [{"role": "user", "content": agent.context_engine.build(state, exclude=NATIVE_SECTIONS)}]
        for attempt in range(MAX_REMINDERS + 1):
            try:
                result = await Runner.run(sdk_agent, items, max_turns=self._max_turns, run_config=config)
            finally:
                session.ensure_active()
            final = str(result.final_output or "")
            reminder = pending(final)
            if reminder is None or attempt == MAX_REMINDERS:
                return final
            items = [*result.to_input_list(), {"role": "user", "content": reminder}]
        raise AssertionError("unreachable")
