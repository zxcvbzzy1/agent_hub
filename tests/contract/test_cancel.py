from client import wait_until


def test_cancel_running_reply(user, chat):
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        message, run_id = user.ask(chat, "[[slow]]")
        stream.wait("agent.execution.started")
        response = user.cancel_run(run_id)
        assert response.status_code == 202 and response.json()["item"]["cancel_requested"] is True
        user.wait_status(chat, message["message_id"], "cancelled")
        failed = stream.wait("workflow.failed", lambda d: d.get("run_id") == run_id)[2]
        assert failed["payload"]["cancelled"] is True
    # 取消后不能再补一条智能体回复
    assert not [m for m in user.messages(chat)["items"] if m["sender_type"] == "agent"]


def test_conversation_is_usable_after_cancel(user, chat):
    message, run_id = user.ask(chat, "[[slow]]")
    user.cancel_run(run_id)
    user.wait_status(chat, message["message_id"], "cancelled")
    _, again = user.ask(chat, "[[echo]]")
    assert user.answer_of(chat, again) == "契约回复：echo"


def test_active_runs_follow_the_run(user, chat):
    def is_active():
        return run_id in user.active_runs()
    message, run_id = user.ask(chat, "[[slow]]")
    assert is_active()
    user.cancel_run(run_id)
    user.wait_status(chat, message["message_id"], "cancelled")
    wait_until(lambda: not is_active(), "运行从进行中列表移除")


def test_cancel_finished_run_changes_nothing(user, chat):
    message, run_id = user.ask(chat, "[[echo]]")
    user.wait_status(chat, message["message_id"], "finished")
    for _ in range(2):
        assert user.cancel_run(run_id).status_code == 202
    assert user.message(chat, message["message_id"])["status"] == "finished"


def test_cancel_unknown_run_is_404(user):
    assert user.cancel_run("missing").status_code == 404
