"""会话设置、工作目录、智能体、技能和长期记忆。"""
import json

import pytest
from client import API, script, wait_until


def import_directory(user, chat, files: dict[str, bytes], paths: list[str] | None = None):
    form = [("manifest", (None, json.dumps({"paths": paths or list(files)})))]
    form += [("files", (path, content, "text/plain")) for path, content in files.items()]
    return user.http.post(f"{API}/conversations/{chat}/workspace/import", files=form)


# ── 会话 ─────────────────────────────────────────────────────────


def test_conversation_list_shows_the_latest_message(user, chat):
    user.send(chat, "第一条")
    last = user.send(chat, "第二条")
    [item] = user.ok(user.http.get(f"{API}/conversations"))["items"]
    assert (item["conversation_id"], item["message_count"]) == (chat, 2)
    assert item["last_message"]["message_id"] == last["message_id"]
    [activity] = user.ok(user.http.get(f"{API}/activity"))["items"]
    assert activity["message_count"] == 2


def test_update_and_copy_settings(user, other, agent):
    member = user.create_agent()
    chat = user.create_conversation(agent, mode="plan", member_agent_ids=[member])
    user.add_favorite(chat, "收藏内容")
    changed = user.ok(user.http.patch(f"{API}/conversations/{chat}", json={"title": "新标题", "pinned": True}))["item"]
    assert (changed["title"], changed["pinned"]) == ("新标题", True)
    copied = user.create_conversation(copy_from=chat)
    item = user.ok(user.http.get(f"{API}/conversations/{copied}"))["item"]
    assert (item["mode"], item["lead_agent_id"], item["member_agent_ids"]) == ("plan", agent, [member])
    favorites = user.ok(user.http.get(f"{API}/favorites", params={"conversation_id": copied}))["items"]
    assert [f["content"] for f in favorites] == ["收藏内容"]
    assert other.http.patch(f"{API}/conversations/{chat}", json={"title": "x"}).status_code == 404
    assert other.http.post(f"{API}/conversations", json={"copy_from": chat}).status_code == 404
    assert user.http.patch(f"{API}/conversations/{chat}", json={"mode": "unknown"}).status_code == 400


def test_memory_is_written_only_when_enabled(user, chat):
    def enabled(conversation_id):
        return user.ok(user.http.get(f"{API}/conversations/{conversation_id}"))["item"]["memory_write_enabled"]
    assert not enabled(chat)
    user.ok(user.http.patch(f"{API}/conversations/{chat}", json={"memory_write_enabled": True}))
    assert enabled(chat) and enabled(user.create_conversation(copy_from=chat))


def test_delete_conversation_removes_everything(user, chat):
    record = user.upload("a.txt", b"a")
    _, run_id = user.ask(chat, "[[slow]]", [record["file_id"]])
    favorite = user.add_favorite(chat, "收藏")
    user.ok(user.http.delete(f"{API}/conversations/{chat}"))
    for path in (f"/conversations/{chat}", f"/tasks/{run_id}", f"/runs/{run_id}/events"):
        assert user.http.get(API + path).status_code == 404
    assert user.http.delete(f"{API}/favorites/{favorite['favorite_id']}").status_code == 404
    # 文件属于用户，不随会话删除
    assert user.download(record["file_id"]).content == b"a"


def test_favorite_can_be_edited_and_disabled(user, other, chat):
    message = user.send(chat, "值得收藏")
    item = user.ok(user.http.post(f"{API}/messages/{message['message_id']}/favorite", json={"title": "标题"}))["item"]
    assert (item["title"], item["content"], item["enabled"]) == ("标题", "值得收藏", True)
    path = f"{API}/favorites/{item['favorite_id']}"
    assert not user.ok(user.http.patch(path, json={"enabled": False}))["item"]["enabled"]
    assert user.http.patch(path, json={"content": " "}).status_code == 400
    assert other.http.patch(path, json={"title": "x"}).status_code == 404
    user.ok(user.http.delete(path))


def test_message_actions(user, other, chat):
    message = user.send(chat, "内容")["message_id"]
    path = f"{API}/messages/{message}/actions"
    assert user.ok(user.http.post(path, json={"action_type": "copy"}))["item"]["message_id"] == message
    assert user.http.post(path, json={"action_type": "unknown"}).status_code == 400
    assert other.http.post(path, json={"action_type": "copy"}).status_code == 404


# ── 工作目录 ──────────────────────────────────────────────────────


def test_import_directory_is_used_by_the_agent(user):
    chat = user.create_conversation(user.create_agent("file"))
    assert import_directory(user, chat, {"src/a.txt": "导入的内容".encode(), "b.txt": b"b"}).status_code == 200
    run_id = user.run_tools(chat, ("file", {"operation": "read", "read": {"path": "src/a.txt"}}))
    assert "导入的内容" in str(user.run_events(run_id))


def test_import_many_files(user, chat):
    assert import_directory(user, chat, {f"d/{i}.txt": b"x" for i in range(1200)}).status_code == 200


@pytest.mark.parametrize("path", ["../a.txt", "/etc/a.txt", "a/../../b.txt", "a\\b.txt", ""])
def test_import_rejects_unsafe_paths(user, chat, path):
    assert import_directory(user, chat, {"a.txt": b"x"}, [path]).status_code == 400


def test_import_needs_ownership(user, other, chat):
    assert import_directory(other, chat, {"a.txt": b"x"}).status_code == 404


def test_existing_directory_must_be_allowed(user, chat):
    response = user.http.patch(f"{API}/conversations/{chat}", json={"workspace_path": "/etc"})
    assert response.status_code == 400 and response.json()["detail"]


# ── 智能体和工具 ──────────────────────────────────────────────────


def test_only_the_creator_can_change_an_agent(user, other, agent):
    path = f"{API}/agents/{agent}"
    assert agent not in [item["agent_id"] for item in other.ok(other.http.get(f"{API}/agents"))["items"]]
    assert other.http.patch(path, json={"name": "x"}).status_code == 404
    assert other.http.delete(path).status_code == 404
    assert user.ok(user.http.patch(path, json={"name": "新名称"}))["item"]["name"] == "新名称"
    assert user.http.delete(f"{API}/agents/default_executor").status_code in {400, 404, 409}


def test_deleting_an_agent_keeps_the_conversation(user, chat, agent):
    user.send(chat, "保留")
    user.ok(user.http.delete(f"{API}/agents/{agent}"))
    assert user.ok(user.http.get(f"{API}/conversations/{chat}"))["item"]["lead_agent_id"] == ""
    _, run_id = user.ask(chat, "[[echo]]")
    assert user.answer_of(chat, run_id) == "契约回复：echo"


def test_tool_catalog_and_per_agent_config(user, other, agent):
    tools = {item["name"]: item for item in user.ok(user.http.get(f"{API}/tools"))["items"]}
    assert tools["bash"]["input_schema"]["properties"]
    path = f"{API}/agents/{agent}/tool-config"
    saved = user.ok(user.http.patch(path, json={"bash": {"danger_policy": "confirm"}}))["item"]
    assert saved["bash"]["danger_policy"] == "confirm"
    assert user.ok(user.http.get(path))["item"]["bash"]["danger_policy"] == "confirm"
    assert user.http.patch(path, json={"bash": {"danger_policy": "unknown"}}).status_code == 400
    assert other.http.patch(path, json={"bash": {"danger_policy": "confirm"}}).status_code == 404


def test_dangerous_command_waits_for_approval(user, other, chat, agent):
    config = {"bash": {"danger_policy": "confirm", "auto_confirm": "ask"}}
    user.ok(user.http.patch(f"{API}/agents/{agent}/tool-config", json=config))
    _, run_id = user.ask(chat, script(("bash", {"command": "rm -rf contract-dir"})))
    [item] = wait_until(lambda: user.questions(run_id), "待审批的命令")
    path = f"{API}/runs/{run_id}/confirmations/{item['confirmation_id']}"
    assert user.task(run_id)["agents"][0]["pending_confirmation_ids"] == [item["confirmation_id"]]
    assert other.http.post(path, json={"approved": True}).status_code == 404
    user.ok(user.http.post(path, json={"approved": False, "reason": "不允许"}))
    user.answer_of(chat, run_id)
    assert user.task(run_id)["agents"][0]["pending_confirmation_ids"] in ([], None)


def test_context_usage(user, chat, agent):
    _, run_id = user.ask(chat, "[[echo]]")
    user.answer_of(chat, run_id)
    items = user.ok(user.http.get(f"{API}/runs/{run_id}/context-usage"))["items"]
    assert [item["agent_id"] for item in items] == [agent]


def test_context_content(user, other, chat, agent):
    user.add_favorite(chat, "MEMO-pinned")
    run_id = user.run_tools(chat, ("bash", {"command": "echo MEMO-tool"}))
    path = f"{API}/runs/{run_id}/context"
    item = user.ok(user.http.get(path, params={"agent_id": agent}))["item"]
    texts = {section["name"]: str(section["items"]) for section in item["sections"]}
    assert "MEMO-pinned" in texts["pinned_context"] and "MEMO-tool" in texts["tool_output"]
    assert user.ok(user.http.get(path, params={"agent_id": "missing"}))["item"] is None
    assert other.http.get(path, params={"agent_id": agent}).status_code == 404


def test_context_layout(user, other):
    """内置智能体也可以设置，只影响自己。"""
    path = f"{API}/agents/default_executor/context-layout"
    before = user.ok(user.http.get(path))["item"]
    assert not before["customized"]
    items = [{"provider_id": item["provider_id"], "enabled": item["provider_id"] != "pinned_context"}
             for item in reversed(before["items"])]
    saved = user.ok(user.http.put(path, json={"items": items}))["item"]
    assert [item["provider_id"] for item in saved["items"]] == [item["provider_id"] for item in items]
    assert not other.ok(other.http.get(path))["item"]["customized"]
    chat = user.create_conversation()
    user.add_favorite(chat, "MEMO-pinned")
    _, run_id = user.ask(chat, "[[recall]]")
    assert "MEMO-pinned" not in user.answer_of(chat, run_id)
    closed = [{"provider_id": "user_prompt", "enabled": False}]
    assert user.http.put(path, json={"items": closed}).status_code == 400
    assert user.ok(user.http.delete(path))["item"] == before


# ── 技能 ─────────────────────────────────────────────────────────


def test_skill_lifecycle(user, other):
    body = {"name": f"契约技能 {user.name}", "description": "说明", "content": "步骤", "tags": ["测试"]}
    skill = user.ok(user.http.post(f"{API}/skills", json=body))["item"]
    path = f"{API}/skills/{skill['id']}"
    assert other.ok(other.http.get(path))["item"]["content"].strip() == "步骤"
    assert other.http.put(path, json=body).status_code in {400, 404}
    assert other.http.delete(path).status_code in {400, 404}
    copied = other.ok(other.http.post(f"{path}/copy"))["item"]
    assert copied["owner_id"] == other.id and copied["id"] != skill["id"]
    changed = user.ok(user.http.put(path, json={**body, "content": "新步骤"}))["item"]
    assert changed["content"].strip() == "新步骤"
    user.ok(user.http.delete(path))
    other.ok(other.http.delete(f"{API}/skills/{copied['id']}"))
    assert user.http.get(path).status_code == 404


# ── 长期记忆 ──────────────────────────────────────────────────────


def test_memory_pages(user):
    blocks = user.ok(user.http.get(f"{API}/memory/blocks"))
    assert (blocks["items"], blocks["total"], blocks["page"]) == ([], 0, 1)
    for path in ("document", "conversations", "settings", "processing-settings", "batches"):
        user.ok(user.http.get(f"{API}/memory/{path}"))
    assert user.http.get(f"{API}/memory/blocks/missing").status_code == 404
    assert user.http.get(f"{API}/memory/blocks", params={"status": "unknown"}).status_code == 422


def test_memory_settings(user, other):
    path = f"{API}/memory/settings"
    body = {"limit": 8, "token_budget": 2000, "k1": 1.2, "b": 0.5}
    user.ok(user.http.put(path, json=body))
    assert user.ok(user.http.get(path))["item"] == body
    assert other.ok(other.http.get(path))["item"]["limit"] != 8
    assert user.http.put(path, json={**body, "limit": 0}).status_code == 400
    assert user.http.put(path, json={**body, "unknown": 1}).status_code == 400
    recall = user.ok(user.http.post(f"{API}/memory/recall-test", json={"query": "问题"}))
    assert recall["item"]["selected"] == [] if "item" in recall else recall["selected"] == []
