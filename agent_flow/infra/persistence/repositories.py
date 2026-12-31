"""业务数据的 MongoDB 实现。"""
from __future__ import annotations

from typing import Any

from pymongo.errors import DuplicateKeyError

from infra.persistence.mongodb import DocumentStore

Record = dict[str, Any]
ACTIVE = {"$in": ["pending", "running"]}


class _Collection:
    collection = ""
    key = ""

    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(self.collection, [(self.key, 1)], unique=True)

    def get(self, identifier: str) -> Record | None:
        return self._store.find_one(self.collection, {self.key: identifier})

    def save(self, record: Record) -> Record:
        """按编号整体更新，创建时间只写一次。"""
        return self._store.upsert(self.collection, {self.key: record[self.key]}, record)

    def delete(self, identifier: str) -> int:
        return self._store.delete_one(self.collection, {self.key: identifier})

    def list(self) -> list[Record]:
        return self._store.find_many(self.collection, sort=[("created_at", 1), (self.key, 1)])


class MongoAgents(_Collection):
    collection, key = "agents", "agent_id"

    def uses_context(self, context_id: str) -> bool:
        return self._store.find_one(self.collection, {"context_id": context_id}) is not None


class MongoContexts(_Collection):
    collection, key = "contexts", "context_id"


class MongoInputFiles(_Collection):
    collection, key = "input_files", "file_id"

    def __init__(self, store: DocumentStore):
        super().__init__(store)
        store.ensure_index(self.collection, [("sha256", 1)])

    def sha_in_use(self, sha256: str) -> bool:
        return self._store.find_one(self.collection, {"sha256": sha256}) is not None


class MongoPermissions(_Collection):
    collection, key = "conversation_permissions", "conversation_id"

    def create(self, conversation_id: str, fields: Record) -> None:
        try:
            self._store.insert_one(self.collection, {"items": [], **fields, "conversation_id": conversation_id})
        except DuplicateKeyError:
            pass  # 已经有记录，保留原来的内容。

    def add(self, conversation_id: str, item: Record) -> None:
        self.create(conversation_id, {})
        self._store.update_operators(self.collection, {"conversation_id": conversation_id, "items.id": {"$ne": item["id"]}},
                                     {"$push": {"items": item}})

    def update(self, conversation_id: str, full_access: bool | None, tools: dict[str, str]) -> None:
        changed = {f"tools.{name}": rule for name, rule in tools.items() if rule}
        if full_access is not None:
            changed["full_access"] = full_access
        removed = {f"tools.{name}": "" for name, rule in tools.items() if not rule}
        operators = {key: value for key, value in (("$set", changed), ("$unset", removed)) if value}
        if operators:
            self.create(conversation_id, {})
            self._store.update_operators(self.collection, {"conversation_id": conversation_id}, operators)

    def remove(self, conversation_id: str, item_id: str) -> None:
        self._store.update_operators(self.collection, {"conversation_id": conversation_id},
                                     {"$pull": {"items": {"id": item_id}}})


class MongoWorkspaces(_Collection):
    collection, key = "workspaces", "workspace_id"

    def __init__(self, store: DocumentStore):
        super().__init__(store)
        store.ensure_index(self.collection, [("owner_id", 1), ("path", 1)], unique=True)

    def find_by_path(self, owner_id: str, path: str) -> Record | None:
        return self._store.find_one(self.collection, {"owner_id": owner_id, "path": path})

    def create(self, record: Record) -> Record:
        try:
            return self._store.insert_one(self.collection, record)
        except DuplicateKeyError:
            existing = self.find_by_path(record["owner_id"], record["path"])
            if existing is None:
                raise
            return existing


class MongoRuns(_Collection):
    collection, key = "runs", "run_id"

    def __init__(self, store: DocumentStore):
        super().__init__(store)
        store.ensure_index(self.collection, [("lead_agent_id", 1)])
        store.ensure_index(self.collection, [("available_agent_ids", 1)])
        store.ensure_index(self.collection, [("owner_id", 1), ("started_at", 1)])

    def create(self, record: Record) -> tuple[Record, bool]:
        try:
            return self._store.insert_one(self.collection, record), True
        except DuplicateKeyError:
            return self.get(record["run_id"]), False

    def update_active(self, run_id: str, changes: Record) -> Record | None:
        return self._store.update_one(self.collection, {"run_id": run_id, "status": ACTIVE}, changes)

    def annotate(self, run_id: str, changes: Record) -> None:
        self._store.update_one(self.collection, {"run_id": run_id}, changes)

    def add_guidance(self, run_id: str, item: Record) -> None:
        self._store.update_operators(self.collection, {"run_id": run_id, "status": ACTIVE}, {"$push": {"guidance": item}})

    def save_context_usage(self, run_id: str, agent_id: str, section: str, payload: Record) -> bool:
        # 编号可能包含点号，转成十六进制后才能作为字段名。
        field = f"context_usage.{agent_id.encode().hex()}.{section}"
        return self._store.update_operators(self.collection, {"run_id": run_id, "status": ACTIVE},
                                            {"$set": {field: payload}}) is not None

    def ids_by_agent(self, agent_id: str) -> list[str]:
        rows = self._store.find_many(self.collection, {"$or": [
            {"lead_agent_id": agent_id}, {"required_agent_ids": agent_id}]}, projection={"run_id": True})
        return [row["run_id"] for row in rows]

    def ids_started(self, owner_id: str | None, since: float | None, until: float | None, limit: int) -> list[str]:
        started = {key: value for key, value in (("$gte", since), ("$lt", until)) if value is not None}
        query = {"started_at": {"$ne": None, **started}, **({} if owner_id is None else {"owner_id": owner_id})}
        rows = self._store.find_many(self.collection, query, sort=[("started_at", 1), ("run_id", 1)], limit=limit,
                                     projection={"run_id": True})
        return [row["run_id"] for row in rows]


class MongoContextLayouts:
    collection = "context_layouts"

    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(self.collection, [("agent_id", 1), ("owner_id", 1)], unique=True)

    def get(self, owner_id: str, agent_id: str) -> Record | None:
        return self._store.find_one(self.collection, {"owner_id": owner_id, "agent_id": agent_id})

    def save(self, owner_id: str, agent_id: str, items: list[Record]) -> None:
        self._store.upsert(self.collection, {"owner_id": owner_id, "agent_id": agent_id}, {"items": items})

    def delete(self, owner_id: str, agent_id: str) -> int:
        return self._store.delete_one(self.collection, {"owner_id": owner_id, "agent_id": agent_id})

    def delete_agent(self, agent_id: str) -> int:
        return self._store.delete_many(self.collection, {"agent_id": agent_id})


class MongoContextSnapshots:
    collection = "context_snapshots"

    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(self.collection, [("run_id", 1), ("agent_id", 1)], unique=True)

    def save(self, record: Record) -> None:
        self._store.replace_one(self.collection, {key: record[key] for key in ("run_id", "agent_id")}, record)

    def get(self, run_id: str, agent_id: str) -> Record | None:
        return self._store.find_one(self.collection, {"run_id": run_id, "agent_id": agent_id})

    def delete_run(self, run_id: str) -> int:
        return self._store.delete_many(self.collection, {"run_id": run_id})


class MongoMemoryPages:
    """记忆管理界面的分页查询。"""

    collection = "long_memory_blocks"

    def __init__(self, store: DocumentStore):
        self._store = store
        store.ensure_index(self.collection, [("user_id", 1), ("updated_at", -1), ("block_id", 1)])

    def page_blocks(self, query: Record, *, page: int, page_size: int) -> tuple[list[Record], int]:
        rows = self._store.find_many(
            self.collection, query, sort=[("updated_at", -1), ("block_id", 1)], skip=(page - 1) * page_size,
            limit=page_size, projection={"_usage_run_ids": False})
        return rows, self._store.count(self.collection, query)
