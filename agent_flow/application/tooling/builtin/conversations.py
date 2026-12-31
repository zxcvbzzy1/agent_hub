"""主智能体派发子会话，以及同一组会话互相发消息的工具。来源会话和它派发的子会话是一组。

会话由 im_server 管理。工具登记一个请求，im_server 从运行事件里收到后马上处理，不需要用户确认。
对方的结果不在这里等待，完成后作为新消息送回当前会话。
"""
from __future__ import annotations

import json
from typing import Any, Protocol

from application.catalog.drafts import dispatch_draft
from application.tooling.binding import ToolBinding, ToolContext
from domain.agent.agent import Agent
from domain.tool import CREATE_CONVERSATION_TOOL, READ_CONVERSATION_TOOL, SEND_MESSAGE_TOOL, Tool, ToolError

MAX_READ = 20
_CONVERSATION_ID = {"type": "string", "description": "对方的 conversation_id，只能从上下文列出的会话里选"}

CREATE_CONVERSATION = Tool(
    name=CREATE_CONVERSATION_TOOL, assignable=False, field="conversation",
    description="派发一个子会话，让智能体在里面独立完成任务。立即返回 conversation_id，不等待任务完成；"
                "完成后结果会作为新消息送回当前会话。互相独立的任务可以在同一轮里派发多个，它们并行执行。"
                "对方看不到这里的聊天记录，message 要写清楚背景、任务和期望的结果。",
    input_schema={"type": "object", "properties": {
        "title": {"type": "string", "minLength": 1, "description": "简短的标题，说明任务"},
        "message": {"type": "string", "minLength": 1, "description": "交给子会话的任务"},
        "lead_agent_id": {"type": "string", "description": "负责的智能体，只能从上下文列出的名单里选。不填时由你自己的同一个智能体负责"},
        "mode": {"type": "string", "enum": ["react", "plan"], "description": "react 边想边做，plan 先制定计划，默认 react"}},
        "required": ["title", "message"]})

SEND_MESSAGE = Tool(
    name=SEND_MESSAGE_TOOL, assignable=False, field="conversation",
    description="给已经派发的子会话、派发当前会话的主智能体，或者并行的其他子会话发消息，例如补充要求、提问或通知。"
                "对方空闲时开始新任务，正在运行时会在它下一步之前读到。立即返回，对方处理完以后，结果会作为新消息送回当前会话。",
    input_schema={"type": "object", "properties": {
        "conversation_id": _CONVERSATION_ID, "message": {"type": "string", "minLength": 1},
        "notify_only": {"type": "boolean", "description": "只是通知，不需要对方答复。默认 false"}},
        "required": ["conversation_id", "message"]})

READ_CONVERSATION = Tool(
    name=READ_CONVERSATION_TOOL, assignable=False, field="conversation",
    description="查看其他会话的状态和最近的消息。用户可能直接在那里发过消息，需要最新情况时调用。"
                "结果会自动送回，不要为了等待结果反复调用。内容被截断时，用 message_id 和 offset 继续读这一条消息。",
    input_schema={"type": "object", "properties": {
        "conversation_id": _CONVERSATION_ID,
        "count": {"type": "integer", "minimum": 1, "maximum": MAX_READ, "description": "读取最近几条消息，默认 5"},
        "message_id": {"type": "string", "description": "只读这一条消息的全文"},
        "offset": {"type": "integer", "minimum": 0, "description": "从第几个字开始读，和 message_id 一起使用"}},
        "required": ["conversation_id"]})


class ConversationRequests(Protocol):
    async def request(self, agent: Agent, tool: Tool, request: dict[str, Any]) -> dict[str, Any]: ...


async def _request(requests: ConversationRequests, context: ToolContext, tool: Tool, request: dict[str, Any]) -> dict[str, Any]:
    if context.agent.delegation is None:
        raise ToolError("只有主智能体可以使用")
    answer = await requests.request(context.agent, tool, request)
    if not answer["approved"]:
        raise ToolError(answer["reason"])
    return answer["result"]


def _required(arguments: dict[str, Any], name: str) -> str:
    value = arguments.get(name)
    if not isinstance(value, str) or not value.strip():
        raise ToolError(f"缺少 {name}")
    return value.strip()


def _whole(arguments: dict[str, Any], name: str, default: int, low: int, high: int | None = None) -> int:
    value = arguments.get(name)
    if not isinstance(value, int) or isinstance(value, bool):
        return default
    return max(low, value if high is None else min(value, high))


def create_conversation_tool(requests: ConversationRequests) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        scope = context.agent.delegation
        try:
            draft = dispatch_draft(arguments, scope.available if scope else (), context.agent.id)
        except ValueError as exc:
            raise ToolError(str(exc)) from exc
        result = await _request(requests, context, CREATE_CONVERSATION, {"operation": "create", **draft})
        return (f"已派发子会话「{result.get('title')}」（conversation_id: {result.get('conversation_id')}），正在执行。"
                "完成后结果会作为新消息送回，不要等待，也不要自己重复完成。没有其他事可做时，告诉用户已经派发了什么，然后结束这一轮。")
    return ToolBinding(CREATE_CONVERSATION, handle)


def send_conversation_message_tool(requests: ConversationRequests) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        notify_only = arguments.get("notify_only") is True
        result = await _request(requests, context, SEND_MESSAGE, {
            "operation": "send", "conversation_id": _required(arguments, "conversation_id"),
            "message": _required(arguments, "message"), "notify_only": notify_only})
        state = "对方正在运行，会在下一步之前读到" if result.get("queued") else "对方已经开始处理"
        return f"消息已发出，{state}。" + ("" if notify_only else "完成后结果会作为新消息送回当前会话，不要等待。")
    return ToolBinding(SEND_MESSAGE, handle)


def read_conversation_tool(requests: ConversationRequests) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        message_id = arguments.get("message_id")
        result = await _request(requests, context, READ_CONVERSATION, {
            "operation": "read", "conversation_id": _required(arguments, "conversation_id"),
            "count": _whole(arguments, "count", 5, 1, MAX_READ), "offset": _whole(arguments, "offset", 0, 0),
            "message_id": message_id.strip() if isinstance(message_id, str) else ""})
        return json.dumps(result, ensure_ascii=False)
    return ToolBinding(READ_CONVERSATION, handle)
