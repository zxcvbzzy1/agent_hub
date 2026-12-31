"""主智能体派发子会话：独立执行、结果送回、继续追问、同组会话互相发消息、权限和工作目录，以及用户停止和删除。"""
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


def send(conversation_id: str, message: str, **values) -> tuple[str, dict]:
    return "send_conversation_message", {"conversation_id": conversation_id, "message": message, **values}


def test_child_asks_the_origin(user, chat):
    dispatch(user, chat, create(message=script(send(chat, "[[recall]] MEMO-question"))))
    child = user.dispatch_cards(chat)[0]["conversation_id"]
    [answer] = user.wait_results(child, 1)
    assert answer["content_parts"][0]["text"].startswith("【主智能体的答复】")
    question = next(m for m in user.messages(chat)["items"] if m["metadata"].get("source") == "peer_agent")
    assert question["metadata"]["sender"]["conversation_id"] == child
    # 子会话读到答复后，结果仍然送给主智能体，之后不再来回送。
    handled(user, child, 1)
    wait_until(lambda: any(m["run_id"] and m["metadata"]["result"]["conversation_id"] == child for m in user.wait_results(chat, 1)),
               "主智能体收到结果")
    settled(user, chat, child)
    assert len(user.wait_results(child, 1)) == 1


def test_siblings_talk_to_each_other(user, chat):
    _, cards = dispatch(user, chat, create(title="甲"), create(title="乙"))
    handled(user, chat, 2)
    first, second = (card["conversation_id"] for card in cards)
    dispatch(user, chat, send(first, script(send(second, "[[echo]] 接口定了吗"), send(second, "[[echo]] 知会一下", notify_only=True))))
    [answer] = user.wait_results(first, 1)
    assert answer["content_parts"][0]["text"].startswith("【子会话结果】乙")
    settled(user, chat, first, second)
    assert len(user.wait_results(first, 1)) == 1, "通知没有单独的答复"
    texts = [m["content_parts"][0]["text"] for m in user.messages(second)["items"] if m["metadata"].get("source") == "peer_agent"]
    assert ["自动送回" in text for text in texts] == [True, False]


def test_sending_can_require_approval(user, chat):
    _, [card] = dispatch(user, chat)
    handled(user, chat, 1)
    user.ok(user.update_permissions(chat, tools={"send_conversation_message": "ask"}))
    _, run_id = user.ask(chat, script(send(card["conversation_id"], "[[echo]] 再补充")))
    [item] = wait_until(lambda: user.questions(run_id), "等用户审批")
    assert item["tool_name"] == "send_conversation_message"
    user.ok(user.cancel_run(run_id))
    assert len(user.messages(card["conversation_id"])["items"]) == 2, "没有同意之前不会发出"


def settled(user, *conversations: str) -> None:
    """等这几个会话都没有进行中的任务和排队的消息。"""
    def idle() -> bool:
        return all(m["status"] not in {"queued", "pending", "running"} for one in conversations for m in user.messages(one)["items"])
    wait_until(idle, "会话全部空闲")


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
    assert all("没有这个会话" in text for text in results[:2]) and "智能体不存在" in results[2]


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
