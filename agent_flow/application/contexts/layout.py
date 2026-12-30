"""用户对上下文来源的顺序和开关的设置。只改变位置和是否发送，不改变来源自己的参数。"""
from __future__ import annotations

from typing import Any

Config = list[dict[str, Any]]
# 可以调整的来源。可用工具、工具反馈、执行状态和错误反馈由系统安排，位置固定。
MOVABLE = ("pinned_context", "long_term_memory", "skill", "history", "user_prompt", "available_executors",
           "plan_observations", "executor_status")
# 关闭后智能体不知道要做什么，或者无法编排，所以不允许关闭。
REQUIRED = frozenset({"user_prompt", "available_executors", "plan_observations", "executor_status"})
# 在不同任务之间基本不变的来源。排在前面时，模型服务可以重复使用缓存。
STABLE = frozenset({"pinned_context", "long_term_memory"})


def _enabled(item: dict[str, Any]) -> bool:
    return item.get("enabled", True) is not False


def _movable(config: Config) -> dict[str, dict[str, Any]]:
    return {item["provider_id"]: item for item in config if item.get("provider_id") in MOVABLE}


def _ordered(default: list[str], chosen: list[str]) -> list[str]:
    """按用户的顺序排列。设置里没有的来源，放在默认顺序里它前一项的后面。"""
    order = [name for name in chosen if name in default]
    for index, name in enumerate(default):
        if name not in order:
            before = next((item for item in reversed(default[:index]) if item in order), None)
            order.insert(order.index(before) + 1 if before else 0, name)
    return order


def apply_layout(config: Config, items: Config) -> Config:
    """位置固定的来源不动，其余位置按用户的顺序依次填入。"""
    sources = _movable(config)
    switches = {item["provider_id"]: item["enabled"] for item in items}
    order = iter(_ordered(list(sources), list(switches)))
    result = []
    for item in config:
        if item.get("provider_id") in sources:
            item = sources[next(order)]
            name = item["provider_id"]
            item = {**item, "enabled": name in REQUIRED or switches.get(name, _enabled(item))}
        result.append(item)
    return result


def check_layout(config: Config, items: Config) -> Config:
    """校验用户提交的设置，返回要保存的内容。"""
    sources, names = _movable(config), [item["provider_id"] for item in items]
    if len(set(names)) != len(names):
        raise ValueError("上下文来源重复")
    if unknown := [name for name in names if name not in sources]:
        raise ValueError(f"不能调整的上下文来源: {'、'.join(unknown)}")
    if closed := [item["provider_id"] for item in items if item["provider_id"] in REQUIRED and not item["enabled"]]:
        raise ValueError(f"不能关闭的上下文来源: {'、'.join(closed)}")
    return [{"provider_id": item["provider_id"], "enabled": bool(item["enabled"])} for item in items]


def layout_view(config: Config) -> Config:
    """给界面看的顺序和开关。"""
    return [{"provider_id": name, "enabled": _enabled(item), "required": name in REQUIRED, "stable": name in STABLE}
            for name, item in _movable(config).items()]
