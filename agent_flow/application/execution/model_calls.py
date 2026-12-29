"""把模型调用的过程写成运行事件。状态上报不参与推理，失败也不影响模型调用。"""
from __future__ import annotations

import asyncio
import logging
import time
import uuid
from collections.abc import Sequence
from contextlib import asynccontextmanager, suppress
from typing import Any

from application.events import RunEvents
from application.execution.context_usage import measure_context
from application.execution.questions import SystemQuestions
from application.ports.agents import ModelLimits
from domain.agent.agent import Agent
from domain.execution import ensure_execution_active
from domain.tool import Tool

log = logging.getLogger(__name__)
CAPACITY_QUESTION = [{
    "question": "当前输入超过模型上下文容量，是否重试压缩？压缩失败的原始反馈仍然保留。",
    "type": "single", "options": ["重试压缩", "取消本次任务"]}]


class ReportedCall:
    """一次模型调用。report 是同步的，网关可以直接当作进度回调使用。"""

    def __init__(self, events: RunEvents, agent: Agent, role: str, model: str):
        self.id = str(uuid.uuid4())
        self._events, self._agent, self._role, self._model = events, agent, role, model
        self._started_at = time.time()
        self._statuses: asyncio.Queue = asyncio.Queue()
        self._status_sequence = self._sequence = 0
        self._attempt = self._max_attempts = 1
        self._failed = False
        self._publisher = asyncio.create_task(self._publish_statuses())

    def report(self, item: dict[str, Any]) -> None:
        self._attempt = item.get("attempt", self._attempt)
        self._max_attempts = item.get("max_attempts", self._max_attempts)
        self._failed = self._failed or item.get("status") == "failed"
        self._status_sequence += 1
        self._statuses.put_nowait({
            **item, "call_id": self.id, "call_started_at": self._started_at, "call_role": self._role,
            "model": self._model, "attempt": self._attempt, "max_attempts": self._max_attempts,
            "status_sequence": self._status_sequence, "terminal": item.get("terminal", item.get("status") == "failed")})

    async def delta(self, text: str) -> None:
        if not text:
            return
        if not self._sequence:
            self.report({"status": None, "has_output": True})
        self._sequence += 1
        await self._events.publish_transient(self._agent.run_id, "llm.delta", {
            **self._agent.identity(), "call_role": self._role, "call_id": self.id, "attempt": self._attempt,
            "delta": text, "sequence": self._sequence})

    async def complete(self, content: str) -> None:
        await self._events.publish_agent(self._agent, "llm.completed", {
            "call_role": self._role, "call_id": self.id, "content": content, "attempt": self._attempt,
            "token_chunks": self._sequence})

    def failed(self, exc: Exception) -> None:
        if not self._failed:
            self.report({"status": "failed", "reason": f"模型调用异常（{type(exc).__name__}）"})

    async def start(self) -> None:
        await self._events.publish_agent(self._agent, "llm.started", {
            "call_role": self._role, "model": self._model, "call_id": self.id})

    async def _publish_statuses(self) -> None:
        while (item := await self._statuses.get()) is not None:
            try:
                await self._events.publish_agent(self._agent, "llm.call.updated", item)
            except Exception:
                log.warning("Model status publication failed call=%s", self.id, exc_info=True)

    async def close(self) -> None:
        self._statuses.put_nowait(None)
        try:
            await asyncio.wait_for(asyncio.shield(self._publisher), 2)
        except (TimeoutError, asyncio.CancelledError) as exc:
            self._publisher.cancel()
            with suppress(asyncio.CancelledError):
                await self._publisher
            if isinstance(exc, asyncio.CancelledError) and asyncio.current_task().cancelling():
                raise
            log.warning("Model status delivery unavailable call=%s", self.id)


class ModelCallReporter:
    def __init__(self, events: RunEvents, questions: SystemQuestions):
        self._events, self._questions = events, questions

    @asynccontextmanager
    async def call(self, agent: Agent, role: str, limits: ModelLimits, messages: list[dict[str, Any]],
                   tools: Sequence[Tool] = (), *, measured: bool = True):
        """measured 为 False 时不更新用量，用于摘要这类内部调用。"""
        await ensure_execution_active()
        call = ReportedCall(self._events, agent, role, limits.model)
        try:
            if measured:
                usage = measure_context(agent, role, limits, messages, tools)
                await self._events.publish_context(agent, "context.usage.updated", {**usage, "call_id": call.id})
            await call.start()
            yield call
        except asyncio.CancelledError:
            call.report({"status": None, "terminal": True, "cancelled": True})
            raise
        except Exception as exc:
            call.failed(exc)
            raise
        else:
            call.report({"status": None, "terminal": True})
        finally:
            await call.close()

    def over_capacity(self, agent: Agent, role: str, limits: ModelLimits, messages: list[dict[str, Any]],
                      tools: Sequence[Tool] = ()) -> bool:
        return measure_context(agent, role, limits, messages, tools)["input_tokens"] > limits.context_window

    async def confirm_retry(self, agent: Agent) -> None:
        answer = await self._questions.ask(agent, CAPACITY_QUESTION)
        if answer["answers"][0].get("selected_option_ids") != ["o1"]:
            raise asyncio.CancelledError("context_capacity_cancelled")

    async def publish(self, agent: Agent, name: str, payload: dict[str, Any]) -> None:
        await self._events.publish_agent(agent, name, payload)
