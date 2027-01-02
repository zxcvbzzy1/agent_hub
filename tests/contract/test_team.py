"""一个入口处理全部消息：主智能体自己决定要不要请别人，点名和计划模式也走同一条路。"""
from client import API, script, wait_until

WAIT = ("wait_agents", {"all": True})


def cards(user, run_id) -> dict[str, dict]:
    return {card["agent_id"]: card for card in user.task(run_id)["agents"]}


def delegate(agent_id: str, task: str = "[[echo]] 子任务") -> tuple[str, dict]:
    return "delegate_agent", {"agent_id": agent_id, "task": task}


def test_single_agent_task_has_one_card(user, chat, agent):
    _, run_id = user.ask(chat, "[[echo]]")
    user.answer_of(chat, run_id)
    assert list(cards(user, run_id)) == [agent] and cards(user, run_id)[agent]["lead"]


def test_default_agent_answers_when_nothing_is_selected(user):
    chat = user.create_conversation()
    _, run_id = user.ask(chat, "[[echo]]")
    assert user.answer_of(chat, run_id) == "契约回复：echo"
    assert user.task(run_id)["lead_agent_id"] == "default_executor"


def test_lead_can_invite_another_agent(user, chat, agent):
    helper = user.create_agent("bash")
    run_id = user.run_tools(chat, delegate(helper, "[[bash]] 子任务"), WAIT)
    found = cards(user, run_id)
    assert set(found) == {agent, helper}
    assert {card["status"] for card in found.values()} == {"finished"}
    assert found[helper]["parent_agent_id"] == agent and found[agent]["lead"] and not found[helper]["lead"]
    # 只有一条最终回复，由主智能体给出
    replies = [m for m in user.messages(chat)["items"] if m["sender_type"] == "agent"]
    assert [m["sender_id"] for m in replies] == [agent]
    # 可以单独查看一个智能体的流程
    events = user.ok(user.http.get(f"{API}/runs/{run_id}/events", params={"agent_id": helper}))["items"]
    assert {event["agent_id"] for event in events if not event["name"].startswith("workflow.")} == {helper}
    assert "tool.succeeded" in [event["name"] for event in events]


def test_run_stream_shows_one_agent(user, chat):
    helper = user.create_agent("bash")
    run_id = user.run_tools(chat, delegate(helper, "[[bash]] 子任务"), WAIT)
    with user.run_stream(run_id, helper) as stream:
        stream.wait("stream.ready")
        names = stream.names()
        assert names.index("tool.called") < names.index("tool.succeeded") < names.index("stream.ready")
        assert {data["agent_id"] for _, name, data in stream.frames if not name.startswith(("stream.", "workflow."))} == {helper}


def test_agent_stream_ends_with_the_run(user, chat):
    _, run_id = user.ask(chat, "[[slow]]")
    with user.run_stream(run_id, user.task(run_id)["lead_agent_id"]) as stream:
        stream.wait("llm.delta")
        user.ok(user.cancel_run(run_id))
        assert stream.wait("workflow.failed")[2]["payload"]["cancelled"] is True


def test_mentioning_one_agent_makes_it_the_lead(user, chat):
    other = user.create_agent()
    _, run_id = user.ask(chat, "[[echo]]", mentions=[other])
    user.answer_of(chat, run_id)
    assert user.task(run_id)["lead_agent_id"] == other


def test_mentioned_agents_must_take_part(user, chat, agent):
    first, second = user.create_agent(), user.create_agent()
    run_id = user.run_tools(chat, delegate(first), delegate(second), WAIT, mentions=[first, second])
    task = user.task(run_id)
    assert task["lead_agent_id"] == agent and task["required_agent_ids"] == [first, second]
    assert set(cards(user, run_id)) == {agent, first, second}


def test_members_limit_who_can_be_invited(user):
    lead, member, outsider = user.create_agent(), user.create_agent(), user.create_agent()
    chat = user.create_conversation(lead, member_agent_ids=[member])
    run_id = user.run_tools(chat, delegate(outsider), delegate(member), WAIT)
    assert user.task(run_id)["available_agent_ids"] == [member]
    assert set(cards(user, run_id)) == {lead, member}


def test_unknown_mention_is_rejected(user, chat):
    assert user.post_message(chat, "[[echo]]", mentions=["missing"]).status_code == 400


SLOW = script(("bash", {"command": "sleep 4"}))


def waiting(user, chat: str, helper: str, *after: tuple[str, dict]) -> str:
    """主智能体请了 helper 并开始等待，helper 正在执行命令。"""
    _, run_id = user.ask(chat, script(delegate(helper, SLOW), WAIT, *after))
    with user.run_stream(run_id) as stream:
        stream.wait("tool.called", lambda d: d["payload"]["tool_name"] == "wait_agents")
        stream.wait("tool.called", lambda d: d["payload"]["tool_name"] == "bash")
    return run_id


def test_lead_answers_while_another_agent_works(user, chat):
    helper = user.create_agent("bash")
    run_id = waiting(user, chat, helper)
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        user.say(chat, script(("send_message", {"text": "正在处理 MEMO-busy"}), WAIT))
        stream.wait("message.created", lambda d: d["payload"]["message"]["metadata"].get("source") == "agent_message")
    names = [e["name"] for e in user.run_events(run_id) if e["agent_id"] == helper]
    assert "tool.called" in names and "tool.succeeded" not in names, "答复时对方还在执行"
    user.answer_of(chat, run_id)
    assert cards(user, run_id)[helper]["status"] == "finished"


def test_lead_stops_another_agent(user, chat):
    helper = user.create_agent("bash")
    run_id = waiting(user, chat, helper)
    user.say(chat, script(("stop_agent", {"delegation_id": "d1"})))
    user.answer_of(chat, run_id)
    # 卡片可能比回复晚几毫秒保存。
    card = wait_until(lambda: cards(user, run_id).get(helper), "被停掉的智能体的卡片")
    assert card["status"] == "cancelled" and user.task(run_id)["status"] == "finished"


def test_cancel_stops_everyone(user, chat):
    helper = user.create_agent("bash")
    run_id = waiting(user, chat, helper)
    user.ok(user.cancel_run(run_id))
    wait_until(lambda: user.task(run_id)["status"] == "cancelled", "任务停止")
    assert {card["status"] for card in cards(user, run_id).values()} == {"cancelled"}


def test_plan_mode(user, chat, agent):
    steps = [{"step_id": "1", "title": "第一步", "instruction": "[[echo]]", "executor_id": agent},
             {"step_id": "2", "title": "第二步", "instruction": "[[echo]]", "executor_id": agent, "depends_on": ["1"]}]
    parts = [{"type": "text", "text": script(("submit_plan", {"steps": steps}))}]
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        body = user.ok(user.http.post(f"{API}/conversations/{chat}/tasks", json={"content_parts": parts, "mode": "plan"}))
        run_id = body["item"]["run_id"]
        stream.wait("workflow.finished", lambda d: d["run_id"] == run_id, timeout=30)
        assert "plan.step.started" in stream.names()
    task = user.task(run_id)
    assert (task["mode"], task["lead_agent_id"]) == ("plan", "default_planner")
    assert [step["status"] for step in task["plan"]["steps"]] == ["done", "done"]
    assert user.answer_of(chat, run_id)


def test_task_updates_carry_cards(user, chat, agent):
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        _, run_id = user.ask(chat, "[[echo]]")
        task = stream.wait("task.updated", lambda d: d["payload"]["task"]["status"] == "finished")[2]["payload"]["task"]
        assert task["run_id"] == run_id and task["agents"][0]["status"] == "finished"
