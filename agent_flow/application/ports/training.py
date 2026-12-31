"""模型调用完整过程的保存，用来导出训练数据。"""
from __future__ import annotations

from pathlib import Path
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


class TrainingImages(Protocol):
    """发给模型的图片。模型服务里的文件在任务结束后删除，工作目录里的图片也可能修改，所以另外保存。"""

    def save(self, run_id: str, file_id: str, suffix: str, content: bytes) -> None:
        """file_id 是图片在模型服务里的编号，消息里用它引用图片。"""
        ...

    def find(self, run_id: str, file_id: str) -> Path | None:
        """返回保存的文件，文件名是内容的 sha256 加扩展名。"""
        ...

    def delete_run(self, run_id: str) -> None: ...
