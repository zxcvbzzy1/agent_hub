"""长期记忆的归档、召回和删除。"""
import time

import pytest

from application.ports.memory import MemoryBlockFilter
from domain.memory.long.models import MemoryScope
from domain.memory.long.policies import RoutingDecision
from domain.memory.long.providers import LongTermMemoryProvider
from domain.memory.long.retrieval import BM25Retriever, effective_status, tokenize
from infra.memory.pages import MongoMemoryPages
from memory_support import stored_blocks, stored_sources, blocks, memory, run_record, think  # noqa: F401


def test_archive_original_question_events_lines_and_idempotency(memory):
    record = run_record(user_question="完整问题" * 200)
    events = [think(eid="e2", agent="a2", created=2), think(), think(), think(rid="other"),
              {**think(eid="ignored"), "name": "agent.tool.reasoning"}]
    source = memory.archive_run(record, events)
    text = memory.files.read(source["file_path"])
    assert record["user_question"] in text and "composed prompt" not in text
    result = blocks(memory, source)
    assert [b["event"]["agent_id"] for b in result if b["section_kind"] == "think"] == ["a1", "a2"]
    for block in result:
        assert block["content"] == "\n".join(text.splitlines()[block["start_line"] - 1:block["end_line"]])
        assert block["token_count_method"] == memory.counter.name
    assert source["file_path"] == "alice/room-a/c1/runs/r1.md"
    assert memory.archive_run(record, events)["source_id"] == source["source_id"]
    memory.reindex_source(source["source_id"])
    assert len(blocks(memory, source)) == len(result)


def test_bm25_user_isolation_cross_room_budget_and_usage(memory):
    memory.archive_run(run_record(), [])
    memory.archive_run(run_record("r2", room="room-b", status="failed"), [])
    memory.archive_run(run_record("r3", user="bob"), [])
    scope = MemoryScope("alice", "new-room", "new-conversation")
    result = memory.recall(scope, "Python 记忆", run_id="next")
    assert {b["run_id"] for b in result} == {"r1", "r2"}
    assert "failed" in LongTermMemoryProvider().get({"long_term_memory": result})[0]
    memory.recall(scope, "Python 记忆", run_id="next")
    assert all(b["usage_count"] == 1 for b in stored_blocks(memory, user_id="alice"))
    assert memory.recall(scope, "unrelatedterm", run_id="x") == []
    assert memory.recall(scope, "Python", run_id="x", token_budget=2) == []
    rendered = "\n\n".join(memory.provider.get({"long_term_memory": result}))
    assert memory.counter.count(rendered) <= 4000
    assert "中文" in tokenize("中文，测试") and "文测" not in tokenize("中文，测试")


def test_bm25_ranks_content_and_recency():
    docs = [{"block_id": "a", "content": "apple banana", "updated_at": 1},
            {"block_id": "b", "content": "apple apple apple", "updated_at": 2},
            {"block_id": "c", "content": "orange", "updated_at": 3}]
    assert [b["block_id"] for b in BM25Retriever().rank("apple", docs)] == ["b", "a"]
    docs[1]["content"] = docs[0]["content"]
    assert [b["block_id"] for b in BM25Retriever().rank("apple", docs)] == ["b", "a"]


def test_update_merge_delete_cascade_and_no_resurrection(memory):
    source = memory.archive_run(run_record(), [think()])
    original, thought = blocks(memory, source)
    before = memory.files.read(source["file_path"])
    updated = memory.update_memory("alice", original["block_id"], content="Python 更新后的记忆", tags=["coding"])
    assert updated["memory_id"] == original["memory_id"] and updated["version"] == 2
    merged = memory.aggregate_memories("alice", [updated["block_id"], thought["block_id"]],
        "Python 聚合记忆", MemoryScope("alice", "target", "c2"))
    assert memory.files.read(source["file_path"]) == before
    assert [b["block_id"] for b in memory.recall(MemoryScope("alice"), "Python", run_id="later")] == [merged["block_id"]]
    memory.delete_sources(message_id="m-r1")
    for s in stored_sources(memory):
        memory.reindex_source(s["source_id"])
    assert memory.recall(MemoryScope("alice"), "Python", run_id="later2") == []
    assert memory.owned_block("alice", merged["block_id"])["status"] == "deleted"
    assert memory.files.read(source["file_path"]) == before


def test_metadata_expiration_router_and_large_lines(memory):
    source = memory.archive_run(run_record(), [])
    block = blocks(memory, source)[0]
    memory.update_memory("alice", block["block_id"], tags=["topic"], expires_at=time.time() - 1)
    memory.reindex_source(source["source_id"])
    assert memory.recall(MemoryScope("alice"), "Python", run_id="q") == []
    with pytest.raises(KeyError):
        memory.update_memory("bob", block["block_id"], content="no")
    source2 = memory.archive_run(run_record("r2"), [])
    memory.expire_memory("alice", blocks(memory, source2)[0]["block_id"])
    assert memory.recall(MemoryScope("alice"), "Python", run_id="q") == []

    class Router:
        def route(self, source, candidate):
            return RoutingDecision(include=candidate["section_kind"] != "think", memory_type="custom", tags=["routed"])

    memory.router = Router()
    memory.chunker.target_tokens = 10
    source3 = memory.archive_run(run_record("r3", user_question="中" * 100), [think(rid="r3")])
    result = blocks(memory, source3)
    assert all(b["memory_type"] == "custom" and b["section_kind"] != "think" for b in result)
    assert any(b["content"] == "中" * 100 for b in result)


def test_index_retry_preserves_original_and_deleted_blocks(memory, monkeypatch):
    original = memory.repository.put_block
    monkeypatch.setattr(memory.repository, "put_block", lambda doc: (_ for _ in ()).throw(RuntimeError("database failed")))
    with pytest.raises(RuntimeError):
        memory.archive_run(run_record(), [])
    source = stored_sources(memory)[0]
    assert source["index_status"] == "failed" and memory.files.read(source["file_path"])
    monkeypatch.setattr(memory.repository, "put_block", original)
    assert memory.reindex_source(source["source_id"])["index_status"] == "ready"
    block = blocks(memory, source)[0]
    memory.delete_memory("alice", block["block_id"])
    memory.reindex_source(source["source_id"])
    assert memory.owned_block("alice", block["block_id"])["status"] == "deleted"


@pytest.mark.parametrize("status", ["active", "deleted", "expired", "unavailable", "superseded"])
def test_list_filter_matches_status_rule(memory, status):
    now, repository = time.time(), memory.repository
    for index in range(7):
        memory.archive_run(run_record(f"r{index}"), [])
    sources = sorted(stored_sources(memory), key=lambda row: row["run_id"])
    ids = [repository.source_blocks(source["source_id"])[0]["block_id"] for source in sources]
    repository.update_block(ids[1], {"status": "deleted"})
    repository.update_block(ids[2], {"expires_at": now - 1})
    repository.update_block(ids[3], {"batch_id": "unfinished"})
    repository.update_block(ids[4], {"status": "superseded"})
    repository.update_source(sources[5]["source_id"], {"deleted_at": now})
    repository.update_block(ids[6], {"evidence_source_ids": [sources[6]["source_id"], sources[5]["source_id"]]})
    by_id = {source["source_id"]: source for source in repository.user_sources("alice")}
    expected = {row["block_id"] for row in stored_blocks(memory)
                if effective_status(row, by_id[row["source_id"]], now, sources=by_id, completed_batches=set()) == status}
    rows, total = MongoMemoryPages(repository.store).page_blocks(MemoryBlockFilter(
        user_id="alice", status=status, text="", conversation_id="", sources=by_id, completed_batches=set(), now=now),
        page=1, page_size=100)
    assert {row["block_id"] for row in rows} == expected != set()
    assert total == len(rows)
