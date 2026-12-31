"""SSE：先补发快照，再推送实时事件；断线后按 Last-Event-ID 继续。"""
import httpx
from client import API


def by_run(run_id):
    return lambda data: data.get("run_id") == run_id


def test_stream_opens_with_snapshot(user, chat):
    message = user.send(chat, "快照消息")
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        assert stream.status == 200 and stream.content_type.startswith("text/event-stream")
        names = stream.names()
        assert names[0] == "stream.reset" and names.index("message.created") < names.index("stream.ready")
        created = stream.wait("message.created")[2]["payload"]["message"]
        assert created["message_id"] == message["message_id"]


def test_run_lifecycle_order(user, chat):
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        _, run_id = user.ask(chat, "[[echo]] 生命周期")
        stream.wait("workflow.finished", by_run(run_id))
        names = stream.names()
        assert names.index("workflow.started") < names.index("agent.execution.started")
        assert names.index("agent.execution.finished") < names.index("workflow.finished")
        reply = stream.wait("message.created", lambda d: d["payload"]["message"]["sender_type"] == "agent")
        assert reply[2]["payload"]["message"]["content_parts"][0]["text"] == "契约回复：echo"


def test_failed_run_publishes_workflow_failed(user, chat):
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        _, run_id = user.ask(chat, "[[fail]]")
        assert not stream.wait("workflow.failed", by_run(run_id))[2]["payload"].get("cancelled")


def test_resume_after_last_event_id_has_no_gap_or_duplicate(user, chat):
    with user.events(chat) as stream:
        stream.wait("stream.ready")
        first = user.send(chat, "断线前")["message_id"]
        cursor = stream.wait("message.created", lambda d: d["payload"]["message"]["message_id"] == first)[0]
    missed = [user.send(chat, f"断线期间 {i}")["message_id"] for i in range(3)]
    with user.events(chat, last_id=cursor) as stream:
        stream.wait("message.created", lambda d: d["payload"]["message"]["message_id"] == missed[-1])
        seen = [d["payload"]["message"]["message_id"] for _, name, d in stream.frames if name == "message.created"]
        assert seen == missed and "stream.reset" not in stream.names()


def test_unknown_cursor_rebuilds_snapshot(user, chat):
    message = user.send(chat, "游标失效")
    with user.events(chat, last_id="unknown/1-0") as stream:
        stream.wait("stream.ready")
        assert stream.names()[0] == "stream.reset"
        assert stream.wait("message.created")[2]["payload"]["message"]["message_id"] == message["message_id"]


def test_two_subscribers_receive_the_same_events(user, chat):
    with user.events(chat) as left, user.events(chat) as right:
        left.wait("stream.ready"), right.wait("stream.ready")
        target = user.send(chat, "同时订阅")["message_id"]
        for stream in (left, right):
            stream.wait("message.created", lambda d: d["payload"]["message"]["message_id"] == target)


def test_stream_requires_login(base_url, chat):
    response = httpx.get(f"{base_url}{API}/conversations/{chat}/events", trust_env=False)
    assert response.status_code == 401


def test_stream_of_unknown_conversation_is_404(user):
    assert user.http.get(f"{API}/conversations/missing/events").status_code == 404
