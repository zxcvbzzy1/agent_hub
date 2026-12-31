"""主智能体派发子会话：独立执行、结果送回、继续追问、权限和工作目录，以及用户停止和删除。"""
import json

import pytest
from client import API, script, wait_until

TASK = {"title": "查资料", "message": "[[echo]] 查一下"}


@pytest.fixture
def chat(user) -> str:
    return user.create_conversation("default_executor")


def create(**changes) -> tuple[str, dict]:
    return "create_conversation", {**TASK, **changes}


def dispatch(user, chat: str, *calls: tuple[str, dict]) -> tuple[str, list[dict]]:
    """让主智能体派发子会话，等它结束这一轮，返回 run_id 和卡片。"""
    _, run_id = user.ask(chat, script(*(calls or [create()])))
    user.answer_of(chat, run_id)
    return run_id, user.dispatch_cards(chat)


def handled(user, chat: str, count: int) -> None:
    """等主智能体处理完送回的结果，可能在当前任务里读到，也可能单独成为一轮。"""
    wait_until(lambda: all(m["status"] in {"finished", "delivered"} for m in user.wait_results(chat, count)), "主智能体处理结果")


def tool_results(user, run_id: str) -> list[str]:
    return [str(event["payload"].get("respond") or event["payload"].get("reason")) for event in user.run_events(run_id)
            if event["name"] in {"tool.succeeded", "tool.failed"}]


def test_children_run_in_parallel_and_report_back(user, chat):
    run_id, cards = dispatch(user, chat, create(title="甲"), create(title="乙"))
    assert [card["title"] for card in cards] == ["甲", "乙"]
    assert user.questions(run_id) == [], "派发不需要用户确认"
    results = user.wait_results(chat, 2)
    assert {item["metadata"]["result"]["title"] for item in results} == {"甲", "乙"}
    assert all("契约回复：echo" in item["content_parts"][0]["text"] for item in results)
    # 每个结果都由主智能体接着处理。
    handled(user, chat, 2)
    wait_until(lambda: {card["status"] for card in user.dispatch_cards(chat)} == {"finished"}, "卡片显示完成")

    child = cards[0]["conversation_id"]
    saved = user.ok(user.http.get(f"{API}/conversations/{child}"))["item"]
    assert (saved["dispatched"], saved["origin_conversation_id"], saved["lead_agent_id"]) == (True, chat, "default_executor")
    first = user.messages(child)["items"][0]
    assert first["metadata"]["source"] == "lead_agent"


def test_result_is_read_during_the_run(user, chat):
    run_id, _ = dispatch(user, chat, create(), ("bash", {"command": "sleep 3"}))
    [result] = user.wait_results(chat, 1)
    assert (result["status"], result["run_id"]) == ("delivered", run_id), "主智能体在同一个任务里读到"


def test_message_to_a_running_child_is_queued(user, chat):
    _, [card] = dispatch(user, chat, create(message=script(("bash", {"command": "sleep 3"}))))
    child = card["conversation_id"]
    run_id, _ = dispatch(user, chat, ("send_conversation_message", {"conversation_id": child, "message": "[[recall]] MEMO-more"}))
    assert "会在下一步之前读到" in tool_results(user, run_id)[0]
    [result] = user.wait_results(chat, 1)
    assert "MEMO-more" in result["content_parts"][0]["text"]
    assert [m["status"] for m in user.messages(child)["items"][:2]] == ["finished", "delivered"]


def test_continue_and_read_the_child(user, chat):
    _, [card] = dispatch(user, chat)
    user.wait_results(chat, 1)
    child = card["conversation_id"]
    run_id, _ = dispatch(user, chat, ("send_conversation_message", {"conversation_id": child, "message": "[[echo]] 再补充"}))
    assert "消息已发出" in tool_results(user, run_id)[0]
    user.wait_results(chat, 2)
    run_id, _ = dispatch(user, chat, ("read_conversation", {"conversation_id": child, "count": 4}))
    content = json.loads(tool_results(user, run_id)[0])
    assert content["status"] == "idle"
    assert [item["from"].split()[0] for item in content["messages"]] == ["主智能体", "智能体"] * 2


def test_user_can_talk_in_the_child(user, chat):
    _, [card] = dispatch(user, chat)
    user.wait_results(chat, 1)
    _, run_id = user.ask(card["conversation_id"], "[[recall]] MEMO-child")
    assert "MEMO-child" in user.answer_of(card["conversation_id"], run_id)
    wait_until(lambda: user.dispatch_cards(chat)[0]["run_id"] == run_id, "卡片显示用户发起的任务")
    assert len(user.wait_results(chat, 1)) == 1, "用户自己发起的任务不送回结果"


def test_child_shares_the_directory_but_cannot_dispatch(user, chat):
    write = ("file", {"operation": "write", "write": {"path": "note.txt", "content": "共享的内容"}})
    read = script(("bash", {"command": "cat note.txt"}), create(title="孙会话"))
    _, [card] = dispatch(user, chat, write, create(message=read))
    user.wait_results(chat, 1)
    assert "共享的内容" in str(user.run_events(user.dispatch_cards(chat)[0]["run_id"]))
    assert not [item for item in user.conversations() if item["origin_conversation_id"] == card["conversation_id"]]


def test_waiting_child_can_be_stopped(user, chat):
    dispatch(user, chat, create(message="[[ask]]"))
    card = wait_until(lambda: next((c for c in user.dispatch_cards(chat) if c["status"] == "waiting"), None), "卡片显示等你处理")
    user.ok(user.cancel_run(card["run_id"]))
    wait_until(lambda: user.dispatch_cards(chat)[0]["status"] == "cancelled", "卡片显示已停止")
    assert user.wait_results(chat, 0) == []


def test_only_own_children_can_be_used(user, other, chat):
    outside = user.create_conversation(title="别的会话")
    foreign = other.create_conversation(title="别人的会话")
    calls = [("read_conversation", {"conversation_id": item}) for item in (outside, foreign)]
    run_id, _ = dispatch(user, chat, *calls, create(lead_agent_id="missing"))
    results = tool_results(user, run_id)
    assert all("没有这个子会话" in text for text in results[:2]) and "智能体不存在" in results[2]


def test_deleting_the_origin_keeps_the_child(user, chat):
    write = ("file", {"operation": "write", "write": {"path": "note.txt", "content": "共享的内容"}})
    _, [card] = dispatch(user, chat, write, create())
    child = card["conversation_id"]
    handled(user, chat, 1)
    user.ok(user.http.delete(f"{API}/conversations/{chat}"))
    saved = user.ok(user.http.get(f"{API}/conversations/{child}"))["item"]
    assert (saved["dispatched"], saved["origin_conversation_id"]) == (False, "")
    run_id = user.run_tools(child, ("bash", {"command": "cat note.txt"}))
    assert "共享的内容" in str(user.run_events(run_id)), "工作目录还在"
