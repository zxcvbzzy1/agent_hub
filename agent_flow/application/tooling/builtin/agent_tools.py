"""由应用层自己完成的工具：提问、委派、加载图片、召回技能和记忆操作。"""
from __future__ import annotations

import json
from typing import Any, Protocol

from application.events import HumanConfirmationService
from application.execution.delegation import DelegationService
from application.execution.executor import AgentExecutionService
from application.tooling.binding import ToolBinding, ToolContext
from domain.agent.images import IMAGE_SCHEMA, ImageReference
from domain.skill.retriever import BaseSkillRetriever
from domain.tool import ASK_USER_TOOL, DELEGATE_TOOL, LOAD_IMAGES_TOOL, MEMORY_TOOL, Tool, ToolError

ASK_USER = Tool(
    name=ASK_USER_TOOL, assignable=False, approval_configurable=False, field="human",
    description="当需求、设计边界或执行条件不清楚时向用户提问，也可以主动提问，等待回答后继续。每次 1～3 题，支持单选、多选和纯文本。"
                "选择题提供 2～4 项，系统自动追加‘其他’，用户可上传附件。不要自行猜测重要决策。",
    input_schema={"type": "object", "properties": {"questions": {
        "type": "array", "minItems": 1, "maxItems": 3, "items": {
            "type": "object", "properties": {
                "question": {"type": "string", "minLength": 1},
                "type": {"type": "string", "enum": ["single", "multiple", "text"]},
                "options": {"type": "array", "items": {"type": "string"},
                            "description": "选择题提供 2～4 个不同选项，不要包含‘其他’；纯文本题省略"}},
            "required": ["question", "type"]}}}, "required": ["questions"]})

DELEGATE_AGENT = Tool(
    name=DELEGATE_TOOL, assignable=False, field="system",
    description="请另一个智能体完成一项独立任务，并返回它的结果。agent_id 请已有的智能体，只能从上下文列出的名单里选；"
                "agent_type 请临时智能体：react 执行普通任务，vlm 按 task 要求解析图片并返回文字。两者必须且只能提供一个。"
                "对方看不到聊天历史，请在 task 里写清楚任务、背景和期望的结果，需要图片时用 images 传引用。",
    input_schema={"type": "object", "properties": {
        "agent_id": {"type": "string", "description": "已有智能体的 agent_id"},
        "agent_type": {"type": "string", "enum": ["react", "vlm"], "description": "临时智能体的类型"},
        "task": {"type": "string", "minLength": 1}, "images": IMAGE_SCHEMA}, "required": ["task"]})

LOAD_IMAGES = Tool(
    name=LOAD_IMAGES_TOOL, assignable=False,
    description="按需查看历史或新生成的图片。upload 的 value 是聊天文件 ID；path 是当前工作目录内路径；url 是公网图片地址。"
                "加载后原图在下一轮推理可见。",
    input_schema={"type": "object", "properties": {"images": IMAGE_SCHEMA}, "required": ["images"]})

RECALL_SKILL = Tool(
    name="recall_skill", field="system",
    description="从技能库召回与查询最相关的技能/方法，返回其步骤与要点，并注入后续上下文。"
                "当你不确定某类任务的最佳做法、或想复用既有经验时调用。",
    input_schema={"type": "object", "properties": {
        "query": {"type": "string", "description": "用于检索技能的自然语言查询（任务或问题的描述）"},
        "k": {"type": "integer", "description": "返回条数，默认 5"}}, "required": ["query"]})

MANAGE_MEMORY = Tool(
    name=MEMORY_TOOL, assignable=False, field="memory",
    description="查询长期记忆，或在用户明确要求记住、更正、忘记时修改记忆。修改时必须引用当前用户原话 request_quote。"
                "更正/忘记须先 search 确定 block_id；目标不明确时询问用户。自动归档关闭不影响这些明确操作。",
    input_schema={"type": "object", "additionalProperties": False, "properties": {
        "operation": {"type": "string", "enum": ["search", "remember", "correct", "forget"]},
        "query": {"type": "string"}, "content": {"type": "string"}, "block_id": {"type": "string"},
        "request_quote": {"type": "string"}}, "required": ["operation"]})


class MemoryCommands(Protocol):
    async def execute(self, run_id: str, operation: str, query: str = "", content: str = "", block_id: str = "",
                      request_quote: str = "") -> dict[str, Any]: ...


def ask_user_tool(confirmations: HumanConfirmationService) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        try:
            answer = await confirmations.ask(context.agent, ASK_USER, arguments.get("questions"))
        except ValueError as exc:
            raise ToolError(str(exc)) from exc
        return json.dumps(answer, ensure_ascii=False)
    return ToolBinding(ASK_USER, handle)


def delegate_agent_tool(delegation: DelegationService) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        return await delegation.delegate(
            context.agent, task=arguments.get("task", ""), agent_id=arguments.get("agent_id") or "",
            agent_type=arguments.get("agent_type") or "", images=arguments.get("images"))
    return ToolBinding(DELEGATE_AGENT, handle)


def load_images_tool(executor: AgentExecutionService) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> dict[str, Any]:
        if not context.agent.visual:
            raise ToolError("load_images 仅供能查看图片的智能体使用；请用 delegate_agent 的 vlm 类型")
        images = arguments.get("images")
        if not isinstance(images, list) or not images:
            raise ToolError("images 必须是非空图片引用列表")
        references = [ImageReference.parse(item) for item in images]
        await executor.load_images(context.agent, references)
        return {"status": "loaded", "images": [ref.to_dict() for ref in references], "message": "图片已加入下一轮推理"}
    return ToolBinding(LOAD_IMAGES, handle)


def recall_skill_tool(skills: BaseSkillRetriever) -> ToolBinding:
    async def handle(context: ToolContext, arguments: dict[str, Any]) -> str:
        query = str(arguments.get("query") or "").strip()
        if not query:
            raise ToolError("query 不能为空")
        count = arguments.get("k")
        hits = skills.retrieve(query, k=count if isinstance(count, int) and count > 0 else 5, threshold=0.0)
        context.agent.merge_recalled_skills(hits)
        if not hits:
            return "未召回到相关技能。"
        return "\n\n".join([f"召回 {len(hits)} 条技能（按相关度排序）：",
                            *(f"{hit.skill.context_block()}\n（相关度 {hit.score:.3f}）" for hit in hits)])
    return ToolBinding(RECALL_SKILL, handle)


def manage_memory_tool(commands: MemoryCommands | None) -> ToolBinding:
    fields = ("operation", "query", "content", "block_id", "request_quote")

    async def handle(context: ToolContext, arguments: dict[str, Any]) -> dict[str, Any]:
        if commands is None:
            raise ToolError("长期记忆服务未启用")
        try:
            return await commands.execute(context.run_id, **{key: arguments[key] for key in fields if key in arguments})
        except (ValueError, KeyError) as exc:
            raise ToolError(str(exc)) from exc
    return ToolBinding(MANAGE_MEMORY, handle)
