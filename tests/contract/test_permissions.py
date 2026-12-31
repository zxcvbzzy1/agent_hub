"""会话权限：审批时选择“本会话都允许”，会话里的全部智能体沿用。"""
from __future__ import annotations

from client import API, script, wait_until

ASSISTANT = "agenthub_assistant"


def remove(name: str = "missing") -> tuple[str, dict]:
    return "bash", {"command": f"rm -f {name}"}


def remember(user, chat, call) -> str:
    _, run_id = user.ask(chat, script(call))
    user.ok(user.resolve(user.wait_question(run_id), True, remember=True))
    assert user.answer_of(chat, run_id) == "契约回复：tool"
    return run_id


def test_remembered_operation_is_not_asked_again(user, other, chat):
    remember(user, chat, remove())
    [item] = user.permissions(chat)
    assert (item["kind"], item["value"], item["label"]) == ("command", "rm", "执行 rm 命令")
    # 其他智能体和后面的任务直接执行，过程里写明原因
    helper = user.create_agent("bash")
    user.ok(user.http.patch(f"{API}/conversations/{chat}", json={"lead_agent_id": helper}))
    run_id = user.run_tools(chat, remove("a"), remove("b"))
    names = [event["name"] for event in user.run_events(run_id)]
    assert names.count("tool.permitted") == 2 and "human.confirmation.requested" not in names
    # 没有允许过的命令、其他会话仍然询问
    _, run_id = user.ask(chat, script(("bash", {"command": "rm -f a && kill -0 1"})))
    user.ok(user.resolve(user.wait_question(run_id), False))
    user.answer_of(chat, run_id)
    another = user.create_conversation(helper)
    _, run_id = user.ask(another, script(remove()))
    user.ok(user.resolve(user.wait_question(run_id), False))
    user.answer_of(another, run_id)
    assert user.permissions(another) == []
    path = f"{API}/conversations/{chat}/permissions"
    assert other.http.get(path).status_code == 404
    assert other.http.delete(f"{path}/{item['id']}").status_code == 404


def test_revoked_permission_asks_again(user, chat):
    remember(user, chat, remove())
    [item] = user.permissions(chat)
    path = f"{API}/conversations/{chat}/permissions/{item['id']}"
    user.ok(user.http.delete(path))
    user.ok(user.http.delete(path))
    assert user.permissions(chat) == []
    _, run_id = user.ask(chat, script(remove()))
    user.ok(user.resolve(user.wait_question(run_id), False, "换一种做法"))
    user.answer_of(chat, run_id)
    assert "换一种做法" in str(user.run_events(run_id))


def test_assistant_scopes(user):
    chat = user.create_conversation(ASSISTANT)
    remember(user, chat, ("file", {"operation": "write", "write": {"path": "/tmp/contract-permission/a.txt", "content": "x"}}))
    run_id = user.run_tools(chat, ("file", {"operation": "write", "write": {"path": "/tmp/contract-permission/b/c.txt", "content": "x"}}))
    assert "tool.permitted" in [event["name"] for event in user.run_events(run_id)]
    [item] = user.permissions(chat)
    assert item["kind"] == "directory" and item["value"].endswith("/tmp/contract-permission")


def test_only_approvals_can_be_remembered(user, chat):
    _, run_id = user.ask(chat, script(remove()))
    item = user.wait_question(run_id)
    assert user.resolve(item, False, remember=True).status_code == 400
    user.ok(user.resolve(item, False))
    user.answer_of(chat, run_id)
    _, run_id = user.ask(chat, "[[ask]]")
    assert user.resolve(user.wait_question(run_id), True, remember=True).status_code == 400
    user.cancel_run(run_id)
    wait_until(lambda: run_id not in user.active_runs(), "任务已取消")
    assert user.permissions(chat) == []


def names_of(user, run_id: str) -> list[str]:
    return [event["name"] for event in user.run_events(run_id)]


def test_full_access(user, other, chat):
    _, run_id = user.ask(chat, script(remove("a"), remove("b")))
    user.wait_question(run_id)
    assert other.http.patch(f"{API}/conversations/{chat}/permissions", json={"full_access": True}).status_code == 404
    # 等待中的审批一起通过，后面的不再询问
    assert user.ok(user.update_permissions(chat, full_access=True)) == {"items": [], "full_access": True, "tools": {}}
    user.answer_of(chat, run_id)
    assert names_of(user, run_id).count("human.confirmation.requested") == 1
    # 设置为直接拒绝的智能体也放行
    strict = user.create_agent("bash", tool_settings={"bash": {"danger_policy": "reject"}})
    user.ok(user.http.patch(f"{API}/conversations/{chat}", json={"lead_agent_id": strict}))
    assert "tool.permitted" in names_of(user, user.run_tools(chat, remove()))
    assert user.ok(user.update_permissions(chat, full_access=False))["full_access"] is False
    assert "tool.permitted" not in names_of(user, user.run_tools(chat, remove()))


def test_tool_rules(user, chat):
    # 每次审批：普通命令也问，完全访问不影响
    user.ok(user.update_permissions(chat, full_access=True, tools={"bash": "ask"}))
    _, run_id = user.ask(chat, script(("bash", {"command": "echo hi"})))
    item = user.wait_question(run_id)
    assert item["permissions"] == [] and user.resolve(item, True, remember=True).status_code == 400
    user.ok(user.resolve(item, True))
    user.answer_of(chat, run_id)
    # 不审批
    assert user.ok(user.update_permissions(chat, full_access=False, tools={"bash": "allow"}))["tools"] == {"bash": "allow"}
    assert "human.confirmation.requested" not in names_of(user, user.run_tools(chat, remove()))
    assert user.ok(user.update_permissions(chat, tools={"bash": ""}))["tools"] == {}
    for tools in ({"ask_user": "allow"}, {"unknown": "ask"}, {"bash": "other"}):
        assert user.update_permissions(chat, tools=tools).status_code == 400
