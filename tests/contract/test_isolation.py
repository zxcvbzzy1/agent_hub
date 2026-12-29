"""新后端的访问边界：没有登录返回 401，不是自己的数据返回 403 或 404。

旧后端没有做到这些，用例会记为 xfail；对新后端必须全部通过。
对旧后端运行时设置 CONTRACT_LEGACY=1。
"""
import os

import httpx
import pytest
from client import API

pytestmark = pytest.mark.xfail(os.getenv("CONTRACT_LEGACY") == "1", reason="旧后端没有检查归属", strict=True)
DENIED = {403, 404}


@pytest.mark.parametrize("path", ["", "/messages"])
def test_conversation_requires_login(base_url, chat, path):
    response = httpx.get(f"{base_url}{API}/conversations/{chat}{path}", trust_env=False)
    assert response.status_code == 401


@pytest.mark.parametrize("path", ["", "/messages", "/events"])
def test_cannot_read_someone_elses_conversation(user, other, chat, path):
    with other.http.stream("GET", f"{API}/conversations/{chat}{path}") as response:
        assert response.status_code in DENIED


def test_cannot_write_to_someone_elses_conversation(user, other, chat):
    assert other.post_message(chat, "越权").status_code in DENIED


def test_cannot_delete_someone_elses_conversation(user, other, chat):
    assert other.http.delete(f"{API}/conversations/{chat}").status_code in DENIED


def test_cannot_see_or_cancel_someone_elses_run(user, other, chat):
    _, run_id = user.ask(chat, "[[slow]]")
    try:
        assert run_id not in other.http.get(f"{API}/runs/active").text
        assert other.http.get(f"{API}/runs/{run_id}/events").status_code in DENIED
        assert other.cancel_run(run_id).status_code in DENIED
    finally:
        user.cancel_run(run_id)
