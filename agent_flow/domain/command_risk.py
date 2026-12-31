"""判断哪些命令算高危，只处理已经拆好的词。

git 命令里，会推送或者会丢失代码的算高危，查看、暂存、提交和切换分支不算。
"""
from __future__ import annotations

from collections.abc import Iterable, Sequence

HIGH_RISK_COMMANDS = frozenset({"rm", "sudo", "chmod", "chown", "dd", "mkfs", "shutdown", "reboot", "kill", "killall",
                                "pkill"})

# 这些全局选项的值写在下一个词里。
_VALUE_OPTIONS = {"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--super-prefix", "--config-env"}


def high_risk_commands(commands: Iterable[Sequence[str]]) -> list[str]:
    """返回全部高危指令的名称，不重复。commands 里每条命令的第一个词是命令名。"""
    return list(dict.fromkeys(name for words in commands if words and (name := _high_risk_command(words))))


def _high_risk_command(words: Sequence[str]) -> str | None:
    name = words[0].rsplit("/", 1)[-1].lower()
    if name in HIGH_RISK_COMMANDS:
        return name
    return high_risk_git_command(list(words[1:])) if name == "git" else None


def high_risk_git_command(words: list[str]) -> str | None:
    """words 是 git 后面的词。返回“git push”这样的名称，没有风险时返回 None。"""
    index = 0
    while index < len(words) and words[index].startswith("-"):
        if words[index] == "-c" and words[index + 1:] and words[index + 1].lower().startswith("alias."):
            return "git alias"  # 临时定义的别名可以执行任何命令。
        index += 2 if words[index] in _VALUE_OPTIONS else 1
    if index >= len(words):
        return None
    name, arguments = words[index], words[index + 1:]
    check = _CHECKS.get(name)
    label = check(arguments) if check else None
    return f"git {label}" if label else None


def _has(arguments: list[str], short: str, *names: str) -> bool:
    """有没有某个选项。短选项可以合写，例如 -fd；长选项可以带值。“--”后面的是文件。"""
    options = arguments[:arguments.index("--")] if "--" in arguments else arguments
    return any(item.split("=", 1)[0] in names if item.startswith("--")
               else item.startswith("-") and bool(set(short) & set(item[1:])) for item in options)


def _checkout(arguments: list[str]) -> str | None:
    """切换分支时 git 会保留没有提交的改动；指定文件或强制切换时会覆盖。"""
    overwrites = "--" in arguments or _has(arguments, "f", "--force", "--pathspec-from-file") or any(
        item == "." or item.startswith(("./", "../", ":")) for item in arguments)
    return "checkout" if overwrites else None


def _restore(arguments: list[str]) -> str | None:
    only_staged = _has(arguments, "S", "--staged") and not _has(arguments, "W", "--worktree")
    return None if only_staged else "restore"


def _branch(arguments: list[str]) -> str | None:
    forced = _has(arguments, "f", "--force")
    return "branch -D" if _has(arguments, "D") or forced else None


def _clean(arguments: list[str]) -> str | None:
    return None if _has(arguments, "n", "--dry-run") else "clean"


_CHECKS = {
    "push": lambda _: "push",
    "reset": lambda items: "reset --hard" if _has(items, "", "--hard", "--merge") else None,
    "clean": _clean,
    "checkout": _checkout,
    "restore": _restore,
    "switch": lambda items: "switch --force" if _has(items, "f", "--force", "--discard-changes") else None,
    "branch": _branch,
    "stash": lambda items: "stash drop" if items[:1] in (["drop"], ["clear"]) else None,
    "rm": lambda items: "rm --force" if _has(items, "f", "--force") else None,
    "worktree": lambda items: "worktree remove --force"
    if items[:1] == ["remove"] and _has(items, "f", "--force") else None,
    "reflog": lambda items: "reflog expire" if items[:1] in (["expire"], ["delete"]) else None,
}
