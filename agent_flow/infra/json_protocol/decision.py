"""把模型输出的 JSON 解析成一次决策。"""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any

from domain.agent.agent import Agent
from infra.json_protocol.json_parse import robust_json_load


@dataclass(frozen=True)
class ToolRequest:
    name: str
    arguments: dict[str, Any]
    reasoning: str = ""


@dataclass(frozen=True)
class Decision:
    think: str = ""
    tools: list[ToolRequest] = field(default_factory=list)
    finished: bool = False
    reason: str = ""
    final: str = ""
    data: dict[str, Any] = field(default_factory=dict)


def parse_decision(agent: Agent, raw: str) -> Decision:
    """格式不对时返回空决策，并把原因留给下一轮上下文，让模型自己改正。"""
    data = robust_json_load(raw)
    if not isinstance(data, dict):
        record_parse_error(agent, raw, "非合规 JSON：无法解析或恢复为对象")
        return Decision(think=raw)
    think = _text(data.get("think"))
    try:
        tools = [ToolRequest(str(item["tool_name"]), item.get("arguments") or {}, _text(item.get("reasoning")))
                 for item in data.get("tool_calls") or []]
    except (KeyError, TypeError, AttributeError) as exc:
        record_parse_error(agent, raw, f"tool_calls 字段不合规：{exc}")
        return Decision(think=think, data=data)
    return Decision(think, tools, bool(data.get("is_finished")), _text(data.get("finish_reason")),
                    _text(data.get("final")), data)


def record_parse_error(agent: Agent, raw: str, reason: str) -> None:
    agent.record_error("parse_error", f"上一轮输出无法解析为合规决策（{reason}）。\n原始输出：\n{raw}\n"
                                      "请严格按系统指令要求的 JSON 格式重新输出。")


def _text(value: Any) -> str:
    return "" if value is None else value if isinstance(value, str) else str(value)
