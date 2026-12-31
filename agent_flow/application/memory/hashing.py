"""记忆的内容校验值和稳定编号。相同输入总是得到相同编号，重试时不会重复写入。"""
from __future__ import annotations

import hashlib
import uuid


def digest(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8")).hexdigest()


def stable_id(value: str) -> str:
    return str(uuid.uuid5(uuid.NAMESPACE_URL, "agent-flow-memory:" + value))
