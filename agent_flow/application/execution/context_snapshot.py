"""保存每个智能体最近一次发给模型的内容，供界面查看。在后台写入，失败不影响模型调用。"""
from __future__ import annotations

import asyncio
import json
import logging
from collections.abc import Sequence
from typing import Any

from application.execution.context_usage import TOOL_OUTPUT, Component
from application.ports.repositories import ContextSnapshotRepository, Record
from domain.agent.agent import Agent
from domain.tool import Tool

log = logging.getLogger(__name__)
TOOL_ITEM_CHARS = 20_000
SNAPSHOT_BYTES = 4 * 1024 * 1024
FLUSH_SECONDS = 5
# 上下文来源的名称与配置里的编号不一致的几项，界面用编号对应到顺序和开关。
_PROVIDER_IDS = {"user": "user_prompt", "executors": "executor_status", "task": "state"}


def _items(component: Component, tools: Sequence[Tool]) -> list[tuple[str, str]]:
    if component.id == "tools":
        return [(tool.name, f"{tool.description}\n\n{json.dumps(tool.input_schema, ensure_ascii=False, indent=2)}")
                for tool in tools]
    return [(component.title, component.text)] if component.text else []


def _clip(text: str, chars: int | None, size: int) -> str:
    text = text if chars is None else text[:chars]
    data = text.encode(errors="replace")
    return text if len(data) <= size else data[:max(size, 0)].decode(errors="ignore")


def build_sections(components: list[Component], tools: Sequence[Tool] = ()) -> list[dict[str, Any]]:
    """同一类内容合并成一节，按第一次出现的顺序排列。过长的内容截断，并记下原来的长度。"""
    sections: dict[str, dict[str, Any]] = {}
    for component in components:
        section = sections.setdefault(component.name, {
            "name": component.name, "provider_id": _PROVIDER_IDS.get(component.name, component.name), "tokens": 0,
            "items": []})
        section["tokens"] += component.tokens
        section["items"] += [{"title": title, "text": text} for title, text in _items(component, tools)]
    # 空间不够时先保留工具反馈以外的内容，再保留较新的反馈。
    fixed = [item for name, section in sections.items() if name != TOOL_OUTPUT for item in section["items"]]
    feedback = sections.get(TOOL_OUTPUT, {"items": []})["items"]
    remaining = SNAPSHOT_BYTES
    for item, chars in [*((item, None) for item in fixed), *((item, TOOL_ITEM_CHARS) for item in reversed(feedback))]:
        text = _clip(item["text"], chars, remaining)
        remaining -= len(text.encode(errors="replace"))
        item.update(text=text, chars=len(item["text"]), truncated=len(text) < len(item["text"]))
    return list(sections.values())


class ContextSnapshots:
    def __init__(self, repository: ContextSnapshotRepository):
        self._repository = repository
        self._pending: dict[tuple[str, str], tuple[Record, list[Component], Sequence[Tool]]] = {}
        self._writers: dict[tuple[str, str], asyncio.Task] = {}

    def save(self, agent: Agent, usage: Record, components: list[Component], tools: Sequence[Tool] = ()) -> None:
        """立即返回。上一份还没有写完时，只保留最新的一份。"""
        key = (agent.run_id, agent.id)
        header = {name: usage[name] for name in ("model", "phase", "created_at", "context_window", "input_tokens",
                                                 "count_method", "image_count")}
        self._pending[key] = ({**agent.identity(), "run_id": agent.run_id, **header}, components, tools)
        if key not in self._writers:
            self._writers[key] = asyncio.create_task(self._write(key))

    async def _write(self, key: tuple[str, str]) -> None:
        try:
            while (item := self._pending.pop(key, None)) is not None:
                try:
                    await asyncio.to_thread(self._store, *item)
                except Exception:
                    log.warning("Context snapshot was not saved run=%s agent=%s", *key, exc_info=True)
        finally:
            del self._writers[key]

    def _store(self, header: Record, components: list[Component], tools: Sequence[Tool]) -> None:
        self._repository.save({**header, "sections": build_sections(components, tools)})

    async def flush(self, run_id: str) -> None:
        """运行结束、释放控制之前调用，之后不会再有迟到的写入。"""
        writers = [task for key, task in self._writers.items() if key[0] == run_id]
        if not writers:
            return
        _, late = await asyncio.wait(writers, timeout=FLUSH_SECONDS)
        for task in late:
            task.cancel()

    async def get(self, run_id: str, agent_id: str) -> Record:
        record = await asyncio.to_thread(self._repository.get, run_id, agent_id)
        if record is None:
            raise KeyError("还没有保存上下文内容")
        return record

    async def delete(self, run_id: str) -> None:
        await asyncio.to_thread(self._repository.delete_run, run_id)
