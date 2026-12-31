"""模型调用完整过程的 MongoDB 实现。消息和工具定义压缩后保存，其余字段可以直接查询。"""
from __future__ import annotations

import json
import zlib

from application.ports.training import Record
from infra.persistence.mongodb import DocumentStore

_CONTENT = ("messages", "tools", "reply")


class MongoTrainingTurns:
    collection = "training_turns"

    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(self.collection, [("run_id", 1), ("segment_id", 1), ("turn", 1)], unique=True)

    def add(self, record: Record) -> None:
        text = json.dumps({key: record[key] for key in _CONTENT}, ensure_ascii=False, separators=(",", ":"))
        header = {key: value for key, value in record.items() if key not in _CONTENT}
        self._store.insert_one(self.collection, {**header, "content": zlib.compress(text.encode(errors="replace"))})

    def list(self, run_id: str) -> list[Record]:
        rows = self._store.find_many(self.collection, {"run_id": run_id}, sort=[("segment_id", 1), ("turn", 1)])
        return [{**row, **json.loads(zlib.decompress(row["content"])), "content": None} for row in rows]

    def delete_run(self, run_id: str) -> int:
        return self._store.delete_many(self.collection, {"run_id": run_id})
