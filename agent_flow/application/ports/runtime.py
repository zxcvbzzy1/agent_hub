"""跨进程的执行控制：占用、取消、人工确认，以及事件的实时传输和归档。"""
from __future__ import annotations

from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import AbstractContextManager
from dataclasses import dataclass
from typing import Any, Protocol

State = dict[str, Any]
# 一次运行的最后一条事件。
FINAL_EVENTS = frozenset({"workflow.finished", "workflow.failed"})


class RuntimeUnavailable(RuntimeError):
    """运行依赖的服务暂时不可用，例如 Redis 断开或没有配置模型。"""


@dataclass(frozen=True)
class StreamItem:
    """kind 为 event、reset、ready、checkpoint 或 heartbeat。"""

    kind: str
    cursor: str = ""
    event: State | None = None
    reason: str = ""


class ExecutionControl(Protocol):
    on_orphan: Callable[[State], Awaitable[None]] | None
    on_health: Callable[[State], Awaitable[None]] | None

    async def claim(self, run_id: str) -> bool: ...

    def track(self, run_id: str, task: Any) -> None: ...

    def stop_reason(self, run_id: str) -> str:
        """运行为什么被停止。取消异常经过第三方库后可能丢失原因，所以单独记录。"""
        ...

    def execution_context(self, run_id: str) -> AbstractContextManager[None]: ...

    async def get_state(self, run_id: str) -> State | None: ...

    async def observe(self, run_id: str) -> State | None:
        """给状态查询用的快速读取，读不到时抛 RuntimeUnavailable。"""
        ...

    async def put_state(self, run_id: str, changes: State) -> State | None: ...

    async def release(self, run_id: str, status: str) -> None: ...

    async def request_cancel(self, run_id: str) -> State | None: ...

    async def delete_runtime(self, run_id: str) -> None: ...

    async def retry(self, operation: Callable[[], Awaitable[Any]], *, revalidate: bool = False) -> Any: ...


class RunInbox(Protocol):
    """发给一次运行、还没有读到的消息。"""

    async def send_message(self, run_id: str, item: State) -> str:
        """入队并返回消息的状态：queued、delivered、withdrawn 或 closed。运行还没有开始时返回空。重复发送不会重复入队。"""
        ...

    async def withdraw_message(self, run_id: str, message_id: str) -> str:
        """返回撤回之后的状态，含义同上。还没有送到的消息撤回后，也不能再入队。"""
        ...

    async def has_messages(self, run_id: str) -> bool:
        """有没有还没读到的消息，不取出。"""
        ...

    async def take_messages(self, run_id: str, batch: str) -> list[State]:
        """取出全部消息。没有收到结果时用相同的 batch 重试，会得到同一批。"""
        ...

    async def retry(self, operation: Callable[[], Awaitable[Any]], *, revalidate: bool = False) -> Any: ...


class ConfirmationStore(Protocol):
    async def save_confirmation(self, item: State) -> Any: ...

    async def get_confirmation(self, confirmation_id: str) -> State | None: ...

    async def confirmations(self, run_id: str) -> list[State]: ...

    async def execution_token(self, run_id: str) -> str:
        """当前执行的凭据；没有有效执行时抛 ValueError。"""
        ...

    async def retry(self, operation: Callable[[], Awaitable[Any]], *, revalidate: bool = False) -> Any: ...

    async def resolve_confirmation(self, run_id: str, confirmation_id: str, approved: bool, reason: str,
                                   *, answer: State | None = None,
                                   result: State | None = None) -> tuple[State, bool]:
        """answer 是提问的回答，只有原来的执行还有效时才保存；result 是按方案创建的结果。"""
        ...


class EventLog(Protocol):
    async def append(self, run_id: str, event: State, *, durable: bool) -> Any:
        """durable 为 False 的事件只发给正在看的人，不保存。"""
        ...

    async def events(self, run_id: str) -> list[State]: ...

    async def delete_events(self, run_id: str) -> int: ...

    def watch(self, run_id: str, cursor: str = "") -> AsyncIterator[StreamItem]:
        """先给出全部历史，再给出实时事件。重新发送历史之前先给出 reset。"""
        ...
