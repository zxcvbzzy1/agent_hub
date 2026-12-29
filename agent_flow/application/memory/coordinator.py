"""一次运行与长期记忆的衔接。记忆出错只记录，不影响运行。"""
from __future__ import annotations

import asyncio
import logging
from typing import Any

from application.events import RunEvents
from application.memory.service import LongTermMemoryService
from application.ports.repositories import RunRepository
from domain.memory.long.document import MemoryDocumentSnapshot

log = logging.getLogger(__name__)


def memory_user(record: dict[str, Any]) -> str:
    return (record.get("memory_scope") or {}).get("user_id", "")


class RunMemoryCoordinator:
    def __init__(self, memory: LongTermMemoryService | None, runs: RunRepository, events: RunEvents):
        self._memory, self._runs, self._events = memory, runs, events

    def enabled(self, record: dict[str, Any]) -> bool:
        return self._memory is not None and bool(memory_user(record))

    async def _annotate(self, run_id: str, **changes: Any) -> None:
        try:
            await asyncio.to_thread(self._runs.annotate, run_id, changes)
        except Exception:
            log.exception("Cannot record long-term memory status for %s", run_id)

    async def prepare(self, record: dict[str, Any]) -> MemoryDocumentSnapshot:
        """读取用户的长期记忆文件，并登记这次运行使用过它。"""
        run_id = record["run_id"]
        if not self.enabled(record) or self._memory.documents is None:
            return MemoryDocumentSnapshot()
        try:
            snapshot = await asyncio.to_thread(self._memory.documents.snapshot, memory_user(record))
        except Exception as exc:
            log.exception("Memory document load failed for %s", run_id)
            await self._annotate(run_id, memory_document_error=str(exc))
            return MemoryDocumentSnapshot()
        await self._annotate(run_id, memory_document_revision=snapshot.revision,
                             memory_document_path=snapshot.file_path, memory_document_error="")
        if snapshot.block_ids:
            try:
                await asyncio.to_thread(self._memory.repository.mark_used, list(snapshot.block_ids), run_id)
            except Exception:
                log.exception("Long-term usage accounting failed for %s", run_id)
        return snapshot

    async def archive(self, record: dict[str, Any]) -> None:
        run_id = record["run_id"]
        if not self.enabled(record) or not record.get("memory_write_enabled"):
            await self._annotate(run_id, memory_status="skipped")
            return
        if record.get("memory_status") == "ready":
            return
        try:
            events = await self._events.list(run_id)
            source = await asyncio.to_thread(self._memory.archive_run, record, events)
            await self._annotate(run_id, memory_status=source["index_status"],
                                 memory_source_id=source["source_id"], memory_error="")
        except Exception as exc:
            log.exception("Long-term archive failed for %s", run_id)
            await self._annotate(run_id, memory_status="failed", memory_error=str(exc))

    async def forget_run(self, run_id: str) -> None:
        if self._memory is not None:
            await asyncio.to_thread(self._memory.delete_sources, run_id=run_id)
