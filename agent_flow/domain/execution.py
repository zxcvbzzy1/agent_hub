"""执行权限：当前执行是否仍被允许继续。检查方式由运行时适配器绑定。"""
from __future__ import annotations

import asyncio
from contextvars import ContextVar


class ExecutionRevoked(asyncio.CancelledError):
    """The execution owner has lost permission; this is not a user cancellation."""


current_execution_guard = ContextVar("execution_guard", default=None)


async def ensure_execution_active():
    guard = current_execution_guard.get()
    if guard is not None:
        await guard()
