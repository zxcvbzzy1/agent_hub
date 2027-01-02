"""主智能体请其他智能体参与的工具：委派、等待和停止。对方在后台执行，只有 wait_agents 会等待。"""
from __future__ import annotations

from typing import Any

from application.execution.delegation import DelegationService
from application.tooling.binding import ToolBinding, ToolContext
from domain.agent.images import IMAGE_SCHEMA
from domain.tool import DELEGATE_TOOL, STOP_AGENT_TOOL, WAIT_AGENTS_TOOL, Tool, ToolError

DELEGATE_AGENT = Tool(
    name=DELEGATE_TOOL, assignable=False, field="system",
    description="请另一个智能体完成一项独立任务。马上返回 delegation_id，对方在后台执行，结果用 wait_agents 读取。"
                "agent_id 请已有的智能体，只能从上下文列出的名单里选；"
                "agent_type 请临时智能体：react 执行普通任务，vlm 查看图片并返回文字。两者必须且只能提供一个。"
                "对方看不到聊天历史，请在 task 里写清楚任务、背景和期望的结果，需要图片时用 images 传引用。"
                "请对方看图时，写明要回答的问题，让它描述看到的内容和大致位置。不要让它给出精确的像素坐标，需要时自己用工具测量。",
    input_schema={"type": "object", "properties": {
        "agent_id": {"type": "string", "description": "已有智能体的 agent_id"},
        "agent_type": {"type": "string", "enum": ["react", "vlm"], "description": "临时智能体的类型"},
        "task": {"type": "string", "minLength": 1}, "images": IMAGE_SCHEMA}, "required": ["task"]})

WAIT_AGENTS = Tool(
    name=WAIT_AGENTS_TOOL, assignable=False, approval_configurable=False, field="system",
    description="等待用 delegate_agent 请来的智能体，返回新完成的结果和还在执行的名单，每个结果只返回一次。"
                "默认有一个完成就返回，all 为 true 时等全部完成。收到用户的新消息时会提前返回。"
                "在 delegate_agent 返回之后的下一轮调用。",
    input_schema={"type": "object", "properties": {
        "all": {"type": "boolean", "description": "需要全部结果才能继续时设为 true，默认 false"}}})

STOP_AGENT = Tool(
    name=STOP_AGENT_TOOL, assignable=False, approval_configurable=False, field="system",
    description="停掉一个用 delegate_agent 请来、还没有完成的智能体。它已经做的修改会保留，不会返回结果。",
    input_schema={"type": "object", "properties": {
        "delegation_id": {"type": "string", "description": "delegate_agent 返回的编号，例如 d1"}},
        "required": ["delegation_id"]})


def delegate_agent_tool(delegation: DelegationService) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        item = await delegation.delegate(
            context.agent, task=arguments.get("task", ""), agent_id=arguments.get("agent_id") or "",
            agent_type=arguments.get("agent_type") or "", images=arguments.get("images"))
        return (f"已经请「{item.name}」在后台执行（delegation_id: {item.delegation_id}）。"
                "可以继续做其他事，没有其他事可做时用 wait_agents 等待结果。")
    return ToolBinding(DELEGATE_AGENT, handle)


def wait_agents_tool(delegation: DelegationService) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        done, running, messaged = await delegation.wait(context.agent, everyone=arguments.get("all") is True)
        parts = [item.describe() for item in done]
        if messaged:
            parts.append("收到了新消息，所以提前返回。请先处理消息，之后仍然需要结果时再次调用 wait_agents。")
        if running:
            parts.append("\n".join(["还没有完成：", *(item.describe() for item in running)]))
        return "\n\n".join(parts)
    return ToolBinding(WAIT_AGENTS, handle)


def stop_agent_tool(delegation: DelegationService) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        delegation_id = arguments.get("delegation_id")
        if not isinstance(delegation_id, str) or not delegation_id.strip():
            raise ToolError("缺少 delegation_id")
        item, stopped = await delegation.stop(context.agent, delegation_id.strip())
        if stopped:
            return f"已经停掉 {item.title}。"
        return f"{item.title} 已经结束，不用停止。" + ("" if item.read else "结果用 wait_agents 读取。")
    return ToolBinding(STOP_AGENT, handle)
