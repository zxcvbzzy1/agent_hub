from __future__ import annotations

import copy
import hashlib
import time
from collections.abc import Iterator
from typing import Any
from urllib.parse import urlsplit

from pymongo import MongoClient, ReturnDocument, UpdateOne
from pymongo.errors import BulkWriteError, PyMongoError


class DocumentStore:
    """MongoDB persistence. Connection failures never fall back to volatile storage."""

    def __init__(self, mongo_url: str, db_name: str) -> None:
        self._client = MongoClient(mongo_url, serverSelectionTimeoutMS=2000)
        try:
            self._client.admin.command("ping")
        except (PyMongoError, OSError):
            self._client.close()
            raise RuntimeError("MongoDB 不可用，请启动数据库并检查连接配置") from None
        self._db = self._client[db_name]
        # Credential rotation must not strand a pending archive queue. Scope by
        # deployment endpoints and database, never username/password or auth options.
        endpoint = urlsplit(mongo_url)
        identity = f"{endpoint.scheme}://{endpoint.netloc.rsplit('@', 1)[-1].lower()}/{db_name}"
        self.event_namespace = hashlib.sha256(identity.encode()).hexdigest()[:24]

    def ping(self) -> None:
        self._client.admin.command("ping")

    def close(self) -> None:
        self._client.close()

    def insert_one(self, collection: str, document: dict[str, Any]) -> dict[str, Any]:
        doc = self._stamp(copy.deepcopy(document), create=True)
        self._db[collection].insert_one(copy.deepcopy(doc))
        return doc

    def find_one(self, collection: str, query: dict[str, Any]) -> dict[str, Any] | None:
        return self._db[collection].find_one(query, {"_id": False})

    def find_many(
        self, collection: str, query: dict[str, Any] | None = None,
        sort: list[tuple[str, int]] | None = None, limit: int | None = None,
        projection: dict[str, Any] | None = None,
        skip: int = 0,
    ) -> list[dict[str, Any]]:
        cursor = self._db[collection].find(query or {}, {**(projection or {}), "_id": False})
        if sort:
            cursor = cursor.sort(sort)
        if skip:
            cursor = cursor.skip(skip)
        if limit:
            cursor = cursor.limit(limit)
        return list(cursor)

    def scan(self, collection: str) -> Iterator[dict[str, Any]]:
        """逐条读取整个集合，不一次放进内存。"""
        yield from self._db[collection].find({}, {"_id": False})

    def count(self, collection: str, query: dict[str, Any]) -> int:
        return self._db[collection].count_documents(query)

    def upsert_events(self, collection: str, events: list[dict]) -> set[str]:
        """Return only positively acknowledged IDs; unknown outcomes are retried."""
        if not events:
            return set()
        operations = [UpdateOne({'event_id': e['event_id']}, {'$setOnInsert': copy.deepcopy(e)}, upsert=True)
                      for e in events]
        try:
            result = self._db[collection].bulk_write(operations, ordered=False)
            return {e['event_id'] for e in events} if result.acknowledged else set()
        except BulkWriteError as exc:
            if exc.details.get('writeConcernErrors'):
                return set()
            failed = {item['index'] for item in exc.details.get('writeErrors', [])}
            return {e['event_id'] for i, e in enumerate(events) if i not in failed}

    def insert_many(self, collection: str, documents: list[dict[str, Any]]) -> None:
        """批量写入，不返回内容，也不补充时间。"""
        if documents:
            self._db[collection].insert_many([dict(document) for document in documents], ordered=False)

    def set_many(self, collection: str, items: list[tuple[dict[str, Any], dict[str, Any]]]) -> None:
        """一次更新多条记录，每项是查询条件和要修改的字段。不会新建记录。"""
        if items:
            self._db[collection].bulk_write([UpdateOne(query, {"$set": changes}) for query, changes in items],
                                            ordered=False)

    def ensure_index(self, collection: str, keys: list[tuple[str, int]], **kwargs: Any) -> None:
        # Unique indexes enforce business invariants: failure must not be hidden.
        self._db[collection].create_index(keys, **kwargs)

    def update_one(
        self, collection: str, query: dict[str, Any], updates: dict[str, Any],
        upsert: bool = False,
    ) -> dict[str, Any] | None:
        return self._db[collection].find_one_and_update(
            query, {"$set": self._stamp(copy.deepcopy(updates), create=False)},
            upsert=upsert, return_document=ReturnDocument.AFTER, projection={"_id": False},
        )

    def upsert(self, collection: str, query: dict[str, Any], document: dict[str, Any]) -> dict[str, Any]:
        now = time.time()
        fields = {key: value for key, value in copy.deepcopy(document).items() if key not in {"created_at", "updated_at"}}
        return self._db[collection].find_one_and_update(
            query, {"$set": {**fields, "updated_at": now}, "$setOnInsert": {"created_at": now}},
            upsert=True, return_document=ReturnDocument.AFTER, projection={"_id": False})

    def replace_one(self, collection: str, query: dict[str, Any], document: dict[str, Any]) -> None:
        """整体替换，没有时新建。不返回内容，适合较大的文档。"""
        self._db[collection].replace_one(query, self._stamp(dict(document), create=False), upsert=True)

    def delete_one(self, collection: str, query: dict[str, Any]) -> int:
        return int(self._db[collection].delete_one(query).deleted_count)

    def update_operators(self, collection: str, query: dict[str, Any],
                         operators: dict[str, Any], *, upsert: bool = False) -> dict[str, Any] | None:
        """Atomic operator update for insert-only records and usage counters."""
        return self._db[collection].find_one_and_update(
            query, copy.deepcopy(operators), upsert=upsert,
            return_document=ReturnDocument.AFTER, projection={"_id": False},
        )

    def delete_many(self, collection: str, query: dict[str, Any]) -> int:
        return int(self._db[collection].delete_many(query).deleted_count)

    def _stamp(self, document: dict[str, Any], create: bool) -> dict[str, Any]:
        now = time.time()
        if create:
            document.setdefault("created_at", now)
        document["updated_at"] = now
        return document
