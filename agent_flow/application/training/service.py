"""导出训练数据。只依赖保存的记录，不需要 HTTP、gRPC 和正在执行的运行，命令行可以直接调用。"""
from __future__ import annotations

import asyncio
import json
import time
import zipfile
from collections import Counter
from collections.abc import AsyncIterator, Awaitable, Callable
from dataclasses import dataclass, field
from typing import Any, BinaryIO

from application.ports.repositories import RunRepository
from application.ports.training import Record, TrainingTurnRepository
from application.training.formats import FORMATS, FormatOptions
from application.training.trajectory import MaskText, Unusable, restore, segments

MAX_RUNS = 500
TOO_MANY = f"一次最多导出 {MAX_RUNS} 个任务，请缩小范围"
EXPORTABLE = {"finished": "", "failed": "执行失败", "cancelled": "已取消"}
NOT_RECORDED = "没有保存模型调用过程"

LoadEvents = Callable[[str], Awaitable[list[Record]]]


@dataclass(frozen=True)
class TrainingQuery:
    """run_ids 不为空时只导出这些运行，否则按开始时间选择。owner_id 为 None 时不限用户，只给命令行使用。"""

    format: str
    owner_id: str | None = None
    run_ids: tuple[str, ...] = ()
    since: float | None = None
    until: float | None = None
    include_failed: bool = False
    include_reasoning: bool = False

    def __post_init__(self):
        if self.format not in FORMATS:
            raise ValueError(f"不支持的导出格式：{self.format}")
        if not self.run_ids and self.since is None and self.until is None:
            raise ValueError("没有选择要导出的任务")
        if len(self.run_ids) > MAX_RUNS:
            raise ValueError(TOO_MANY)


@dataclass
class _Row:
    data: Record
    source: Record


@dataclass
class _RunRows:
    """一次运行导出的内容。"""

    rows: list[_Row] = field(default_factory=list)
    skipped: list[Record] = field(default_factory=list)


@dataclass
class ExportSummary:
    format: str
    runs: int = 0  # 有内容可以导出的任务
    rows: int = 0
    tokens: int = 0
    skipped: list[Record] = field(default_factory=list)  # 每个原因有多少项

    def add(self, item: _RunRows, reasons: Counter[str]) -> None:
        self.runs += bool(item.rows)
        self.rows += len(item.rows)
        self.tokens += sum(row.source["tokens"] for row in item.rows)
        reasons.update(entry["reason"] for entry in item.skipped)
        self.skipped = [{"reason": reason, "count": count} for reason, count in reasons.most_common()]


class TrainingExportService:
    def __init__(self, runs: RunRepository, turns: TrainingTurnRepository, events: LoadEvents, mask: MaskText):
        self._runs, self._turns, self._events, self._mask = runs, turns, events, mask

    async def preview(self, query: TrainingQuery) -> ExportSummary:
        """统计能导出多少内容，不生成文件。"""
        summary, reasons = ExportSummary(query.format), Counter()
        async for item in self._read(query):
            summary.add(item, reasons)
        return summary

    async def export(self, query: TrainingQuery, output: BinaryIO) -> ExportSummary:
        """写成 ZIP。train.jsonl 是训练数据，manifest.json 说明每一行的来源和没有导出的内容。"""
        summary, reasons = ExportSummary(query.format), Counter()
        sources: list[Record] = []
        skipped: list[Record] = []
        with zipfile.ZipFile(output, "w", zipfile.ZIP_DEFLATED) as archive:
            with archive.open("train.jsonl", "w", force_zip64=True) as stream:
                async for item in self._read(query):
                    await asyncio.to_thread(self._write, stream, item.rows)
                    for row in item.rows:
                        sources.append({"line": len(sources) + 1, **row.source})
                    skipped += item.skipped
                    summary.add(item, reasons)
            if not summary.rows:
                raise ValueError("没有可以导出的内容：" + ("、".join(reasons) or "没有找到任务"))
            manifest = {"format": query.format, "created_at": time.time(), "include_failed": query.include_failed,
                        "include_reasoning": query.include_reasoning, "runs": summary.runs, "rows": summary.rows,
                        "tokens": summary.tokens, "sources": sources, "skipped": skipped}
            archive.writestr("manifest.json", json.dumps(manifest, ensure_ascii=False, indent=2))
        return summary

    @staticmethod
    def _write(stream: Any, rows: list[_Row]) -> None:
        for row in rows:
            stream.write((json.dumps(row.data, ensure_ascii=False) + "\n").encode(errors="replace"))

    # ── 读取 ─────────────────────────────────────────────────────

    async def _read(self, query: TrainingQuery) -> AsyncIterator[_RunRows]:
        """每次只读取一个运行，不把全部内容放进内存。"""
        run_ids = list(dict.fromkeys(query.run_ids))
        if not run_ids:
            run_ids = await asyncio.to_thread(self._runs.ids_started, query.owner_id, query.since, query.until,
                                              MAX_RUNS + 1)
            if len(run_ids) > MAX_RUNS:
                raise ValueError(TOO_MANY)
        for run_id in run_ids:
            run = await asyncio.to_thread(self._runs.get, run_id)
            reason = self._excluded(query, run)
            if reason:
                yield _RunRows(skipped=[{"run_id": run_id, "reason": reason}])
                continue
            events = await self._events(run_id)
            yield await asyncio.to_thread(self._convert, query, run, events)

    @staticmethod
    def _excluded(query: TrainingQuery, run: Record | None) -> str:
        """返回不能导出的原因，可以导出时为空。"""
        if run is None or query.owner_id not in (None, run["owner_id"]):
            return "任务不存在"
        reason = EXPORTABLE.get(run["status"], "任务还没有结束")
        return "" if run["status"] == "failed" and query.include_failed else reason

    def _convert(self, query: TrainingQuery, run: Record, events: list[Record]) -> _RunRows:
        run_id, result = run["run_id"], _RunRows()
        turns = self._turns.list(run_id)
        if not turns:
            return _RunRows(skipped=[{"run_id": run_id, "reason": NOT_RECORDED}])
        options = FormatOptions(include_reasoning=query.include_reasoning)
        for segment in segments(run, turns, events):
            header = segment.header
            source = {"run_id": run_id, "execution_id": header["execution_id"], "agent_id": header["agent_id"],
                      "agent_name": header["agent_name"], "role": header["role"], "model": header["model"]}
            try:
                if segment.outcome.status == "cancelled" or (
                        segment.outcome.status == "failed" and not query.include_failed):
                    raise Unusable(EXPORTABLE[segment.outcome.status])
                rows = list(FORMATS[query.format].rows(segment, restore(segment, self._mask), options))
                if not rows:
                    raise Unusable("没有可以训练的回复")
            except Unusable as exc:
                result.skipped.append({**source, "reason": str(exc)})
                continue
            result.rows += [_Row(data, {**source, "status": segment.outcome.status, "messages": len(part.messages),
                                        "tokens": part.tokens}) for data, part in rows]
        return result
