"""会话权限：用户选择“本会话都允许”以后，会话里的全部智能体再做同类操作时不再询问。"""
from __future__ import annotations

import asyncio
import time
from collections.abc import Iterable
from typing import Any

from application.events import HumanConfirmationService
from application.ports.repositories import PermissionRepository
from domain.agent.agent import Agent
from domain.permission import Permission, covered

REMEMBERED = "用户已允许，本会话不再询问"
FOLLOWED = "本会话已经允许这类操作"


def _parse(items: Iterable[dict[str, Any]]) -> tuple[Permission, ...]:
    return tuple(Permission(item["kind"], item["value"]) for item in items)


class PermissionService:
    def __init__(self, repository: PermissionRepository, confirmations: HumanConfirmationService):
        self._repository, self._confirmations = repository, confirmations

    async def allowed(self, agent: Agent, required: tuple[Permission, ...]) -> bool:
        """每次都重新读取，撤销以后立即生效。"""
        if not required or not agent.run.conversation_id:
            return False
        return covered(required, _parse(await self.list(agent.run.conversation_id)))

    async def approve(self, run_id: str, confirmation_id: str) -> dict[str, Any]:
        """允许这次操作，并在会话里记住。范围以审核时保存的为准，不接受调用方指定。"""
        for item in await self._confirmations.list_pending(run_id):
            if item["confirmation_id"] == confirmation_id and not item.get("permissions"):
                raise ValueError("这项操作不能在会话里记住")
        item = await self._confirmations.resolve(run_id, confirmation_id, approved=True, reason=REMEMBERED)
        # 可能已经被拒绝，或者随任务取消。
        if not item.get("approved") or not item.get("permissions"):
            return item
        for permission in _parse(item["permissions"]):
            await asyncio.to_thread(self._repository.add, item["conversation_id"], {
                **permission.to_dict(), "agent_id": item["agent_id"], "agent_name": item["agent_name"],
                "created_at": time.time()})
        await self._follow(run_id, item["conversation_id"])
        return item

    async def _follow(self, run_id: str, conversation_id: str) -> None:
        """同一次运行里正在等待的同类操作不用再逐个确认。"""
        granted = _parse(await self.list(conversation_id))
        for item in await self._confirmations.list_pending(run_id):
            if covered(_parse(item.get("permissions") or ()), granted):
                await self._confirmations.resolve(run_id, item["confirmation_id"], approved=True, reason=FOLLOWED)

    async def list(self, conversation_id: str) -> list[dict[str, Any]]:
        record = await asyncio.to_thread(self._repository.get, conversation_id)
        return record["items"] if record else []

    async def revoke(self, conversation_id: str, permission_id: str) -> None:
        """下一次操作时重新询问。已经撤销过时不报错。"""
        await asyncio.to_thread(self._repository.remove, conversation_id, permission_id)

    async def copy(self, source_id: str, target_id: str) -> None:
        """新会话沿用来源会话现在的权限，之后互不影响。重复调用不会覆盖新会话后来的修改。"""
        if not source_id or not target_id or source_id == target_id:
            raise ValueError("缺少来源会话或新会话")
        await asyncio.to_thread(self._repository.create, target_id, await self.list(source_id))

    async def delete(self, conversation_id: str) -> None:
        await asyncio.to_thread(self._repository.delete, conversation_id)
