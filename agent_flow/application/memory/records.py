"""从运行记录里读取和记忆有关的内容。"""
from __future__ import annotations

from typing import Any


def user_words(record: dict[str, Any]) -> str:
    """用户在这次运行里说过的话：开始时的问题，以及运行中自己发来的消息。"""
    question = record.get("user_question") or record.get("prompt") or ""
    later = [item["text"] for item in record.get("guidance") or [] if not item["source"]]
    return "\n\n".join(filter(None, [question, *later]))
