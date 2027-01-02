"""每次调用模型前整理历史：插入运行中收到的消息和新加载的图片，压缩较早的工具结果，检查上下文容量。"""
from __future__ import annotations

import json
from typing import Any

from agents.items import TResponseInputItem
from agents.run import CallModelData, ModelInputData

from application.ports.agents import Guidance, ModelCalls, ModelLimits
from domain.agent.images import image_label
from domain.context.strategy import TOOL_SUMMARY_TITLE, fit_window, history_compaction, summarize_history
from domain.text import EstimatedTokenCounter
from infra.agents_sdk.model import chat_messages
from infra.agents_sdk.session import TurnSession

OUTPUT = "function_call_output"
_counter = EstimatedTokenCounter()


class ConversationWindow:
    """SDK 每次都给出完整历史，这里记住压缩到哪里，原始历史不修改。"""

    def __init__(self, session: TurnSession, calls: ModelCalls, limits: ModelLimits, guidance: Guidance):
        self._session, self._calls, self._limits, self._guidance = session, calls, limits, guidance
        # 收到的消息和图片，以及在原始历史里的位置，之后每次都插在同一处，前面的内容不变，可以使用缓存。
        # 任务附带的图片和前几次推理里读到的消息放在最前面。
        self._shown = 0
        self._received: list[tuple[int, Any]] = [
            (1, content) for content in (*self._new_images(), *(session.agent.guidance or []))]
        self._rule = history_compaction(session.agent.context_engine.providers)
        self._start, self._summary = 1, ""

    async def filter(self, data: CallModelData[Any]) -> ModelInputData:
        items = data.model_data.input
        received = await self._guidance.collect(self._session.agent)
        self._received += [(len(items), content) for content in (*received, *self._new_images())]
        instructions = data.model_data.instructions
        prepared = await fit_window(
            self._rule, self._limits.context_window, build=lambda: self._prepare(items),
            measure=lambda prepared: self._tokens(instructions, prepared),
            compact=lambda force: self._compact(items, force),
            confirm_retry=lambda: self._calls.confirm_retry(self._session.agent))
        return ModelInputData(input=prepared, instructions=instructions)

    def _prepare(self, items: list[TResponseInputItem]) -> list[TResponseInputItem]:
        head = [{"role": "user", "content": items[0]["content"]}]
        if self._summary:
            head.append({"role": "user", "content": TOOL_SUMMARY_TITLE + self._summary})
        # 压缩掉的历史里收到的消息和图片保留原样，紧跟在摘要后面。
        position = self._start
        for index, content in self._received:
            head += items[position:index]
            position = max(position, index)
            head.append({"role": "user", "content": content})
        return [*head, *items[position:]]

    def _new_images(self) -> list[list[dict[str, Any]]]:
        """还没有发给模型的图片合成一条消息，每张前面写明编号和来源。"""
        images, start = self._session.agent.images, self._shown
        self._shown = len(images)
        content = [block for number, image in enumerate(images[start:], start + 1) for block in (
            {"type": "input_text", "text": image_label(number, image)},
            {"type": "input_file", "file_id": image.file_id})]
        return [content] if content else []

    def _tokens(self, instructions: str | None, items: list[TResponseInputItem]) -> int:
        return self._calls.input_tokens(self._session.agent, chat_messages(instructions, items), self._session.tools)

    # ── 压缩 ─────────────────────────────────────────────────────

    def _outputs(self, items: list[TResponseInputItem]) -> int:
        return _count(items[self._start:])

    async def _compact(self, items: list[TResponseInputItem], force: bool) -> bool | None:
        """返回是否成功，没有可以压缩的内容时返回 None。"""
        end = self._boundary(items, force)
        if end is None:
            return None
        history = _history(items[self._start:end])
        if self._summary:
            history.insert(0, ("先前摘要", self._summary))
        engine = self._session.agent.context_engine
        before = self._outputs(items)

        async def emit(phase: str, **details: Any) -> None:
            if engine.notify is not None:
                await engine.notify(phase, {"field": "tool_respond", "before_items": before, **details})

        await emit("started")
        try:
            summary = await summarize_history(engine.summarize, history, _history(items[end:]))
        except Exception as exc:
            await emit("failed", error=str(exc))
            return False
        self._start, self._summary = end, summary
        await emit("finished", after_items=self._outputs(items) + 1)
        return True

    def _boundary(self, items: list[TResponseInputItem], force: bool) -> int | None:
        """需要归纳的内容到哪里结束。只在两轮之间切开，避免工具调用和结果分离。"""
        ends = [index + 1 for index in range(self._start, len(items)) if items[index].get("type") == OUTPUT
                and (index + 1 == len(items) or items[index + 1].get("type") != OUTPUT)]
        rounds = [(_count(items[start:end]), _size(items[start:end]))
                  for start, end in zip([self._start, *ends], ends)]
        older = self._rule.older(rounds, self._limits.context_window, force=force)
        return ends[older - 1] if older else None


def _count(items: list[Any]) -> int:
    return sum(item.get("type") == OUTPUT for item in items)


def _size(items: list[Any]) -> int:
    return _counter.count(json.dumps(items, ensure_ascii=False, default=str))


def _history(items: list[Any]) -> list[tuple[str, str]]:
    """工具的调用和结果，以及模型在调用工具时写的说明。"""
    calls = {item["call_id"]: item for item in items if item.get("type") == "function_call"}
    result = []
    for item in items:
        if item.get("type") == OUTPUT:
            call = calls.get(item["call_id"], {})
            result.append((call.get("name", "tool"), f"[Args] {call.get('arguments', '')}\n[Observation] {item['output']}"))
        elif item.get("role") == "assistant" and (note := _note(item)):
            result.append(("模型的说明", note))
    return result


def _note(item: Any) -> str:
    content = item.get("content") or ""
    return content if isinstance(content, str) else "".join(part.get("text") or "" for part in content)
