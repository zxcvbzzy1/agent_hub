"""创建智能体和会话的工具。只提出方案，用户确认后由 im_server 创建，这里等待结果。"""
from __future__ import annotations

from collections.abc import Collection
from typing import Any, Protocol

from application.catalog.drafts import agent_draft, conversation_draft
from application.ports.agents import ToolBinding
from domain.agent.agent import Agent
from domain.tool import Tool, ToolContext, ToolError

# 组装智能体时由系统决定是否提供，不能写进方案。
MANAGED_TOOLS = frozenset({"ask_user", "delegate_agent", "load_images", "manage_memory", "search_knowledge",
                           "read_knowledge", "create_agent", "create_conversation"})
_CONVERSATION = {
    "title": {"type": "string", "description": "会话标题"},
    "member_agent_ids": {"type": "array", "items": {"type": "string"},
                         "description": "可以参与的其他智能体，只能从上下文列出的名单里选；不填表示不限制"},
    "mode": {"type": "string", "enum": ["react", "plan"], "description": "react 边想边做，plan 先制定计划，默认 react"},
    "message": {"type": "string", "description": "以用户的名义发出的第一条消息，写清楚任务。不填表示只建会话"}}

CREATE_CONVERSATION = Tool(
    name="create_conversation", field="write_agent",
    description="为用户新建一个会话，由已有的智能体处理，可以同时发出第一条消息。方案以卡片展示给用户，用户修改并确认后才会创建。",
    input_schema={"type": "object", "properties": {
        "lead_agent_id": {"type": "string", "description": "负责这个会话的智能体，只能从上下文列出的名单里选"},
        **_CONVERSATION}, "required": ["lead_agent_id", "title"]})


class Proposals(Protocol):
    async def propose(self, agent: Agent, tool: Tool, proposal: dict[str, Any]) -> dict[str, Any]: ...


def _create_agent(tools: Collection[str]) -> Tool:
    return Tool(
        name="create_agent", field="write_agent",
        description="为用户新建一个可以反复使用的智能体，可以同时新建由它处理的会话。方案以卡片展示给用户，用户修改并确认后才会创建。"
                    "已有合适的智能体时不要新建。",
        input_schema={"type": "object", "properties": {
            "name": {"type": "string", "description": "名称，简短，说明它做什么"},
            "description": {"type": "string", "description": "它擅长什么，其他智能体据此决定要不要请它"},
            "role_prompt": {"type": "string", "description": "角色提示词：职责、做事的方法、输出要求"},
            "tool_names": {"type": "array", "items": {"type": "string", "enum": list(tools)},
                           "description": "完成职责必需的工具，不需要的不要选。提问工具始终可用，不用填写"},
            "agent_type": {"type": "string", "enum": ["executor", "planner"],
                           "description": "executor 执行任务，planner 只负责制定计划，默认 executor"},
            "model_kind": {"type": "string", "enum": ["llm", "vlm"], "description": "需要看图时用 vlm，默认 llm"},
            "tags": {"type": "array", "items": {"type": "string"}, "maxItems": 2, "description": "1～2 个能力短词"},
            "conversation": {"type": "object", "properties": _CONVERSATION, "required": ["title"],
                             "description": "同时新建的会话，由新智能体处理。用户只想创建智能体时不填"}},
            "required": ["name", "description", "role_prompt", "tool_names"]})


def _known_agents(context: ToolContext) -> Collection[str]:
    scope = context.agent.delegation
    if scope is None:
        raise ToolError("只有主智能体可以创建智能体和会话")
    return scope.available


def _summary(result: dict[str, Any]) -> str:
    agent, conversation = result.get("agent") or {}, result.get("conversation") or {}
    lines = ["用户已确认，创建完成。内容可能被用户修改过，以下面为准。"]
    if agent:
        lines.append(f"智能体：{agent.get('name')}（agent_id: {agent.get('agent_id')}）")
    if conversation:
        lines.append(f"会话：{conversation.get('title')}（conversation_id: {conversation.get('conversation_id')}）")
        lines.append("第一条消息已经发出，由那个会话里的智能体继续处理，你不用重复完成。" if conversation.get("run_id")
                     else "会话里还没有消息。")
    return "\n".join([*lines, "用户可以在卡片上打开它们。"])


async def _propose(proposals: Proposals, context: ToolContext, tool: Tool, proposal: dict[str, Any]) -> str:
    answer = await proposals.propose(context.agent, tool, proposal)
    if not answer["approved"]:
        raise ToolError(f"用户没有同意创建：{answer['reason']}")
    return _summary(answer["result"])


def create_agent_tool(proposals: Proposals, tools: Collection[str]) -> ToolBinding:
    """tools 是可以分配给新智能体的工具。"""
    assignable = [name for name in tools if name not in MANAGED_TOOLS]
    tool = _create_agent(assignable)

    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        known, conversation = _known_agents(context), arguments.get("conversation")
        try:
            agent = agent_draft(arguments, assignable)
            chat = conversation_draft(conversation, known, lead=False) if isinstance(conversation, dict) else None
        except ValueError as exc:
            raise ToolError(str(exc)) from exc
        if chat and agent["agent_type"] == "planner":
            chat["mode"] = "plan"  # 规划者只能在计划模式里带队。
        return await _propose(proposals, context, tool, {"agent": agent, "conversation": chat})
    return ToolBinding(tool, handle)


def create_conversation_tool(proposals: Proposals) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        try:
            chat = conversation_draft(arguments, _known_agents(context), lead=True)
        except ValueError as exc:
            raise ToolError(str(exc)) from exc
        return await _propose(proposals, context, CREATE_CONVERSATION, {"agent": None, "conversation": chat})
    return ToolBinding(CREATE_CONVERSATION, handle)
