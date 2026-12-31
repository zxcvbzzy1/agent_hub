"""工具适配器：权限、审批、执行、事件和反馈记录都在这里完成。"""
from __future__ import annotations

import json
import logging
import time
import uuid
from typing import Any

from application.events import HumanConfirmationService, RunEvents
from application.permissions import PermissionService
from application.ports.agents import Observer
from application.tooling.binding import ToolBinding, ToolContext
from application.tooling.registry import ToolRegistry
from domain.agent.agent import Agent
from domain.execution import ensure_execution_active
from domain.tool import ReviewDecision, Tool, ToolError, ToolResult

log = logging.getLogger(__name__)


def respond_text(tool_name: str, result: ToolResult) -> str:
    """空结果会让模型误以为调用没有生效，所以补一句说明。"""
    value = result.respond
    if value is None or (isinstance(value, str) and not value.strip()):
        return (f"（工具 {tool_name} 执行成功，无返回内容）" if result.success
                else f"（工具 {tool_name} 执行失败，无错误信息）")
    return value if isinstance(value, str) else json.dumps(value, ensure_ascii=False, default=str)


class ToolInvoker:
    def __init__(self, registry: ToolRegistry, events: RunEvents, confirmations: HumanConfirmationService,
                 permissions: PermissionService, observer: Observer):
        self._registry, self._events = registry, events
        self._confirmations, self._permissions, self._observer = confirmations, permissions, observer

    def available(self, agent: Agent) -> list[Tool]:
        names = set(agent.tool_names())
        return [tool for tool in self._registry.tools() if tool.name in names]

    async def invoke(self, agent: Agent, name: str, arguments: dict[str, Any], *, think: str = "",
                     reasoning: str = "", call_id: str = "") -> ToolResult:
        """执行模型选择的工具。普通错误作为失败结果返回，取消会继续向上抛。"""
        binding = self._registry.get(name)
        if binding is None or name not in agent.tool_names():
            result = ToolResult(False, f"不可使用工具: {name}")
            agent.record_tool(name, arguments, result.respond, success=False, think=think, reasoning=reasoning)
            return result
        return await self._run(agent, binding, arguments, think, reasoning, call_id)

    async def invoke_system(self, agent: Agent, name: str, arguments: dict[str, Any], reasoning: str) -> ToolResult:
        """系统代替模型发起的调用，例如容量不足时询问用户，不受智能体工具范围限制。"""
        binding = self._registry.get(name)
        if binding is None:
            raise RuntimeError(f"工具没有登记: {name}")
        return await self._run(agent, binding, arguments, "", reasoning, "")

    async def _run(self, agent: Agent, binding: ToolBinding, arguments: dict[str, Any], think: str,
                   reasoning: str, call_id: str) -> ToolResult:
        tool, call_id = binding.tool, call_id or str(uuid.uuid4())
        await self._publish(agent, tool, "called", call_id, {"arguments": arguments})
        with self._observer.tool(agent, tool.name, arguments) as span:
            result = await self._execute(agent, binding, arguments, call_id)
            text = respond_text(tool.name, result)
            span.finish(text, success=result.success)
        agent.record_tool(tool.name, arguments, text, success=result.success, think=think, reasoning=reasoning)
        await self._publish(agent, tool, "succeeded" if result.success else "failed", call_id,
                            {"arguments": {}, "respond": result.respond, "success": result.success})
        return ToolResult(result.success, text)

    async def _execute(self, agent: Agent, binding: ToolBinding, arguments: dict[str, Any], call_id: str) -> ToolResult:
        tool = binding.tool
        try:
            if not isinstance(arguments, dict):
                raise ToolError("工具参数必须是 JSON 对象")
            rejected = await self._review(agent, binding, arguments, call_id)
            if rejected is not None:
                return rejected
            # 等待审批期间权限可能已经失效，执行前再检查一次。
            await ensure_execution_active()
            context = ToolContext(agent, agent.run_id, call_id, self._artifact_publisher(agent))
            value = await binding.handler(context, arguments)
            return value if isinstance(value, ToolResult) else ToolResult(True, value)
        except ToolError as exc:
            return ToolResult(False, str(exc))
        except Exception as exc:
            log.exception("Tool failed: run=%s agent=%s tool=%s", agent.run_id, agent.id, tool.name)
            return ToolResult(False, f"工具 {tool.name} 执行异常（{type(exc).__name__}）：{exc}")

    async def _review(self, agent: Agent, binding: ToolBinding, arguments: dict[str, Any],
                      call_id: str) -> ToolResult | None:
        """允许执行时返回 None。"""
        reviewed = binding.review(agent, arguments) if binding.review else ReviewDecision("allow")
        decision = await self._permissions.judge(agent, binding.tool.name, reviewed)
        if decision.verdict == "allow":
            if reviewed.verdict != "allow":
                await self._publish(agent, binding.tool, "permitted", call_id, {
                    "reason": decision.reason, "permissions": [item.to_dict() for item in decision.permissions]})
            return None
        if decision.verdict == "reject":
            return ToolResult(False, decision.reason)
        answer = await self._confirmations.request_approval(agent, binding.tool, arguments, decision.reason,
                                                            decision.permissions)
        return None if answer["approved"] else ToolResult(False, answer["reason"])

    async def _publish(self, agent: Agent, tool: Tool, phase: str, call_id: str, payload: dict[str, Any]) -> None:
        name = f"tool.{phase}"
        await self._events.publish_agent(agent, name, {
            "tool_name": tool.name, "tool_field": tool.field, "event_name": f"{tool.event_prefix}.{phase}",
            "frontend_event_name": name, "call_id": call_id, "created_at": time.time(), **payload})

    def _artifact_publisher(self, agent: Agent):
        async def publish(name: str, payload: dict[str, Any]) -> None:
            await self._events.publish_agent(agent, name, {
                "event_name": name, "frontend_event_name": name, "created_at": time.time(), **payload})
        return publish
