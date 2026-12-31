"""会话里已经允许的操作。权限属于会话，会话里的全部智能体共用。"""
from __future__ import annotations

import uuid
from collections.abc import Iterable
from dataclasses import dataclass
from pathlib import PurePath
from typing import Any, Literal

PermissionKind = Literal["command", "script", "directory", "file", "deploy"]
_DEPLOYMENTS = {"static": "部署网页", "command": "启动后台服务"}


@dataclass(frozen=True)
class Permission:
    """一类可以记住的操作。

    command 是命令名称，script 是完整的命令，directory 包括子目录，deploy 是部署方式。
    """

    kind: PermissionKind
    value: str

    @property
    def id(self) -> str:
        """内容相同的权限编号也相同，重复允许不会产生第二条。"""
        return uuid.uuid5(uuid.NAMESPACE_URL, f"permission:{self.kind}:{self.value}").hex

    @property
    def label(self) -> str:
        if self.kind == "command":
            return f"执行 {self.value} 命令"
        if self.kind == "script":
            return "执行这条命令"
        if self.kind == "directory":
            return f"修改 {self.value} 里的文件"
        if self.kind == "file":
            return f"修改 {self.value}"
        return _DEPLOYMENTS.get(self.value, "部署")

    def covers(self, other: Permission) -> bool:
        if self == other:
            return True
        return self.kind == "directory" and other.kind in {"directory", "file"} and \
            PurePath(other.value).is_relative_to(self.value)

    def to_dict(self) -> dict[str, Any]:
        return {"id": self.id, "kind": self.kind, "value": self.value, "label": self.label}


def covered(required: Iterable[Permission], granted: Iterable[Permission]) -> bool:
    """每一项都已经允许过。没有范围的操作不能沿用权限。"""
    required, granted = tuple(required), tuple(granted)
    return bool(required) and all(any(item.covers(one) for item in granted) for one in required)
