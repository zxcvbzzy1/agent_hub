"""把保存的模型调用还原成完整过程。

一段执行（Segment）由若干次调用组成。历史压缩后，发给模型的内容不再是上一次的延续，
所以在压缩点分成几份（Part），每一份都是模型真实看到过的内容。
"""
from __future__ import annotations

import json
from collections import defaultdict
from collections.abc import Callable, Iterable
from dataclasses import dataclass, field
from functools import cached_property
from itertools import groupby
from typing import Any

from application.ports.training import Message, Record

MaskText = Callable[[str], str]
LocateImage = Callable[[str], str]  # 图片在模型服务里的编号，换成导出的路径


class Unusable(Exception):
    """这段执行不能导出，内容是给用户看的原因。"""


@dataclass
class Part:
    messages: list[Message]
    # 在这一份里产生的回复所在的位置，其余的回复在前面的份里已经出现过。
    replies: list[int]
    tools: list[Record]
    usage: Record  # 最后一次调用的用量

    @cached_property
    def tokens(self) -> int:
        """优先使用模型服务返回的数量，没有时按字数估算。"""
        if self.usage["prompt_tokens"] is None or self.usage["output_tokens"] is None:
            return len(json.dumps(self.messages, ensure_ascii=False)) // 3
        return self.usage["prompt_tokens"] + self.usage["output_tokens"]


@dataclass
class Outcome:
    """执行结果，来自运行事件。"""

    status: str = "finished"
    succeeded: dict[str, bool] = field(default_factory=dict)  # 每次工具调用是否成功
    rejected_approvals: int = 0


@dataclass
class Segment:
    run: Record
    turns: list[Record]
    outcome: Outcome
    complete: bool  # 有没有漏掉的调用

    @property
    def header(self) -> Record:
        """第一次调用的记录，包含智能体、模型和执行编号。"""
        return self.turns[0]


def parse_arguments(raw: str) -> dict[str, Any] | None:
    """工具参数不是 JSON 对象时返回 None。"""
    try:
        value = json.loads(raw) if raw.strip() else {}
    except ValueError:
        return None
    return value if isinstance(value, dict) else None


def tool_calls(message: Message) -> list[Record]:
    return message.get("tool_calls") or []


# ── 遮盖密钥 ─────────────────────────────────────────────────────


def _mask_value(value: Any, mask: MaskText) -> Any:
    if isinstance(value, str):
        return mask(value)
    if isinstance(value, list):
        return [_mask_value(item, mask) for item in value]
    if isinstance(value, dict):
        return {key: _mask_value(item, mask) for key, item in value.items()}
    return value


def _mask_arguments(raw: str, mask: MaskText) -> str:
    """遮盖后仍然是正确的 JSON。先按整段文字遮盖，才能认出 {"password": "…"} 这样的写法。"""
    original = parse_arguments(raw)
    if original is None:
        return mask(raw)
    masked = parse_arguments(mask(raw))
    value = _mask_value(original if masked is None else masked, mask)
    return raw if value == original else json.dumps(value, ensure_ascii=False)


def _no_image(file_id: str) -> str:
    raise Unusable("没有保存图片内容")


def _part(part: Record, mask: MaskText, image: LocateImage) -> Record:
    """带图片的消息由多项内容组成，图片写成 OpenAI 微调的格式。"""
    if part["type"] == "file":
        return {"type": "image_url", "image_url": {"url": image(part["file_id"])}}
    return _mask_value(part, mask)


def mask_message(message: Message, mask: MaskText, image: LocateImage = _no_image) -> Message:
    masked = {key: value if key in {"role", "tool_call_id", "tool_calls"} else _mask_value(value, mask)
              for key, value in message.items() if key != "content"}
    if "content" in message:
        content = message["content"]
        masked["content"] = [_part(part, mask, image) for part in content] if isinstance(content, list) \
            else _mask_value(content, mask)
    if calls := tool_calls(message):
        masked["tool_calls"] = [{**call, "function": {
            **call["function"], "arguments": _mask_arguments(call["function"]["arguments"], mask)}} for call in calls]
    return masked


# ── 还原 ─────────────────────────────────────────────────────────


def read_outcomes(events: Iterable[Record]) -> dict[str, Outcome]:
    """按执行编号整理结果。"""
    outcomes: dict[str, Outcome] = defaultdict(Outcome)
    approvals: dict[str, str] = {}  # 处理审批的不是执行方，只有请求审批的事件带有执行编号
    for event in events:
        name, payload = event["name"], event["payload"]
        outcome = outcomes[event.get("execution_id", "")]
        if name in {"agent.execution.finished", "agent.execution.failed", "agent.execution.cancelled"}:
            outcome.status = name.rpartition(".")[2]
        elif name in {"tool.succeeded", "tool.failed"}:
            outcome.succeeded[payload["call_id"]] = name == "tool.succeeded"
        elif name == "human.confirmation.requested":
            approvals[payload["confirmation_id"]] = event.get("execution_id", "")
        elif name == "human.confirmation.resolved" and payload.get("approved") is False:
            outcomes[approvals.get(payload["confirmation_id"], "")].rejected_approvals += 1
    return outcomes


def rebuild(turns: list[Record], mask: MaskText, image: LocateImage = _no_image) -> list[Part]:
    """拼回每次调用的完整内容。相邻两次调用的内容连续时合成一份。"""
    parts: list[Part] = []
    previous: list[Message] = []  # 上一次发送的内容，加上模型的回复
    sent, tools = 0, []           # 上一次发送了多少条消息，以及使用的工具
    for turn in turns:
        messages = [*previous[:turn["shared"]], *(mask_message(item, mask, image) for item in turn["messages"])]
        continued = bool(parts) and turn["shared"] >= sent
        tools = tools if turn["tools"] is None else turn["tools"]
        sent = len(messages)
        previous = [*messages, *([mask_message(turn["reply"], mask)] if turn["reply"] else [])]
        replies = [*parts[-1].replies] if continued else []
        if turn["reply"]:
            replies.append(sent)
        part = Part(previous, replies, tools, turn["usage"])
        parts[-1:] = [part] if continued else [*parts[-1:], part]
    return parts


def _check(part: Part) -> None:
    messages = part.messages
    if messages[-1]["role"] != "assistant":
        raise Unusable("模型最后没有回复内容")
    waiting: set[str] = set()
    for message in messages:
        if message["role"] == "tool":
            waiting.discard(message["tool_call_id"])
            continue
        if waiting:
            raise Unusable("有工具调用缺少结果")
        waiting = {call["id"] for call in tool_calls(message)}


def _complete(turns: list[Record], completed: dict[tuple[str, str], set[str]], saved: set[str]) -> bool:
    """记录在后台写入，可能有个别调用没有保存成功。和运行事件对照，确认一次也不少。"""
    header = turns[0]
    expected = completed.get((header["execution_id"], header["role"]), set())
    return expected <= saved and [turn["turn"] for turn in turns] == list(range(1, len(turns) + 1))


def segments(run: Record, turns: list[Record], events: list[Record]) -> list[Segment]:
    """按开始时间排列一次运行里的每段执行。"""
    outcomes = read_outcomes(events)
    completed: dict[tuple[str, str], set[str]] = defaultdict(set)
    for event in events:
        if event["name"] == "llm.completed":
            completed[event.get("execution_id", ""), event["payload"]["call_role"]].add(event["payload"]["call_id"])
    saved = {turn["call_id"] for turn in turns}
    groups = [list(items) for _, items in groupby(turns, key=lambda turn: turn["segment_id"])]
    return [Segment(run, items, outcomes[items[0]["execution_id"]], _complete(items, completed, saved))
            for items in sorted(groups, key=lambda items: items[0]["created_at"])]


def restore(segment: Segment, mask: MaskText, image: LocateImage = _no_image) -> list[Part]:
    """还原一段执行。mask 处理全部文字，image 处理图片。不能用来训练时抛出 Unusable。"""
    if not segment.complete:
        raise Unusable("有模型调用没有保存")
    parts = rebuild(segment.turns, mask, image)
    for part in parts:
        _check(part)
    return parts
