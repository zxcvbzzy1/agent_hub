"""人工确认、提问和派发请求。记录跨进程共享，只有等待中的执行留在本进程。"""
from __future__ import annotations

import asyncio
import time
import uuid
from typing import Any

from application.events.stream import RunEvents
from application.ports.repositories import RunRepository
from application.ports.runtime import ConfirmationStore
from domain.agent.agent import Agent
from domain.errors import StateConflict
from domain.execution import current_execution_guard, ensure_execution_active, is_internal_stop
from domain.permission import Permission
from domain.questions import normalize_questions, validate_question_answers
from domain.run import is_active
from domain.tool import Tool

POLL_SECONDS = 0.5
CONVERSATION_KIND = "conversation"
# 这些请求由 im_server 处理，同意时必须带上处理结果。
RESULT_KINDS = frozenset({"creation", CONVERSATION_KIND})


def public_item(item: dict[str, Any]) -> dict[str, Any]:
    """去掉执行凭证和附件在本机的位置。"""
    result = {key: value for key, value in item.items() if key != "execution_token"}
    if result.get("answer"):
        files = [{key: value for key, value in file.items() if key != "path"} for file in result["answer"]["attachments"]]
        result["answer"] = {**result["answer"], "attachments": files}
    return result


def confirmation_event_id(item: dict[str, Any], phase: str) -> str:
    return str(uuid.uuid5(uuid.NAMESPACE_URL, f"confirmation:{item['confirmation_id']}:{phase}"))


class HumanConfirmationService:
    def __init__(self, store: ConfirmationStore, events: RunEvents, runs: RunRepository):
        self._store, self._events, self._runs = store, events, runs

    async def request_approval(self, agent: Agent, tool: Tool, arguments: dict[str, Any], reason: str,
                               permissions: tuple[Permission, ...] = ()) -> dict[str, Any]:
        """返回 approved 和 reason。permissions 是用户可以在会话里记住的范围，为空时只能允许这一次。"""
        remembered = [item.to_dict() for item in permissions] if agent.run.conversation_id else []
        item = self._new_item(agent, tool, arguments, kind="approval", review_reason=reason,
                              conversation_id=agent.run.conversation_id, permissions=remembered)
        resolved = await self._wait(item)
        if resolved is None:
            return {"approved": False, "reason": "确认请求已删除"}
        return {"approved": resolved["approved"], "reason": resolved["reason"]}

    async def ask(self, agent: Agent, tool: Tool, questions: Any) -> dict[str, Any]:
        """向用户提问并等待回答；用户取消时取消整个任务。"""
        item = self._new_item(agent, tool, {"questions": questions}, kind="question",
                              questions=normalize_questions(questions))
        item["execution_token"] = await self._store.execution_token(agent.run_id)
        resolved = await self._wait(item)
        if resolved is None:
            raise asyncio.CancelledError("问题已删除")
        await ensure_execution_active()
        if resolved.get("answer") is None:
            raise asyncio.CancelledError(resolved.get("reason", "question_cancelled"))
        return resolved["answer"]

    async def propose(self, agent: Agent, tool: Tool, proposal: dict[str, Any]) -> dict[str, Any]:
        """提出创建方案并等待用户确认。创建由 im_server 完成，结果随确认一起返回。"""
        return self._answered(await self._wait(self._new_item(agent, tool, {}, kind="creation", proposal=proposal)))

    async def request(self, agent: Agent, tool: Tool, request: dict[str, Any]) -> dict[str, Any]:
        """请 im_server 创建或操作子会话，不需要用户确认。返回 approved、reason 和 result。"""
        return self._answered(await self._wait(self._new_item(agent, tool, {}, kind=CONVERSATION_KIND, request=request)))

    @staticmethod
    def _answered(resolved: dict[str, Any] | None) -> dict[str, Any]:
        if resolved is None:
            return {"approved": False, "reason": "请求已删除"}
        return {"approved": resolved["approved"], "reason": resolved["reason"], "result": resolved.get("result") or {}}

    @staticmethod
    def _new_item(agent: Agent, tool: Tool, arguments: dict[str, Any], **fields: Any) -> dict[str, Any]:
        return {"confirmation_id": str(uuid.uuid4()), "run_id": agent.run_id, **agent.identity(),
                "tool_name": tool.name, "called_event_name": f"{tool.event_prefix}.called",
                "arguments": arguments, "status": "pending", "created_at": time.time(), **fields}

    async def _wait(self, item: dict[str, Any]) -> dict[str, Any] | None:
        try:
            await self._store.retry(lambda: self._store.save_confirmation(item), revalidate=True)
            await self._store.retry(lambda: self._publish(item, "requested"), revalidate=True)
            while True:
                await ensure_execution_active()
                current = await self._store.retry(
                    lambda: self._store.get_confirmation(item["confirmation_id"]), revalidate=True)
                if not current or current["status"] != "pending":
                    return current
                await asyncio.sleep(POLL_SECONDS)
        except asyncio.CancelledError as exc:
            if not is_internal_stop(exc):
                await self._abandon(item)
            raise

    async def _abandon(self, item: dict[str, Any]) -> None:
        """取消可能发生在保存之后的任何一步，都要让页面上的确认消失。"""
        binding = current_execution_guard.set(None)
        try:
            await self._store.retry(lambda: self.resolve(
                item["run_id"], item["confirmation_id"], approved=False, reason="运行已取消"))
        except KeyError:
            pass  # 取消发生在第一次保存之前。
        finally:
            current_execution_guard.reset(binding)

    async def _publish(self, item: dict[str, Any], phase: str) -> None:
        """派发请求不需要用户处理，使用单独的事件名。事件编号固定，重复发布由事件日志去重。"""
        name = CONVERSATION_KIND if item.get("kind") == CONVERSATION_KIND else "human.confirmation"
        await self._events.publish(item["run_id"], f"{name}.{phase}", public_item(item),
                                   event_id=confirmation_event_id(item, phase))

    async def list_pending(self, run_id: str) -> list[dict[str, Any]]:
        return [public_item(item) for item in await self._store.confirmations(run_id)]

    async def resolve(self, run_id: str, confirmation_id: str, *, approved: bool, reason: str = "",
                      result: dict[str, Any] | None = None) -> dict[str, Any]:
        current = await self._store.get_confirmation(confirmation_id)
        if current and current.get("kind") == "question" and approved:
            raise ValueError("问题必须通过答案接口提交，不能通过允许执行来回答")
        needs_result = bool(current) and current.get("kind") in RESULT_KINDS
        if needs_result and approved and not result:
            raise ValueError("这个请求由系统处理，不能只允许执行")
        item, changed = await self._store.resolve_confirmation(
            run_id, confirmation_id, approved, reason or ("用户已确认" if approved else "用户拒绝执行"),
            result=result if approved and needs_result else None)
        if changed:
            await self._publish(item, "resolved")
        return public_item(item)

    async def answer(self, run_id: str, confirmation_id: str, *, answers: list,
                     attachments: list | None = None) -> dict[str, Any]:
        item = await self._store.get_confirmation(confirmation_id)
        if not item or item["run_id"] != run_id or item.get("kind") != "question":
            raise KeyError("问题不存在")
        run = await asyncio.to_thread(self._runs.get, run_id)
        if not run:
            raise KeyError("运行不存在")
        if item["status"] == "pending" and not is_active(run["status"]):
            raise StateConflict("运行已结束，不能提交答案")
        value = {"answers": validate_question_answers(item["questions"], answers), "attachments": attachments or []}
        item, _ = await self._store.resolve_confirmation(run_id, confirmation_id, True, "用户已回答", answer=value)
        if item.get("answer") is None:
            raise StateConflict("问题已取消，不能提交答案")
        await self._publish(item, "resolved")
        return public_item(item)

    async def close_orphans(self, run_id: str, confirmation_ids: list[str]) -> None:
        """执行进程失联后关闭它留下的确认。"""
        for confirmation_id in confirmation_ids:
            item, _ = await self._store.resolve_confirmation(run_id, confirmation_id, False, "执行进程失联")
            if item.get("reason") == "执行进程失联":
                await self._publish(item, "resolved")
