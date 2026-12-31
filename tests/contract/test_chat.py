from client import API


def test_message_is_saved_without_starting_a_run(user, chat):
    message = user.send(chat, "[[echo]] 先不执行")
    saved = user.message(chat, message["message_id"])
    assert (saved["status"], saved["run_id"], saved["sender_id"]) == ("sent", "", user.id)


def test_reply_finishes_and_is_linked_to_the_question(user, chat):
    message, run_id = user.ask(chat, "[[echo]] 你好")
    assert user.answer_of(chat, run_id) == "契约回复：echo"
    assert user.wait_status(chat, message["message_id"], "finished")["run_id"] == run_id


def test_starting_the_same_message_twice_returns_the_same_run(user, chat):
    message, run_id = user.ask(chat, "[[slow]] 重复提交")
    again = user.ok(user.start_reply(chat, message["message_id"]))["item"]
    assert again["run_id"] == run_id
    user.cancel_run(run_id)


def test_task_can_carry_the_message(user, chat):
    parts = [{"type": "text", "text": "[[echo]] 一次请求"}]
    path, body = f"{API}/conversations/{chat}/tasks", {"content_parts": parts, "client_message_id": "same"}
    first = user.ok(user.http.post(path, json=body))
    assert first["message"]["run_id"] == first["item"]["run_id"]
    assert user.answer_of(chat, first["item"]["run_id"]) == "契约回复：echo"
    # 网络重试时提交相同的编号，不会多出一条消息
    again = user.ok(user.http.post(path.replace("/tasks", "/messages"), json=body))["item"]
    assert again["message_id"] == first["message"]["message_id"]


def test_history_and_favorites_reach_the_model(user, chat):
    _, first = user.ask(chat, "[[echo]] 记住 MEMO-history")
    user.answer_of(chat, first)
    user.add_favorite(chat, "收藏 MEMO-favorite")
    _, second = user.ask(chat, "[[recall]] 说出标记")
    assert user.answer_of(chat, second) == "记得：MEMO-favorite、MEMO-history"


def test_tool_call_is_recorded_in_order(user, chat):
    _, run_id = user.ask(chat, "[[bash]] 执行命令")
    assert user.answer_of(chat, run_id) == "契约回复：bash"
    events = [event for event in user.run_events(run_id) if event["name"].startswith("tool.")]
    assert [event["name"] for event in events] == ["tool.called", "tool.succeeded"]
    assert "contract-bash-ok" in str(events[1]["payload"])


def test_model_failure_marks_the_message_failed(user, chat):
    message, _ = user.ask(chat, "[[fail]] 模型报错")
    assert user.wait_status(chat, message["message_id"], "failed")
    # 失败后仍可以继续使用同一个会话
    _, run_id = user.ask(chat, "[[echo]] 再来一次")
    assert user.answer_of(chat, run_id) == "契约回复：echo"


def test_message_window_pages_backwards(user, chat):
    ids = [user.send(chat, f"第 {i} 条")["message_id"] for i in range(5)]
    newest = user.messages(chat, limit=2)
    assert [m["message_id"] for m in newest["items"]] == ids[3:] and newest["has_more"]
    older = user.messages(chat, limit=3, before_id=ids[3])
    assert [m["message_id"] for m in older["items"]] == ids[:3] and not older["has_more"]


def test_regenerate_starts_a_new_run(user, chat):
    message, first = user.ask(chat, "[[echo]] 重新生成")
    user.answer_of(chat, first)
    user.wait_status(chat, message["message_id"], "finished")
    path = f"{API}/conversations/{chat}/messages/{message['message_id']}/regenerate"
    user.ok(user.http.post(path, json={}))
    second = user.message(chat, message["message_id"])["run_id"]
    assert second and second != first and user.answer_of(chat, second) == "契约回复：echo"
    # 旧回复被替换，不会留下两条
    replies = [m for m in user.messages(chat)["items"] if m["sender_type"] == "agent"]
    assert [m["run_id"] for m in replies] == [second]


def test_unknown_conversation_is_404(user):
    assert user.http.get(f"{API}/conversations/missing").status_code == 404
