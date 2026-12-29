"""契约用例只通过 HTTP 访问后端，不导入任何业务代码，新旧后端共用。"""
from __future__ import annotations

import os
import sys
from pathlib import Path

import httpx
import pytest

sys.path.insert(0, str(Path(__file__).parent))
from client import User  # noqa: E402


@pytest.fixture(scope="session")
def base_url() -> str:
    url = os.getenv("CONTRACT_BASE_URL", "").rstrip("/")
    if not url:
        pytest.skip("没有设置 CONTRACT_BASE_URL，跳过契约用例")
    response = httpx.get(f"{url}/health", trust_env=False, timeout=10)
    assert response.status_code == 200, f"后端未就绪：{response.status_code} {response.text}"
    return url


@pytest.fixture
def user(base_url) -> User:
    return User(base_url)


@pytest.fixture
def other(base_url) -> User:
    return User(base_url)


@pytest.fixture
def agent(user) -> str:
    return user.create_agent("ask_user", "bash")


@pytest.fixture
def chat(user, agent) -> str:
    return user.create_conversation(agent)
