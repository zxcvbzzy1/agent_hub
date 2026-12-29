"""执行权限和当前执行的标识。检查方式由运行时适配器绑定。"""
from __future__ import annotations

import asyncio
from contextvars import ContextVar


class ExecutionRevoked(asyncio.CancelledError):
    """执行方失去了权限，不是用户取消。"""


USER_CANCELLED = "user_cancelled"
REVOKED = "execution_revoked"
WORKER_SHUTDOWN = "worker_shutdown"

INTERNAL_REASONS = frozenset({REVOKED, WORKER_SHUTDOWN})

# 取消异常经过第三方库后会丢失原因，所以由运行时单独提供。
current_stop_reason = ContextVar("stop_reason", default=lambda: "")
current_execution_guard = ContextVar("execution_guard", default=None)
# 只用来给日志和事件补充标识，不用来查找对象。
current_run_id: ContextVar[str] = ContextVar("current_run_id", default="")
current_execution_id: ContextVar[str] = ContextVar("current_execution_id", default="")


async def ensure_execution_active() -> None:
    guard = current_execution_guard.get()
    if guard is not None:
        await guard()


def is_internal_stop(exc: asyncio.CancelledError) -> bool:
    """本进程失去执行权或正在关闭。这时不能再写入取消状态，由其他进程接手。"""
    return isinstance(exc, ExecutionRevoked) or current_stop_reason.get()() in INTERNAL_REASONS
