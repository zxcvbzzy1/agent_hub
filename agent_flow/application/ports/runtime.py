"""跨进程的执行控制：占用、取消、人工确认，以及事件的实时传输和归档。"""
from __future__ import annotations

from collections.abc import AsyncIterator, Awaitable, Callable
from contextlib import AbstractContextManager
from dataclasses import dataclass
from typing import Any, Protocol

State = dict[str, Any]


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


class ConfirmationStore(Protocol):
    async def save_confirmation(self, item: State) -> Any: ...

    async def get_confirmation(self, confirmation_id: str) -> State | None: ...

    async def confirmations(self, run_id: str) -> list[State]: ...

    async def execution_token(self, run_id: str) -> str:
        """当前执行的凭据；没有有效执行时抛 ValueError。"""
        ...

    async def retry(self, operation: Callable[[], Awaitable[Any]], *, revalidate: bool = False) -> Any: ...

    async def resolve_confirmation(self, run_id: str, confirmation_id: str, approved: bool, reason: str,
                                   *, answer: State | None = None) -> tuple[State, bool]: ...


class EventLog(Protocol):
    async def append(self, run_id: str, event: State, *, durable: bool) -> Any: ...

    async def events(self, run_id: str) -> list[State]: ...

    async def delete_events(self, run_id: str) -> int: ...

    def watch(self, run_id: str, cursor: str = "") -> AsyncIterator[StreamItem]: ...


class RunCache(Protocol):
    async def get(self, run_id: str, loader: Callable[[], State | None]) -> State | None: ...

    async def invalidate(self, run_id: str) -> bool: ...
