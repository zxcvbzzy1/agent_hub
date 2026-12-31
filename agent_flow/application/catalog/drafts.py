"""创建方案和派发内容的整理和检查。智能体和会话都由 im_server 创建。"""
from __future__ import annotations

from collections.abc import Collection
from typing import Any

from domain.tool import ASK_USER_TOOL

AGENT_TYPES = ("executor", "planner")
MODES = ("react", "plan")
MAX_NAME, MAX_TITLE, MAX_TAGS = 60, 200, 2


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
    if unknown := [item for item in chosen if item not in tools and item != ASK_USER_TOOL]:
        raise ValueError(f"不能分配这些工具: {'、'.join(unknown)}。可选: {'、'.join(tools)}")
    # 所有智能体都能提问。写进范围里，方案没有选择其他工具时才不会得到默认的全部系统工具。
    names = list(dict.fromkeys([ASK_USER_TOOL, *chosen])) if executor else []
    return {"name": name, "agent_type": agent_type, "description": _text(raw.get("description")),
            "role_prompt": _text(raw.get("role_prompt")),
            "model_kind": "vlm" if executor and raw.get("model_kind") == "vlm" else "llm",
            "tool_names": names,
            "tags": _strings(raw.get("tags"))[:MAX_TAGS]}


def conversation_draft(raw: dict[str, Any], agents: Collection[str]) -> dict[str, Any]:
    """和智能体一起新建的会话，由新智能体带队。agents 是可以使用的已有智能体。"""
    members = _strings(raw.get("member_agent_ids"))
    _check_agents(members, agents)
    return {"title": _title(raw), "lead_agent_id": "", "member_agent_ids": members, "mode": _mode(raw),
            "message": _text(raw.get("message"))}


def dispatch_draft(raw: dict[str, Any], agents: Collection[str], default_lead: str) -> dict[str, Any]:
    """主智能体派发的子会话。没有指定负责的智能体时使用 default_lead，其他设置沿用来源会话。"""
    title, message = _title(raw), _text(raw.get("message"))
    if not title or not message:
        raise ValueError("title 和 message 必须填写")
    leader = _text(raw.get("lead_agent_id")) or default_lead
    _check_agents([leader], {default_lead, *agents})
    return {"title": title, "lead_agent_id": leader, "mode": _mode(raw), "message": message}


def _title(raw: dict[str, Any]) -> str:
    title = _text(raw.get("title"))
    if len(title) > MAX_TITLE:
        raise ValueError(f"会话标题不能超过 {MAX_TITLE} 个字")
    return title


def _mode(raw: dict[str, Any]) -> str:
    mode = raw.get("mode") or "react"
    if mode not in MODES:
        raise ValueError("mode 必须是 react 或 plan")
    return mode


def _check_agents(ids: Collection[str], agents: Collection[str]) -> None:
    if unknown := [item for item in ids if item not in agents]:
        raise ValueError(f"智能体不存在: {'、'.join(unknown)}。只能使用上下文列出的智能体")
