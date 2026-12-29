"""一轮推理过程中，模型、工具和历史窗口之间共享的信息。"""
from __future__ import annotations

from dataclasses import dataclass, field

from domain.agent.agent import Agent
from domain.tool import Tool


@dataclass
class TurnSession:
    agent: Agent
    role: str
    tools: list[Tool] = field(default_factory=list)
    # 最近一次模型回复的思考内容，以及调用工具前写的说明。
    think: str = ""
    note: str = ""
    # SDK 会把工具里的取消当成普通失败，这里记下来，由推理循环重新抛出。
    interrupted: BaseException | None = None

    def ensure_active(self) -> None:
        if self.interrupted is not None:
            raise self.interrupted
