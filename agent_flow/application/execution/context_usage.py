"""估算一次模型调用的输入用量，以及各部分的占比。"""
from __future__ import annotations

import json
import time
from collections.abc import Sequence
from typing import Any

from application.ports.agents import ModelLimits
from domain.agent.agent import Agent
from domain.execution import current_execution_id
from domain.memory.long.chunking import EstimatedTokenCounter
from domain.tool import Tool

IMAGE_TOKENS = 1024
_counter = EstimatedTokenCounter()


def _text(content: Any) -> str:
    if isinstance(content, list):
        return "\n\n".join(block.get("text", "") for block in content if block.get("type") == "text")
    return "" if content is None else str(content)


def _images(content: Any) -> int:
    return sum(block.get("type") in {"file", "image_url"} for block in content) if isinstance(content, list) else 0


def _sections(agent: Agent, index: int) -> list[dict[str, Any]]:
    """用前缀差值拆分各个来源，合计与整段文字一致。"""
    items, prefix = [], ""
    for position, section in enumerate(agent.context_engine.last_sections):
        updated = "\n\n".join(filter(None, [prefix, section["text"]]))
        items.append({"id": f"{index}:{position}", "name": section["name"],
                      "tokens": _counter.count(updated) - _counter.count(prefix)})
        prefix = updated
    return items


def measure_context(agent: Agent, role: str, limits: ModelLimits, messages: list[dict[str, Any]],
                    tools: Sequence[Tool] = ()) -> dict[str, Any]:
    """这是估算值，不等于服务端的计费用量。"""
    components, image_count = [], 0
    for index, message in enumerate(messages):
        content = _text(message.get("content"))
        image_count += _images(message.get("content"))
        if message.get("role") == "user" and content and content == agent.context_engine.last_text:
            components.extend(_sections(agent, index))
            continue
        name = {"system": "system_prompt", "tool": "tool_output"}.get(message.get("role"), "other_input")
        components.append({"id": str(index), "name": name, "tokens": _counter.count(content)})
    serialized = _counter.count(json.dumps(messages, ensure_ascii=False, separators=(",", ":"), default=str))
    components.append({"id": "message_format", "name": "message_format",
                       "tokens": max(0, serialized - sum(item["tokens"] for item in components))})
    if tools:
        definitions = json.dumps([tool.to_dict() for tool in tools], ensure_ascii=False)
        components.append({"id": "tools", "name": "available_tools", "tokens": _counter.count(definitions)})
    if image_count:
        components.append({"id": "images", "name": "images", "tokens": image_count * IMAGE_TOKENS})
    names = [tool.name for tool in tools] or [
        name for section in agent.context_engine.last_sections if section["name"] == "available_tools"
        for name in section["provider"].names()]
    return {
        "execution_id": current_execution_id.get(), "context_id": agent.definition.context_id, "model": limits.model,
        "phase": role, "created_at": time.time(), "context_window": limits.context_window,
        "input_tokens": sum(item["tokens"] for item in components), "components": components,
        "count_method": _counter.name, "available_tool_names": sorted(set(names)), "estimated": True,
        "image_count": image_count, "image_tokens": image_count * IMAGE_TOKENS,
        "image_tokens_estimated": bool(image_count)}
