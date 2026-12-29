"""通过对话整理新智能体的草稿。只产出草稿，由用户确认后再创建。"""
from __future__ import annotations

import json
import re
from typing import Any

from application.ports.agents import TextModel
from domain.context.providers import ToolCatalog

AGENT_TYPES = ("executor", "planner")
FIELD_LABELS = {"system": "系统", "search": "搜索", "memory": "记忆", "human": "人工协作", "write_agent": "编写 Agent",
                "other": "其它"}
TEXT_FIELDS = ("name", "description", "role_prompt")
_BLOCK = re.compile(r"```(?:json)?\s*(.*?)```", re.DOTALL)

PROMPT = """你是 AgentHub 的“创建助手”。通过多轮对话引导用户配置一个新的 Agent，并在每一轮回复的末尾输出一个 JSON 草稿块。\
你只负责整理草稿，不要自称已经创建；真正的创建由用户在表单里确认后完成。

## 需要收集的字段
- name：Agent 名称（必填）。
- agent_type：["executor", "planner"]。
- model_kind：llm 或 vlm。vlm 支持图像与文字输入，仅能用于 executor；planner 必须为 llm。
- description：能力描述（擅长方向 / 可承担任务）。
- role_prompt：角色 system prompt。
- tool_names / tool_fields：仅 agent_type=executor 时有意义。tool_fields 是工具大类，可选：%(fields)s；\
tool_names 是下面目录里的具体工具名。其它情况一律留空。
- tags：1~2 个能力标签短词(中文)，用于在侧栏展示，例如 前端、测试、数据分析。

## 可用工具目录
%(tools)s

## 对话要求
1. 用简洁中文一次只问 1-2 个关键问题，按 name -> agent_type -> 能力/工具 的顺序推进。
2. 严格遵守上面的取值约束，否则最终表单提交会被后端拒绝。
3. 每轮回复都必须在末尾输出一个 ```json 代码块，包含当前最佳猜测的完整草稿（字段可部分为空），\
并带一个布尔 ready：当 name 与 agent_type 已确定时置为 true。
4. JSON 之外的正文是给用户看的引导语，不要把 JSON 内容重复进正文。

## 当前草稿（供你参考，可继续修改）
```json
%(draft)s
```

草稿 JSON 的字段：name, agent_type, model_kind, description, role_prompt, tool_names(list), tool_fields(list), \
tags(list), ready(bool)。"""


def _strings(value: Any) -> list[str]:
    return [str(item).strip() for item in value if str(item).strip()] if isinstance(value, list) else []


def clean_draft(draft: dict[str, Any]) -> dict[str, Any]:
    agent_type = draft.get("agent_type") if draft.get("agent_type") in AGENT_TYPES else "executor"
    executor = agent_type == "executor"
    return {**{key: str(draft.get(key) or "") for key in TEXT_FIELDS}, "agent_type": agent_type,
            "model_kind": "vlm" if executor and draft.get("model_kind") == "vlm" else "llm",
            "tool_names": _strings(draft.get("tool_names")) if executor else [],
            "tool_fields": _strings(draft.get("tool_fields")) if executor else [],
            "tags": _strings(draft.get("tags"))[:2]}


def parse_draft(raw: str) -> dict[str, Any] | None:
    match = _BLOCK.search(raw)
    text = match.group(1) if match else raw[raw.find("{"):raw.rfind("}") + 1]
    try:
        value = json.loads(text)
    except ValueError:
        return None
    return value if isinstance(value, dict) else None


class AgentBuilderService:
    def __init__(self, model: TextModel, tools: ToolCatalog):
        self._model, self._tools = model, tools

    async def chat(self, messages: list[dict[str, Any]], draft: dict[str, Any] | None = None) -> dict[str, Any]:
        prior = clean_draft(draft or {})
        history = [{"role": "assistant" if item.get("role") == "assistant" else "user",
                    "content": str(item.get("content", ""))} for item in messages]
        raw = await self._model.chat([{"role": "system", "content": self._prompt(prior)}, *history])
        reply, parsed = _BLOCK.sub("", raw).strip(), parse_draft(raw)
        if parsed is None:
            # 这一轮没有给出有效草稿时保留上一轮的。
            return {"reply": reply or "（请补充一下信息，我没能整理出有效草稿）", "draft": prior, "ready": False}
        updates = {key: value for key, value in parsed.items() if key in prior and value is not None}
        return {"reply": reply, "draft": clean_draft({**prior, **updates}), "ready": bool(parsed.get("ready"))}

    def _prompt(self, draft: dict[str, Any]) -> str:
        return PROMPT % {
            "fields": "、".join(f"{key}({label})" for key, label in FIELD_LABELS.items()),
            "tools": "\n".join(f"- {tool.name}（field={tool.field or 'other'}）：{tool.description}"
                               for tool in self._tools.tools()) or "（暂无可用工具）",
            "draft": json.dumps(draft, ensure_ascii=False)}
