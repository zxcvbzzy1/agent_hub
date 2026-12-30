"""创建方案的整理和检查。方案由智能体提出，用户在卡片上确认后由 im_server 创建。"""
from __future__ import annotations

from collections.abc import Collection
from typing import Any

AGENT_TYPES = ("executor", "planner")
MODES = ("react", "plan")
MAX_NAME, MAX_TITLE, MAX_TAGS = 60, 200, 2
# 所有智能体都有的工具。写进范围里，方案没有选择其他工具时才不会得到默认的全部系统工具。
ALWAYS = "ask_user"


def _text(value: Any) -> str:
    return value.strip() if isinstance(value, str) else ""


def _strings(value: Any) -> list[str]:
    return list(dict.fromkeys(filter(None, map(_text, value)))) if isinstance(value, list) else []


def agent_draft(raw: dict[str, Any], tools: Collection[str]) -> dict[str, Any]:
    """tools 是可以分配给新智能体的工具。"""
    name = _text(raw.get("name"))
    if not name or len(name) > MAX_NAME:
        raise ValueError(f"智能体名称必须填写，不超过 {MAX_NAME} 个字")
    agent_type = raw.get("agent_type") or "executor"
    if agent_type not in AGENT_TYPES:
        raise ValueError("agent_type 必须是 executor 或 planner")
    executor = agent_type == "executor"
    chosen = _strings(raw.get("tool_names")) if executor else []
    if unknown := [item for item in chosen if item not in tools and item != ALWAYS]:
        raise ValueError(f"不能分配这些工具: {'、'.join(unknown)}。可选: {'、'.join(tools)}")
    return {"name": name, "agent_type": agent_type, "description": _text(raw.get("description")),
            "role_prompt": _text(raw.get("role_prompt")),
            "model_kind": "vlm" if executor and raw.get("model_kind") == "vlm" else "llm",
            "tool_names": list(dict.fromkeys([ALWAYS, *chosen])) if executor else [],
            "tags": _strings(raw.get("tags"))[:MAX_TAGS]}


def conversation_draft(raw: dict[str, Any], agents: Collection[str], *, lead: bool) -> dict[str, Any]:
    """agents 是可以使用的已有智能体。lead 表示由方案里的 lead_agent_id 带队，否则由新建的智能体带队。"""
    title = _text(raw.get("title"))
    if len(title) > MAX_TITLE:
        raise ValueError(f"会话标题不能超过 {MAX_TITLE} 个字")
    mode = raw.get("mode") or "react"
    if mode not in MODES:
        raise ValueError("mode 必须是 react 或 plan")
    leader, members = _text(raw.get("lead_agent_id")) if lead else "", _strings(raw.get("member_agent_ids"))
    if lead and not leader:
        raise ValueError("缺少 lead_agent_id")
    if unknown := [item for item in [leader, *members] if item and item not in agents]:
        raise ValueError(f"智能体不存在: {'、'.join(unknown)}。只能使用上下文列出的智能体")
    return {"title": title, "lead_agent_id": leader, "member_agent_ids": [item for item in members if item != leader],
            "mode": mode, "message": _text(raw.get("message"))}
