"""主智能体请其他智能体参与。对方在后台执行，主智能体可以继续工作、等待结果或者停掉它。"""
from __future__ import annotations

import asyncio
import logging
from collections.abc import Sequence
from contextlib import asynccontextmanager
from typing import Any

from application.events import RunEvents
from application.execution.assembler import TEMPORARY_KINDS, AgentAssembler
from application.execution.executor import AgentExecutionService
from application.ports.agents import Observer
from application.ports.runtime import RunInbox
from domain.agent.agent import Agent
from domain.agent.artifacts import artifact_list
from domain.agent.delegation import FAILED, FINISHED, RUNNING, STOPPED, Delegation, DelegationScope
from domain.agent.images import ImageReference
from domain.execution import ensure_execution_active
from domain.tool import ToolError

log = logging.getLogger(__name__)
POLL_SECONDS = 0.5


class DelegationService:
    def __init__(self, assembler: AgentAssembler, executor: AgentExecutionService, events: RunEvents,
                 inbox: RunInbox, observer: Observer):
        self._assembler, self._executor = assembler, executor
        self._events, self._inbox, self._observer = events, inbox, observer

    @asynccontextmanager
    async def session(self, parent: Agent):
        """主智能体的执行过程。无论怎样结束，都先停掉还没有完成的智能体。"""
        scope, lead = self._scope(parent), asyncio.current_task()
        # 智能体自己取消任务时，例如用户取消了它的提问，整个任务一起取消。
        causes: list[asyncio.CancelledError] = []

        def cancelled(exc: asyncio.CancelledError) -> None:
            causes.append(exc)
            if len(causes) == 1:
                lead.cancel()
        scope.on_cancelled = cancelled
        try:
            yield
        except asyncio.CancelledError:
            if not causes:
                raise
            lead.uncancel()
            raise causes[0] from None
        finally:
            await self._stop(scope.active())

    async def delegate(self, parent: Agent, *, task: str, agent_id: str = "", agent_type: str = "",
                       images: list[dict[str, Any]] | None = None) -> Delegation:
        """马上返回，不等待对方完成。"""
        scope = self._scope(parent)
        if not isinstance(task, str) or not task.strip():
            raise ToolError("必须提供非空 task")
        try:
            references = [ImageReference.parse(item) for item in images or []]
            child = self._create(parent, agent_id, agent_type)
            if references and not child.visual:
                raise ValueError("图片输入需要请能查看图片的智能体，例如 agent_type 为 vlm")
            item = scope.add(child.id, child.name)
        except ValueError as exc:
            raise ToolError(str(exc)) from exc
        item.worker = asyncio.create_task(self._work(scope, item, child, task, references),
                                          name=f"delegation-{parent.run_id}-{item.delegation_id}")
        return item

    async def wait(self, parent: Agent, *, everyone: bool = False) -> tuple[list[Delegation], list[Delegation], bool]:
        """等到有智能体完成，或者全部完成。用户发来新消息时提前返回。

        返回新完成的、还在执行的，以及是否因为新消息而返回。
        """
        scope = self._scope(parent)
        if not scope.active() and not scope.unread():
            raise ToolError("没有正在执行的委派，也没有未读的结果。刚刚和 delegate_agent 同时调用时，请再调用一次")
        messaged = False
        while scope.active() and (everyone or not scope.unread()):
            await ensure_execution_active()
            messaged = await self._inbox.retry(lambda: self._inbox.has_messages(parent.run_id), revalidate=True)
            if messaged:
                break
            # 检查消息期间可能刚好全部完成。
            if workers := [item.worker for item in scope.active()]:
                await asyncio.wait(workers, timeout=POLL_SECONDS, return_when=asyncio.FIRST_COMPLETED)
        return scope.take_results(), scope.active(), messaged

    async def stop(self, parent: Agent, delegation_id: str) -> tuple[Delegation, bool]:
        """返回委派，以及是不是这次停掉的。已经结束的不受影响。"""
        try:
            item = self._scope(parent).find(delegation_id)
        except ValueError as exc:
            raise ToolError(str(exc)) from exc
        if not item.active:
            return item, False
        await self._stop([item])
        # 停止之前刚好完成的，结果仍然可以读取。
        item.read = item.status == STOPPED
        return item, item.read

    @staticmethod
    def _scope(parent: Agent) -> DelegationScope:
        if parent.delegation is None:
            raise ToolError("被请来的智能体不能再请别人")
        return parent.delegation

    def _create(self, parent: Agent, agent_id: str, agent_type: str) -> Agent:
        if bool(agent_id) == bool(agent_type):
            raise ValueError("agent_id 和 agent_type 必须且只能提供一个")
        if agent_id:
            return self._assembler.build(parent.delegation.resolve(agent_id), parent.run, parent=parent)
        if agent_type not in TEMPORARY_KINDS:
            raise ValueError("agent_type 必须是 react 或 vlm")
        return self._assembler.build_temporary(agent_type, parent)

    async def _work(self, scope: DelegationScope, item: Delegation, child: Agent, task: str,
                    images: Sequence[ImageReference]) -> None:
        try:
            async with scope.slots:
                item.status = RUNNING
                async with self._events.execution(child):
                    with self._observer.agent(child, "execute"):
                        final = await self._executor.execute(child, task, images=images, keep_history=False)
            # 主智能体看不到对方的工具结果，要附上产物清单才能在回答里引用。
            item.result, item.status = "\n\n".join(filter(None, [final, artifact_list(child.artifacts)])), FINISHED
        except asyncio.CancelledError as exc:
            item.status = STOPPED
            if not item.stopping:
                scope.on_cancelled(exc)
            raise
        except Exception as exc:
            log.exception("Delegated agent failed: run=%s agent=%s", child.run_id, child.id)
            item.result, item.status = f"{type(exc).__name__}：{exc}", FAILED

    @staticmethod
    async def _stop(items: Sequence[Delegation]) -> None:
        for item in items:
            item.stopping = True
            item.worker.cancel()
        if items:
            await asyncio.wait([item.worker for item in items])
        for item in items:
            # 还没有开始就停止的，_work 没有机会更新状态。
            if item.active:
                item.status = STOPPED
