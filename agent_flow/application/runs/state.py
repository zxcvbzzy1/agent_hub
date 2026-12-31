"""运行状态以数据库为准；Redis 只控制执行。"""
from __future__ import annotations

import asyncio
import logging
import time
from typing import Any

from application.execution.context_snapshot import ContextSnapshots
from application.memory.coordinator import RunMemoryCoordinator
from application.ports.repositories import RunRepository
from application.ports.runtime import ExecutionControl, RuntimeUnavailable
from application.training.recorder import TrainingRecorder
from domain.errors import StateConflict
from domain.execution import ExecutionRevoked, current_execution_guard, ensure_execution_active
from domain.run import ACTIVE_STATUSES, is_active, is_final, sources_of

log = logging.getLogger(__name__)


class RunStates:
    def __init__(self, runs: RunRepository, control: ExecutionControl, memory: RunMemoryCoordinator,
                 snapshots: ContextSnapshots, recorder: TrainingRecorder):
        self._runs, self._control, self._memory = runs, control, memory
        self._snapshots, self._recorder = snapshots, recorder

    async def load(self, run_id: str) -> dict[str, Any] | None:
        return await asyncio.to_thread(self._runs.get, run_id)

    async def view(self, run_id: str) -> dict[str, Any] | None:
        """给界面看的状态，附带取消请求和执行进程的健康情况。"""
        record = await self.load(run_id)
        if not record or not is_active(record["status"]):
            return {**record, "cancel_requested": False} if record else None
        try:
            control = await self._control.observe(run_id) or {}
        except RuntimeUnavailable:
            return {**record, "cancel_requested": False,
                    "execution_health": {"status": "unavailable", "observed_at": time.time()}}
        health = control.get("execution_health", {"status": "healthy", "failed_probes": 0})
        return {**record, "cancel_requested": bool(control.get("cancel_requested")),
                "execution_health": {**health, "observed_at": time.time()}}

    async def create(self, record: dict[str, Any]) -> tuple[dict[str, Any], bool]:
        return await asyncio.to_thread(self._runs.create, record)

    async def update(self, run_id: str, changes: dict[str, Any]) -> dict[str, Any]:
        """只接受允许的状态变化，结束状态不可覆盖，延迟到达的旧执行方也不能再修改。"""
        status = changes.get("status")
        allowed = sources_of(status) if status else ACTIVE_STATUSES
        guard = current_execution_guard.get()
        if guard is not None and not guard.finalizing:
            await ensure_execution_active()
        item = await asyncio.to_thread(self._runs.update_from, run_id, allowed, changes)
        if item is None:
            record = await self.load(run_id)
            if record is None:
                raise KeyError(f"Run 不存在: {run_id}")
            if is_active(record["status"]):
                raise StateConflict(f"运行不能从 {record['status']} 变成 {status}")
            raise ExecutionRevoked(f"Run 已结束: {run_id}")
        if is_final(status) and guard is not None and guard.run_id == run_id:
            guard.commit_terminal()
        return item

    async def finish(self, run_id: str) -> None:
        """最终消息和事件都写完后才释放控制，删除操作据此等待执行方。"""
        await self._snapshots.flush(run_id)
        await self._recorder.flush(run_id)
        record = await self.load(run_id)
        if not record or not is_final(record["status"]):
            return
        await self._memory.archive(record)
        await self._control.release(run_id, record["status"])

    async def delete(self, run_id: str, delete_events) -> dict[str, int]:
        await self._wait_released(run_id)
        await self._memory.forget_run(run_id)
        events = await delete_events(run_id)
        await self._snapshots.delete(run_id)
        await self._recorder.delete(run_id)
        removed = await asyncio.to_thread(self._runs.delete, run_id)
        await self._control.delete_runtime(run_id)
        return {"events": events, "runs": removed}

    async def _wait_released(self, run_id: str) -> None:
        control = await self._control.get_state(run_id)
        if not control or not is_active(control.get("status")) or not control.get("owner_worker"):
            return
        await self._control.request_cancel(run_id)
        for _ in range(50):
            await asyncio.sleep(0.1)
            control = await self._control.get_state(run_id)
            if not control or not is_active(control.get("status")):
                return
        raise StateConflict("执行仍在停止中，请稍后重试删除")
