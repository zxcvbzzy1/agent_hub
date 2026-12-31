"""保存每次模型调用实际发送的内容和回复，供以后导出训练数据。在后台写入，失败不影响模型调用。

一段执行里，后一次调用的内容大多和前一次相同，所以只保存新增的消息，读取时再拼回完整内容。
"""
from __future__ import annotations

import asyncio
import logging
import time
import uuid
from collections import deque

from application.ports.metrics import CallMetrics
from application.ports.training import Message, Record, TrainingImages, TrainingTurnRepository, TurnRecording
from domain.agent.agent import Agent
from domain.execution import current_execution_id, current_run_id

log = logging.getLogger(__name__)
FLUSH_SECONDS = 5


def shared_length(previous: list[Message], messages: list[Message]) -> int:
    """两次内容从头开始有多少条消息相同。"""
    for index, (old, new) in enumerate(zip(previous, messages, strict=False)):
        if old != new:
            return index
    return min(len(previous), len(messages))


class _Recording:
    def __init__(self, recorder: TrainingRecorder, header: Record):
        self._recorder, self._header = recorder, header
        self._turn, self._previous, self._tools = 0, [], None

    def save(self, call_id: str, messages: list[Message], tools: list[Record], reply: Message | None,
             metrics: CallMetrics) -> None:
        self._turn += 1
        shared = shared_length(self._previous, messages)
        record = {
            **self._header, "turn": self._turn, "call_id": call_id, "shared": shared, "messages": messages[shared:],
            "tools": None if tools == self._tools else tools, "reply": reply, "created_at": time.time(),
            "usage": {"prompt_tokens": metrics.prompt_tokens, "output_tokens": metrics.output_tokens}}
        # 回复通常会原样出现在下一次的内容里，一起参与比较就不用再存一遍。
        self._previous, self._tools = [*messages, *([reply] if reply else [])], tools
        self._recorder.add(record)


class _NoRecording:
    def save(self, *_) -> None:
        pass


class TrainingRecorder:
    def __init__(self, repository: TrainingTurnRepository, images: TrainingImages, *, enabled: bool = True):
        self._repository, self._images, self._enabled = repository, images, enabled
        self._waiting: dict[str, deque[Record]] = {}
        self._writers: dict[str, asyncio.Task] = {}

    def begin(self, agent: Agent, role: str, model: str) -> TurnRecording:
        if not self._enabled:
            return _NoRecording()
        return _Recording(self, {
            **agent.identity(), "run_id": agent.run_id, "segment_id": uuid.uuid4().hex,
            "execution_id": current_execution_id.get(), "role": role, "model": model})

    async def keep_image(self, file_id: str, suffix: str, content: bytes) -> None:
        """保存发给模型的图片。失败时这段执行不能导出，不影响任务。"""
        run_id = current_run_id.get()
        if not self._enabled or not run_id:
            return
        try:
            await asyncio.to_thread(self._images.save, run_id, file_id, suffix, content)
        except Exception:
            log.warning("Training image was not saved run=%s", run_id, exc_info=True)

    def add(self, record: Record) -> None:
        run_id = record["run_id"]
        self._waiting.setdefault(run_id, deque()).append(record)
        if run_id not in self._writers:
            self._writers[run_id] = asyncio.create_task(self._write(run_id))

    async def _write(self, run_id: str) -> None:
        """依次写入一次运行的记录。写失败的一段不能导出，导出时会发现缺少调用。"""
        waiting = self._waiting[run_id]
        try:
            while waiting:
                record = waiting.popleft()
                try:
                    await asyncio.to_thread(self._repository.add, record)
                except Exception:
                    log.warning("Training turn was not saved run=%s turn=%s", run_id, record["turn"], exc_info=True)
        finally:
            del self._waiting[run_id], self._writers[run_id]

    async def flush(self, run_id: str) -> None:
        """运行结束、释放控制之前调用，之后不会再有迟到的写入。"""
        writer = self._writers.get(run_id)
        if writer is None:
            return
        _, late = await asyncio.wait([writer], timeout=FLUSH_SECONDS)
        for task in late:
            log.warning("Training turns were not saved in time run=%s", run_id)
            task.cancel()

    async def delete(self, run_id: str) -> None:
        await asyncio.to_thread(self._repository.delete_run, run_id)
        await asyncio.to_thread(self._images.delete_run, run_id)
