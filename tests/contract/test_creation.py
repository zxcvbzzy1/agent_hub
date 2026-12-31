"""内置助手提出创建智能体的方案，可以同时新建会话，用户确认后由 im_server 创建。"""
from concurrent.futures import ThreadPoolExecutor

import pytest
from client import API, script, wait_until

ASSISTANT = "agenthub_assistant"
BUILTIN = {ASSISTANT, "default_executor", "default_planner"}
AGENT = {"name": "周报助手", "description": "整理周报", "role_prompt": "按固定格式输出", "tool_names": ["file"], "tags": ["写作"]}
CONVERSATION = {"title": "周报模板", "message": "[[echo]] 给我一个模板"}


@pytest.fixture
def chat(user) -> str:
    return user.create_conversation(ASSISTANT)


def propose(user, chat: str, **changes) -> tuple[str, dict]:
    _, run_id = user.ask(chat, script(("create_agent", {**AGENT, "conversation": CONVERSATION, **changes})))
    return run_id, user.creation_card(chat)


def created_agents(user) -> list[dict]:
    return [item for item in user.agents() if item["agent_id"] not in BUILTIN]


def test_nothing_is_created_before_the_user_confirms(user, chat):
    run_id, card = propose(user, chat)
    assert (card["status"], card["agent_id"], card["run_id"]) == ("pending", ASSISTANT, run_id)
    assert card["proposal"]["agent"]["name"] == "周报助手"
    assert user.wait_question(run_id)["kind"] == "creation"
    assert created_agents(user) == [] and len(user.conversations()) == 1
    user.cancel_run(run_id)


def test_confirm_uses_the_edited_content(user, chat):
    run_id, card = propose(user, chat)
    plan = card["proposal"]
    plan["agent"]["name"], plan["conversation"]["title"] = "改过的名称", "改过的标题"
    item = user.ok(user.create_plan(card, plan))["item"]
    assert item["status"] == "created"
    [agent] = created_agents(user)
    assert (agent["agent_id"], agent["name"]) == (item["result"]["agent"]["agent_id"], "改过的名称")
    assert "file" in agent["tool_names"] and "create_agent" not in agent["tool_names"]
    opened = item["result"]["conversation"]
    saved = user.ok(user.http.get(f"{API}/conversations/{opened['conversation_id']}"))["item"]
    assert (saved["title"], saved["lead_agent_id"], saved["origin_conversation_id"]) == ("改过的标题", agent["agent_id"], chat)
    assert user.answer_of(opened["conversation_id"], opened["run_id"]) == "契约回复：echo"
    [first] = [m for m in user.messages(opened["conversation_id"])["items"] if m["sender_type"] == "user"]
    assert first["metadata"]["source"] == "lead_agent"
    assert user.answer_of(chat, run_id) == "契约回复：tool"
    assert user.creation_card(chat)["status"] == "created"


def test_result_returns_to_the_origin(user, chat):
    _, card = propose(user, chat)
    opened = user.ok(user.create_plan(card, card["proposal"]))["item"]["result"]["conversation"]
    [result] = user.wait_results(chat, 1)
    assert result["metadata"]["result"]["conversation_id"] == opened["conversation_id"]
    assert "契约回复：echo" in result["content_parts"][0]["text"]
    wait_until(lambda: user.wait_results(chat, 1)[0]["status"] in {"finished", "delivered"}, "主智能体处理结果")
    assert [item["status"] for item in user.dispatch_cards(chat)] == ["finished"]


def test_full_access_creates_without_asking(user, chat):
    user.ok(user.update_permissions(chat, full_access=True))
    run_id, _ = propose(user, chat)
    assert user.answer_of(chat, run_id) == "契约回复：tool"
    card = user.creation_card(chat)
    assert card["status"] == "created", card["error"]
    assert [agent["name"] for agent in created_agents(user)] == ["周报助手"]
    [result] = user.wait_results(chat, 1)
    assert result["metadata"]["result"]["conversation_id"] == card["result"]["conversation"]["conversation_id"]


def test_only_the_agent_can_be_kept(user, chat):
    _, card = propose(user, chat)
    item = user.ok(user.create_plan(card, {**card["proposal"], "conversation": None}))["item"]
    assert item["result"]["agent"] and item["result"]["conversation"] is None
    assert len(user.conversations()) == 1


def test_reject_creates_nothing_and_the_run_continues(user, chat):
    run_id, card = propose(user, chat)
    user.ok(user.resolve(card, False, "先不建"))
    assert user.answer_of(chat, run_id) == "契约回复：tool"
    card = user.creation_card(chat)
    assert (card["status"], card["reason"]) == ("rejected", "先不建")
    assert created_agents(user) == []
    assert user.create_plan(card, card["proposal"]).status_code in {400, 404, 409}


def test_repeated_confirm_creates_once(user, chat):
    _, card = propose(user, chat)
    with ThreadPoolExecutor(4) as pool:
        list(pool.map(lambda _: user.create_plan(card, card["proposal"]), range(4)))
    user.ok(user.create_plan(card, card["proposal"]))
    assert len(created_agents(user)) == 1 and len(user.conversations()) == 2


def test_failed_creation_can_be_retried(user, chat):
    _, card = propose(user, chat)
    wrong = {**card["proposal"], "conversation": {**card["proposal"]["conversation"], "member_agent_ids": ["missing"]}}
    assert user.create_plan(card, wrong).status_code == 404
    failed = user.creation_card(chat)
    # 智能体已经创建，会话没有。重试时不会再建一个智能体
    assert failed["status"] == "pending" and failed["error"].startswith("创建会话失败")
    assert failed["result"]["agent"] and failed["result"]["conversation"] is None
    assert user.ok(user.create_plan(card, card["proposal"]))["item"]["status"] == "created"
    assert len(created_agents(user)) == 1 and len(user.conversations()) == 2


def test_confirm_must_match_the_proposal(user, other, chat):
    run_id, card = propose(user, chat)
    assert user.create_plan(card, {"agent": None, "conversation": card["proposal"]["conversation"]}).status_code == 400
    assert user.create_plan(card, {"agent": {**card["proposal"]["agent"], "name": " "}, "conversation": None}).status_code == 400
    assert other.create_plan(card, card["proposal"]).status_code == 404
    # 不能绕过创建流程直接同意
    assert user.resolve(card, True).status_code == 400
    assert created_agents(user) == []
    user.cancel_run(run_id)


def test_cancelled_run_closes_the_card(user, chat):
    run_id, card = propose(user, chat)
    user.cancel_run(run_id)
    wait_until(lambda: user.creation_card(chat)["status"] == "rejected", "方案已关闭")
    assert not user.create_plan(card, card["proposal"]).is_success
    assert created_agents(user) == []


def test_default_executor_cannot_create(user):
    chat = user.create_conversation("default_executor")
    _, run_id = user.ask(chat, script(("create_agent", {**AGENT})))
    assert user.answer_of(chat, run_id) != "契约回复：tool"
    assert created_agents(user) == []


@pytest.mark.parametrize("name, arguments", [
    ("bash", {"command": "rm -rf ./missing"}),
    ("file", {"operation": "write", "write": {"path": "/tmp/contract-outside.txt", "content": "x"}}),
    ("deploy", {"kind": "static", "title": "网页", "files": {"index.html": "<p>hi</p>"}}),
])
def test_assistant_asks_before_risky_operations(user, chat, name, arguments):
    _, run_id = user.ask(chat, script((name, arguments)))
    item = user.wait_question(run_id)
    assert (item["kind"], item["tool_name"], item["arguments"]) == ("approval", name, arguments)
    assert item["review_reason"]
    user.ok(user.resolve(item, False, "不允许"))
    assert user.answer_of(chat, run_id) == "契约回复：tool"


def test_assistant_works_inside_the_workspace_without_asking(user, chat):
    write = ("file", {"operation": "write", "write": {"path": "a.txt", "content": "内容"}})
    run_id = user.run_tools(chat, write, ("bash", {"command": "cat a.txt"}))
    assert "内容" in str(user.run_events(run_id))


def test_assistant_cannot_be_changed(user):
    path = f"{API}/agents/{ASSISTANT}"
    assert user.http.patch(path, json={"name": "x"}).status_code in {400, 404, 409}
    assert user.http.patch(f"{path}/tool-config", json={"bash": {"auto_confirm": "approve"}}).status_code in {400, 404, 409}
    assert user.http.delete(path).status_code in {400, 404, 409}
