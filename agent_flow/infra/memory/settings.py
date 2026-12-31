"""One per-user document for retrieval and generation preferences."""
import time

from pymongo.errors import DuplicateKeyError

SETTINGS = "long_memory_settings"


class MongoMemorySettings:
    def __init__(self, store, *, ensure_indexes=True):
        self.store = store
        if ensure_indexes:
            store.ensure_index(SETTINGS, [("user_id", 1)], unique=True)

    def _ensure_user(self, user_id):
        try:
            self.store.update_operators(SETTINGS, {"user_id": user_id},
                {"$setOnInsert": {"user_id": user_id}}, upsert=True)
        except DuplicateKeyError:
            # Concurrent first saves must update separate sections of the same row.
            pass

    def get(self, user_id):
        return self.store.find_one(SETTINGS, {"user_id": user_id}) or {}

    def retrieval(self, user_id):
        return self.get(user_id).get("retrieval")

    def processing(self, user_id):
        return self.get(user_id).get("processing")

    def save_retrieval(self, user_id, config):
        self._ensure_user(user_id)
        return self.store.update_operators(SETTINGS, {"user_id": user_id},
            {"$set": {"retrieval": config, "updated_at": time.time()}})

    def save_processing(self, user_id, snapshot):
        self._ensure_user(user_id)
        return self.store.update_one(SETTINGS, {"user_id": user_id}, {"processing": snapshot})
