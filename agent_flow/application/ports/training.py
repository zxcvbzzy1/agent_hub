"""模型调用完整过程的保存，用来导出训练数据。"""
from __future__ import annotations

from typing import Any, Protocol

from application.ports.metrics import CallMetrics
from domain.agent.agent import Agent

Record = dict[str, Any]
Message = dict[str, Any]


class TurnRecording(Protocol):
    """一段执行的记录。一段执行从智能体收到任务开始，到给出结果为止。"""

    def save(self, call_id: str, messages: list[Message], tools: list[Record], reply: Message | None,
             metrics: CallMetrics) -> None:
        """保存一次成功的调用。messages 和 tools 是实际发送的内容，reply 是模型的回复，没有内容时为 None。

        立即返回，在后台写入。之后不能再修改传入的内容。
        """
        ...


class TurnRecorder(Protocol):
    def begin(self, agent: Agent, role: str, model: str) -> TurnRecording: ...


class TrainingTurnRepository(Protocol):
    """每次模型调用一条，按产生的顺序保存。"""

    def add(self, record: Record) -> None: ...

    def list(self, run_id: str) -> list[Record]:
        """同一段执行的记录按调用顺序排列。"""
        ...

    def delete_run(self, run_id: str) -> int: ...
