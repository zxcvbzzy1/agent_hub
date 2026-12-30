"""运行的对外操作。"""
from __future__ import annotations

import asyncio
import time
import uuid
from collections.abc import AsyncIterator
from typing import Any, Protocol

from application.events import HumanConfirmationService, RunEvents
from application.events.stream import ACTIVE_STATUSES
from application.execution.context_snapshot import ContextSnapshots
from application.ports.repositories import RunRepository
from application.ports.runtime import EventLog, ExecutionControl, StreamItem
from application.runs.executor import AgentDefinitions, RunExecutor
from application.runs.request import RunRequest
from application.runs.state import RunStates
from domain.execution import ExecutionRevoked

RATINGS = frozenset({"good", "bad", ""})
OWNER_LOST = "execution_owner_lost"
OWNER_LOST_MESSAGE = "执行进程连续五次无响应，运行已停止"


class WorkspacePaths(Protocol):
    def path_for(self, workspace_id: str, owner_id: str) -> str: ...


class RunService:
    def __init__(self, *, runs: RunRepository, states: RunStates, events: RunEvents, log: EventLog,
                 control: ExecutionControl, confirmations: HumanConfirmationService, agents: AgentDefinitions,
                 workspaces: WorkspacePaths, executor: RunExecutor, snapshots: ContextSnapshots):
        self._runs, self._states, self._events, self._log = runs, states, events, log
        self._control, self._confirmations, self._snapshots = control, confirmations, snapshots
        self._agents, self._workspaces, self._executor = agents, workspaces, executor
        control.on_orphan, control.on_health = self.handle_orphan, self.publish_health

    # ── 启动 ─────────────────────────────────────────────────────

    async def start(self, request: RunRequest) -> dict[str, Any]:
        """同一个 run_id 只执行一次，重复调用返回已有的运行。"""
        existing = await self._states.load(request.run_id)
        if existing is None:
            await asyncio.to_thread(self._validate, request)
            path = await asyncio.to_thread(self._workspaces.path_for, request.workspace_id, request.owner_id)
            existing, _ = await self._states.create(request.to_record(workspace_path=path))
        elif existing["owner_id"] != request.owner_id:
            raise ValueError("run_id 已被使用")
        # 创建之后、开始之前中断过的运行也从这里继续，占用操作保证只有一个执行方。
        if existing["status"] == "pending" and await self._control.claim(request.run_id):
            await self._launch(existing)
        return await self.get(request.run_id)

    def _validate(self, request: RunRequest) -> None:
        for agent_id in [request.lead_agent_id, *request.participants()]:
            definition = self._agents.definition(agent_id)
            if not definition.visible_to(request.owner_id):
                raise KeyError(f"Agent 不存在: {agent_id}")
            is_lead = agent_id == request.lead_agent_id
            if definition.agent_type != "executor" and not (is_lead and request.mode == "plan"):
                raise ValueError(f"只有计划模式的主智能体可以是编排者: {definition.name}")

    async def _launch(self, record: dict[str, Any]) -> None:
        run_id = record["run_id"]
        try:
            record = await self._states.update(run_id, {"status": "running", "started_at": time.time()})
            await self._events.publish(run_id, "task.updated", {"status": "running"})
        except Exception:
            await self._control.put_state(run_id, {"status": "failed"})
            raise
        self._control.track(run_id, asyncio.create_task(self._executor.run(record), name=f"run-{run_id}"))

    # ── 查询 ─────────────────────────────────────────────────────

    async def get(self, run_id: str) -> dict[str, Any]:
        record = await self._states.view(run_id)
        if record is None:
            raise KeyError(f"Run 不存在: {run_id}")
        return record

    async def events(self, run_id: str) -> list[dict[str, Any]]:
        await self.get(run_id)
        return await self._events.list(run_id)

    async def watch(self, run_id: str, cursor: str = "", agent_id: str = "") -> AsyncIterator[StreamItem]:
        await self.get(run_id)
        async for item in self._events.watch(run_id, cursor, agent_id=agent_id):
            yield item

    async def context_snapshot(self, run_id: str, agent_id: str) -> dict[str, Any]:
        """智能体最近一次发给模型的内容。"""
        return await self._snapshots.get(run_id, agent_id)

    async def context_usage(self, run_id: str) -> list[dict[str, Any]]:
        return await self._events.context_usage(run_id)

    async def rate(self, run_id: str, owner_id: str, rating: str) -> None:
        """保存用户对结果的评价：good、bad，或者空表示取消评价。"""
        if rating not in RATINGS:
            raise ValueError(f"不支持的评价：{rating}")
        record = await self._states.load(run_id)
        if record is None or record["owner_id"] != owner_id:
            raise KeyError(f"Run 不存在: {run_id}")
        await asyncio.to_thread(self._runs.annotate, run_id, {"rating": rating})

    # ── 取消和删除 ───────────────────────────────────────────────

    async def cancel(self, run_id: str) -> dict[str, Any]:
        record = await self._states.load(run_id)
        if record is None:
            raise KeyError(f"Run 不存在: {run_id}")
        if record["status"] not in ACTIVE_STATUSES:
            return record
        control = await self._control.get_state(run_id)
        if control and control.get("owner_worker"):
            await self._control.request_cancel(run_id)
            return {**record, "cancel_requested": True}
        await self._executor.mark_cancelled(run_id, "用户中断")
        await self._states.finish(run_id)
        return await self.get(run_id)

    async def delete(self, run_id: str) -> dict[str, int]:
        return await self._states.delete(run_id, self._log.delete_events)

    async def delete_by_agent(self, agent_id: str) -> int:
        run_ids = await asyncio.to_thread(self._runs.ids_by_agent, agent_id)
        for run_id in run_ids:
            await self.delete(run_id)
        return len(run_ids)

    # ── 执行进程失联 ─────────────────────────────────────────────

    async def publish_health(self, state: dict[str, Any]) -> None:
        record = await self._states.load(state["run_id"])
        if record and record["status"] in ACTIVE_STATUSES:
            await self._events.publish(state["run_id"], "task.updated", {
                "status": record["status"], "execution_health": state["execution_health"]})

    async def handle_orphan(self, state: dict[str, Any]) -> None:
        if not state.get("revoked"):
            return
        run_id = state["run_id"]
        record = await self._states.load(run_id)
        if record is None:
            await self._control.delete_runtime(run_id)
            return
        if record["status"] in ACTIVE_STATUSES:
            pending = await self._confirmations.list_pending(run_id)
            try:
                record = await self._states.update(run_id, {
                    "status": "failed", "error": OWNER_LOST_MESSAGE, "error_code": OWNER_LOST,
                    "finished_at": time.time(),
                    "orphan_confirmation_ids": [item["confirmation_id"] for item in pending]})
            except ExecutionRevoked:
                record = await self._states.load(run_id) or {}
        if record.get("error_code") == OWNER_LOST:
            await self._publish_owner_lost(run_id, state.get("execution_token", ""))
        await self._confirmations.close_orphans(run_id, record.get("orphan_confirmation_ids") or [])
        await self._states.finish(run_id)

    async def _publish_owner_lost(self, run_id: str, token: str) -> None:
        """事件编号固定：在写库和发事件之间再次中断时，重试不会产生重复事件。"""
        def event_id(kind: str) -> str:
            return str(uuid.uuid5(uuid.NAMESPACE_URL, f"owner-lost:{run_id}:{token}:{kind}"))
        await self._events.publish(run_id, "task.updated", {"status": "failed"}, event_id=event_id("task"))
        await self._events.publish(run_id, "workflow.failed", {
            "error": OWNER_LOST_MESSAGE, "error_code": OWNER_LOST}, event_id=event_id("workflow"))
