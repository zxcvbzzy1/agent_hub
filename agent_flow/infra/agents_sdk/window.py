"""每次调用模型前整理历史：插入运行中收到的消息，补上新加载的图片，压缩较早的工具结果，检查上下文容量。"""
from __future__ import annotations

from typing import Any

from agents.items import TResponseInputItem
from agents.run import CallModelData, ModelInputData

from application.ports.agents import TOOL_SUMMARY_TITLE, Guidance, ModelCalls, ModelLimits
from domain.context.strategy import CompactHistoryStrategy, summarize_history
from infra.agents_sdk.model import chat_messages
from infra.agents_sdk.session import TurnSession

OUTPUT = "function_call_output"


class ConversationWindow:
    """SDK 每次都给出完整历史，这里记住压缩到哪里，原始历史不修改。"""

    def __init__(self, session: TurnSession, calls: ModelCalls, limits: ModelLimits, guidance: Guidance):
        self._session, self._calls, self._limits, self._guidance = session, calls, limits, guidance
        # 收到的消息和它在原始历史里的位置，之后每次都插在同一处。前几次推理里读到的放在最前面。
        self._received: list[tuple[int, str]] = [(1, text) for text in session.agent.guidance or []]
        self._threshold, self._keep_recent = _compaction_rule(session.agent.context_engine.providers)
        self._start, self._summary = 1, ""

    async def filter(self, data: CallModelData[Any]) -> ModelInputData:
        items = data.model_data.input
        self._received += [(len(items), text) for text in await self._guidance.collect(self._session.agent)]
        if self._outputs(items) >= self._threshold:
            await self._compact(items)
        prepared = self._prepare(items)
        while self._over_capacity(data.model_data.instructions, prepared):
            await self._calls.confirm_retry(self._session.agent)
            await self._compact(items)
            prepared = self._prepare(items)
        return ModelInputData(input=prepared, instructions=data.model_data.instructions)

    def _prepare(self, items: list[TResponseInputItem]) -> list[TResponseInputItem]:
        head = [{"role": "user", "content": self._user_content(items[0])}]
        if self._summary:
            head.append({"role": "user", "content": TOOL_SUMMARY_TITLE + self._summary})
        # 压缩掉的历史里收到的消息保留原文，紧跟在摘要后面。
        position = self._start
        for index, text in self._received:
            head += items[position:index]
            position = max(position, index)
            head.append({"role": "user", "content": text})
        return [*head, *items[position:]]

    def _user_content(self, first: Any) -> Any:
        text, images = first["content"], self._session.agent.image_files
        if not images:
            return text
        return [{"type": "input_text", "text": text},
                *({"type": "input_file", "file_id": file_id} for file_id in dict.fromkeys(images.values()))]

    def _over_capacity(self, instructions: str | None, items: list[TResponseInputItem]) -> bool:
        session = self._session
        return self._calls.over_capacity(session.agent, session.role, self._limits, chat_messages(instructions, items),
                                         session.tools)

    # ── 压缩 ─────────────────────────────────────────────────────

    def _outputs(self, items: list[TResponseInputItem]) -> int:
        return sum(item.get("type") == OUTPUT for item in items[self._start:])

    async def _compact(self, items: list[TResponseInputItem]) -> None:
        end = self._boundary(items)
        if end is None:
            return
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
            return
        self._start, self._summary = end, summary
        await emit("finished", after_items=self._outputs(items) + 1)

    def _boundary(self, items: list[TResponseInputItem]) -> int | None:
        """保留最近若干条结果，并且只在两轮之间切开，避免工具调用和结果分离。"""
        ends = [index + 1 for index in range(self._start, len(items)) if items[index].get("type") == OUTPUT
                and (index + 1 == len(items) or items[index + 1].get("type") != OUTPUT)]
        fitting = [end for end in ends if self._outputs(items[:self._start] + items[end:]) >= self._keep_recent]
        return max(fitting, default=None)


def _compaction_rule(providers: list[Any]) -> tuple[int, int]:
    """沿用上下文配置里的压缩设置；没有配置时使用默认值。"""
    for provider in providers:
        strategy = getattr(provider, "strategy", None)
        if getattr(provider, "field", None) == "tool_respond" and isinstance(strategy, CompactHistoryStrategy):
            return strategy.threshold, strategy.keep_recent
    default = CompactHistoryStrategy()
    return default.threshold, default.keep_recent


def _history(items: list[Any]) -> list[tuple[str, str]]:
    calls = {item["call_id"]: item for item in items if item.get("type") == "function_call"}
    result = []
    for item in items:
        if item.get("type") == OUTPUT:
            call = calls.get(item["call_id"], {})
            result.append((call.get("name", "tool"), f"[Args] {call.get('arguments', '')}\n[Observation] {item['output']}"))
    return result
