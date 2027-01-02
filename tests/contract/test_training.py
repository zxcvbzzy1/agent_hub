"""好评差评，以及导出训练数据。"""
from __future__ import annotations

import base64
import io
import json
import zipfile

from client import API

# 1×1 像素
PNG = base64.b64decode("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==")


def reply_to(user, chat, run_id):
    return next(item for item in user.messages(chat)["items"]
                if item["run_id"] == run_id and item["metadata"].get("source") == "agent_reply")


def rows(response) -> list[dict]:
    assert response.status_code == 200 and response.headers["content-type"] == "application/zip", response.text
    with zipfile.ZipFile(io.BytesIO(response.content)) as archive:
        lines = archive.read("train.jsonl").decode().splitlines()
        assert len(json.loads(archive.read("manifest.json"))["sources"]) == len(lines)
    return [json.loads(line) for line in lines]


def test_export_tool_calls_in_both_formats(user, chat):
    run_id = user.run_tools(chat, ("bash", {"command": "echo contract-bash-ok"}))
    query = {"format": "openai_sft", "scope": {"run_ids": [run_id]}}
    preview = user.preview_export(query).json()["item"]
    assert (preview["runs"], preview["rows"], preview["skipped"]) == (1, 1, [])

    (row,) = rows(user.export(query))
    assert [item["role"] for item in row["messages"]] == ["system", "user", "assistant", "tool", "assistant"]
    call = row["messages"][2]["tool_calls"][0]
    assert call["function"]["name"] == "bash" and json.loads(call["function"]["arguments"])["command"].startswith("echo")
    assert row["messages"][3]["tool_call_id"] == call["id"] and "contract-bash-ok" in row["messages"][3]["content"]
    assert "bash" in [tool["function"]["name"] for tool in row["tools"]]

    user.rate(reply_to(user, chat, run_id)["message_id"], "good")
    (row,) = rows(user.export({**query, "format": "openai_rft"}))
    assert row["messages"][-1]["role"] == "user" and len(row["trajectory"]) == 5
    assert [item["success"] for item in row["reference_tool_calls"]] == [True]
    assert row["outcome"]["status"] == "finished" and row["outcome"]["rating"] == "good"


def test_export_images_and_files(user):
    chat = user.create_conversation(user.create_agent(model_kind="vlm"))
    contents = {"图.png": (PNG, "image/png"), "报告.txt": ("营收 100".encode(), "text/plain")}
    file_ids = [user.upload(name, *item)["file_id"] for name, item in contents.items()]
    user.answer_of(chat, user.ask(chat, "[[echo]]", file_ids)[1])
    query = {"format": "openai_sft", "scope": {"conversation_id": chat}}
    preview = user.preview_export(query).json()["item"]
    assert (preview["files"], preview["file_bytes"]) == (2, sum(len(item) for item, _ in contents.values()))

    response = user.export(query)
    (row,) = rows(response)
    with zipfile.ZipFile(io.BytesIO(response.content)) as archive:
        paths = {name.rpartition("/")[2]: name for name in archive.namelist() if name.startswith("files/")}
        assert {name: archive.read(path) for name, path in paths.items()} == {name: item for name, (item, _) in contents.items()}
    # 图片在提示词后面单独一条消息里，前面写着编号和来源。
    prompt, (label, image) = (message["content"] for message in row["messages"][1:3])
    assert label["type"] == "text" and label["text"].startswith("图 1：")
    assert image == {"type": "image_url", "image_url": {"url": paths["图.png"]}}
    assert all(f"：{path}" in prompt for path in paths.values())


def test_export_conversation_and_time_range(user, chat):
    for _ in range(2):
        user.answer_of(chat, user.ask(chat, "[[echo]]")[1])
    assert len(rows(user.export({"format": "openai_sft", "scope": {"conversation_id": chat}}))) == 2
    assert user.preview_export({"format": "openai_sft", "scope": {"since": "2020-01-01T00:00:00Z"}}).json()["item"]["runs"] == 2
    response = user.export({"format": "openai_sft", "scope": {"since": "2099-01-01T00:00:00Z"}})
    assert response.status_code == 400 and "没有可以导出的内容" in response.json()["detail"]
    assert user.export({"format": "openai_sft", "scope": {}}).status_code == 400
    assert user.export({"format": "未知", "scope": {"conversation_id": chat}}).status_code == 400


def test_rating_can_be_changed_and_cancelled(user, chat):
    message, run_id = user.ask(chat, "[[echo]]")
    user.answer_of(chat, run_id)
    reply = reply_to(user, chat, run_id)["message_id"]
    with user.events(chat) as stream:
        for rating in ("good", "bad", ""):
            user.rate(reply, rating)
            assert reply_to(user, chat, run_id)["metadata"].get("rating", "") == rating
        stream.wait("message.updated", lambda data: data["payload"]["metadata"].get("rating") == "bad")
    assert user.http.put(f"{API}/messages/{message['message_id']}/rating", json={"rating": "good"}).status_code == 400


def test_other_users_cannot_export_or_rate(user, other, chat):
    run_id = user.ask(chat, "[[echo]]")[1]
    user.answer_of(chat, run_id)
    preview = other.preview_export({"format": "openai_sft", "scope": {"run_ids": [run_id]}}).json()["item"]
    assert preview["rows"] == 0 and preview["skipped"] == [{"reason": "任务不存在", "count": 1}]
    assert other.preview_export({"format": "openai_sft", "scope": {"conversation_id": chat}}).status_code == 404
    reply = reply_to(user, chat, run_id)["message_id"]
    assert other.http.put(f"{API}/messages/{reply}/rating", json={"rating": "bad"}).status_code == 404
