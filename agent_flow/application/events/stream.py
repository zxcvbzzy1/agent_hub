"""一次运行的事件流。所有事件都写进同一条流，按产生顺序带游标读取。"""
from __future__ import annotations

import asyncio
import time
import uuid
from collections.abc import AsyncIterator
from contextlib import asynccontextmanager
from typing import Any

from application.ports.repositories import RunRepository
from application.ports.runtime import FINAL_EVENTS, EventLog, StreamItem
from domain.agent.agent import Agent
from domain.execution import current_execution_guard, current_execution_id, ensure_execution_active, is_internal_stop

ACTIVE_STATUSES = frozenset({"pending", "running"})
# 模型状态事件只允许携带这些字段，避免把请求内容带出去。
_MODEL_STATUS_FIELDS = frozenset({
    "run_id", "agent_id", "agent_name", "agent_type", "parent_agent_id", "temporary", "call_id", "call_role",
    "call_started_at", "model", "status", "status_sequence", "attempt", "max_attempts", "retry_delay",
    "elapsed_seconds", "error_code", "reason", "terminal", "cancelled", "has_output"})


def new_event(run_id: str, name: str, payload: dict[str, Any], event_id: str | None = None) -> dict[str, Any]:
    if name == "llm.call.updated":
        payload = {key: value for key, value in payload.items() if key in _MODEL_STATUS_FIELDS}
    return {
        "event_id": event_id or str(uuid.uuid4()), "run_id": run_id, "name": name,
        "agent_id": payload.get("agent_id") or payload.get("executor_id") or payload.get("planner_id", ""),
        "execution_id": payload.get("execution_id") or current_execution_id.get(),
        "payload": {"run_id": run_id, **payload}, "created_at": time.time()}


class RunEvents:
    def __init__(self, log: EventLog, runs: RunRepository):
        self._log, self._runs = log, runs

    async def publish(self, run_id: str, name: str, payload: dict[str, Any], *, event_id: str | None = None) -> dict:
        event = new_event(run_id, name, payload, event_id)
        await self._log.append(run_id, event, durable=True)
        return event

    async def publish_transient(self, run_id: str, name: str, payload: dict[str, Any]) -> None:
        """流式文字不写入归档，丢失一段不影响结果。"""
        await self._log.append(run_id, new_event(run_id, name, payload), durable=False)

    async def publish_agent(self, agent: Agent, name: str, payload: dict[str, Any]) -> None:
        await self.publish(agent.run_id, name, {**agent.identity(), **payload})

    async def publish_context(self, agent: Agent, name: str, payload: dict[str, Any]) -> None:
        """上下文用量和压缩状态保存最新一份，供查询接口使用。"""
        section = "usage" if name == "context.usage.updated" else "compaction"
        payload = {**agent.identity(), **payload, "run_id": agent.run_id, "updated_at": time.time()}
        if await asyncio.to_thread(self._runs.save_context_usage, agent.run_id, agent.id, section, payload):
            await self.publish(agent.run_id, name, payload)

    async def context_usage(self, run_id: str) -> list[dict[str, Any]]:
        run = await asyncio.to_thread(self._runs.get, run_id)
        if run is None:
            raise KeyError("运行不存在")
        items = []
        for row in (run.get("context_usage") or {}).values():
            compaction = row.get("compaction")
            if compaction and compaction.get("status") == "started" and run["status"] not in ACTIVE_STATUSES:
                compaction = {**compaction, "status": "cancelled" if run["status"] == "cancelled" else "failed",
                              "updated_at": run.get("finished_at") or time.time()}
            usage = row.get("usage") or {key: value for key, value in (compaction or {}).items()
                                         if key in {"agent_id", "agent_name", "agent_type", "model"}}
            items.append({**usage, "compaction": compaction})
        return items

    async def list(self, run_id: str) -> list[dict[str, Any]]:
        return await self._log.events(run_id)

    async def watch(self, run_id: str, cursor: str = "", *, agent_id: str = "") -> AsyncIterator[StreamItem]:
        """补发历史后接实时事件，运行结束后停止。agent_id 只留下这个智能体自己的事件和运行结束事件。"""
        replayed = ended = False
        async for item in self._log.watch(run_id, cursor):
            event = item.event
            if event is None:
                yield item
                if item.kind == "reset":
                    replayed, ended = True, False
                elif item.kind == "ready" and replayed:
                    # 刚发完全部历史，有没有结束已经知道，不用再查。
                    if ended:
                        return
                    replayed = False
                elif item.kind in {"ready", "heartbeat"} and await self._finished(run_id):
                    return
                continue
            ended = ended or event["name"] in FINAL_EVENTS
            if not agent_id or event.get("agent_id") == agent_id or event["name"] in FINAL_EVENTS:
                yield item
            elif item.cursor:
                yield StreamItem("checkpoint", cursor=item.cursor)
            # 历史事件没有游标，要等 ready 给出位置后才能结束。
            if item.cursor and event["name"] in FINAL_EVENTS:
                return

    async def _finished(self, run_id: str) -> bool:
        run = await asyncio.to_thread(self._runs.get, run_id)
        if run is None:
            return True
        return run["status"] not in ACTIVE_STATUSES and any(
            event["name"] in FINAL_EVENTS for event in await self._log.events(run_id))

    @asynccontextmanager
    async def execution(self, agent: Agent, *, phase: str = "execute", step_id: str = "", execution_id: str = ""):
        """记录一个智能体的一段执行，界面用它显示卡片状态。"""
        await ensure_execution_active()
        token = current_execution_id.set(execution_id or str(uuid.uuid4()))
        payload = {"phase": phase, "step_id": step_id}
        try:
            await self.publish_agent(agent, "agent.execution.started", payload)
            try:
                yield
            except asyncio.CancelledError as exc:
                if not is_internal_stop(exc):
                    binding = current_execution_guard.set(None)
                    try:
                        await self.publish_agent(agent, "agent.execution.cancelled", payload)
                    finally:
                        current_execution_guard.reset(binding)
                raise
            except Exception as exc:
                await self.publish_agent(agent, "agent.execution.failed", {**payload, "error": str(exc)})
                raise
            else:
                failed = phase == "execute" and not agent.states["is_finished"]
                await self.publish_agent(agent, "agent.execution.failed" if failed else "agent.execution.finished", payload)
        finally:
            current_execution_id.reset(token)
