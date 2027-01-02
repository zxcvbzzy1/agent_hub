"""导出格式。新增格式时写一个类并加到 FORMATS。"""
from __future__ import annotations

from collections.abc import Iterator
from dataclasses import dataclass
from typing import Any, Protocol

from application.ports.training import Message, Record
from application.training.trajectory import Part, Segment, Unusable, parse_arguments, tool_calls

MAX_TOOLS = 128  # OpenAI 的上限


@dataclass(frozen=True)
class FormatOptions:
    include_reasoning: bool = False


class TrainingFormat(Protocol):
    name: str

    def rows(self, segment: Segment, parts: list[Part], options: FormatOptions) -> Iterator[tuple[Record, Part]]:
        """返回训练数据的每一行，以及它来自哪一份内容。"""
        ...


def _clean(message: Message, options: FormatOptions) -> Message:
    return message if options.include_reasoning else {
        key: value for key, value in message.items() if key != "reasoning_content"}


def _valid(message: Message) -> bool:
    return all(parse_arguments(call["function"]["arguments"]) is not None for call in tool_calls(message))


def _with_tools(row: Record, tools: list[Record]) -> Record:
    if len(tools) > MAX_TOOLS:
        raise Unusable(f"工具超过 {MAX_TOOLS} 个")
    return {**row, "tools": tools} if tools else row


class OpenAISft:
    """监督微调。weight 为 0 的回复只作为上文，不参与训练。"""

    name = "openai_sft"

    def rows(self, segment: Segment, parts: list[Part], options: FormatOptions) -> Iterator[tuple[Record, Part]]:
        for part in parts:
            trained = {index for index in part.replies if self._trainable(part, index)}
            if not trained:
                continue
            messages = [
                {**_clean(message, options), "weight": 0} if message["role"] == "assistant" and index not in trained
                else _clean(message, options) for index, message in enumerate(part.messages)]
            yield _with_tools({"messages": messages}, part.tools), part

    @staticmethod
    def _trainable(part: Part, index: int) -> bool:
        message = part.messages[index]
        if tool_calls(message):
            return _valid(message)
        # 没有调用工具的回复会结束执行。后面还有内容，说明它没有完成任务，被系统提醒后又继续了。
        return bool(message.get("content")) and index == len(part.messages) - 1


class OpenAIRft:
    """强化微调。模型从 messages 开始重新执行，其余字段给评分程序使用。"""

    name = "openai_rft"

    def rows(self, segment: Segment, parts: list[Part], options: FormatOptions) -> Iterator[tuple[Record, Part]]:
        first, messages = parts[0], self._join(parts)
        prompt = first.messages[:first.replies[0]] if first.replies else first.messages
        if prompt[-1]["role"] != "user":
            raise Unusable("开头不是用户提问")
        calls = [{"name": call["function"]["name"], "arguments": parse_arguments(call["function"]["arguments"]),
                  "success": self._succeeded(segment, call, last=message is messages[-1])}
                 for message in messages for call in tool_calls(message)]
        yield _with_tools({
            "messages": prompt, "reference_answer": messages[-1].get("content") or "", "reference_tool_calls": calls,
            "trajectory": [_clean(message, options) for message in messages],
            "outcome": {
                "status": segment.outcome.status, "rating": segment.run.get("rating") or None,
                "turns": len(segment.turns), "tool_calls": len(calls),
                "tool_failures": sum(not call["success"] for call in calls),
                "rejected_approvals": segment.outcome.rejected_approvals}}, first.tools), parts[-1]

    @staticmethod
    def _succeeded(segment: Segment, call: Record, *, last: bool) -> bool:
        """没有执行就结束的只有提交计划，它成功后立即结束；其他没有执行记录的调用，参数或名称不正确。"""
        return segment.outcome.succeeded.get(call["id"], last and segment.outcome.status == "finished")

    @staticmethod
    def _join(parts: list[Part]) -> list[Message]:
        """去掉压缩的影响，接成完整的过程。"""
        messages: list[Message] = [*parts[0].messages]
        for part in parts[1:]:
            last: Any = messages[-1]
            found = [index for index, message in enumerate(part.messages) if message == last]
            if not found:
                raise Unusable("压缩历史时没有保留最近的工具结果")
            messages += part.messages[found[-1] + 1:]
            # 以前的记录把执行中加载的图片补到第一条用户消息里，以最后一份为准。
            messages[1] = part.messages[1]
        return messages


FORMATS: dict[str, TrainingFormat] = {item.name: item for item in (OpenAISft(), OpenAIRft())}
