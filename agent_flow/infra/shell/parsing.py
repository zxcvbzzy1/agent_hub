"""用 bashlex 把命令拆成词。哪些命令算高危由 domain/command_risk.py 判断。"""
from __future__ import annotations

import os
import re
from collections.abc import Iterator
from typing import Any

import bashlex

from application.ports.tools import ParsedCommand

SHELL_COMMANDS = {"bash", "sh", "zsh"}


def parse_command(command: str) -> ParsedCommand:
    nodes = _parse(command)
    if nodes is None:
        # 解析失败时只看第一条命令。
        return ParsedCommand((tuple(re.split(r"[\s;&|]+", command.strip())),), False)
    found: list[tuple[str, ...]] = []
    # 不能用 all()，它遇到第一个 False 就停止，后面的命令会漏掉。
    results = [_collect(node, found) for node in nodes]
    return ParsedCommand(tuple(found), all(results))


def _parse(command: str) -> list[Any] | None:
    """返回命令的语法树；bashlex 不支持 case 等语法，解析失败时返回 None。"""
    if not command.strip():
        return []  # bashlex 遇到空命令会抛出内部错误。
    try:
        return [node for node in bashlex.parse(command) if node is not None]
    except (bashlex.errors.ParsingError, NotImplementedError):
        return None


def _collect(node: Any, found: list[tuple[str, ...]]) -> bool:
    """按出现的顺序收集命令，返回里面的命令是不是都能解析。"""
    complete = True
    if node.kind == "command":
        words = [part.word for part in getattr(node, "parts", []) if part.kind == "word"]
        while words and _is_env_assignment(words[0]):
            words = words[1:]
        if words:
            found.append(tuple(words))
            complete = _collect_scripts(words, found)
    return all([complete, *[_collect(child, found) for child in _iter_child_nodes(node)]])


def _collect_scripts(words: list[str], found: list[tuple[str, ...]]) -> bool:
    """bash -c 后面的词也是命令。"""
    complete = True
    if os.path.basename(words[0]).lower() in SHELL_COMMANDS:
        for index, word in enumerate(words[:-1]):
            if word == "-c":
                nodes = _parse(words[index + 1])
                complete = all([complete, nodes is not None, *[_collect(node, found) for node in nodes or []]])
    return complete


def _iter_child_nodes(node: Any) -> Iterator[Any]:
    for attr in ("parts", "list"):
        yield from getattr(node, attr, [])
    for attr in ("command", "output"):
        child = getattr(node, attr, None)
        if child is not None and hasattr(child, "kind"):
            yield child


def _is_env_assignment(token: str) -> bool:
    name, separator, _ = token.partition("=")
    return bool(separator and name) and name.replace("_", "").isalnum() and not name[0].isdigit()
