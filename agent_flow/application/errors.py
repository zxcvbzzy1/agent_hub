"""应用服务会抛出、需要入口层区别处理的错误。其余情况是标准错误：ValueError 表示参数不对，KeyError 表示不存在。"""
from __future__ import annotations

from application.ports.files import FileConflict
from application.ports.runtime import RuntimeUnavailable
from domain.errors import StateConflict

__all__ = ["FileConflict", "RuntimeUnavailable", "StateConflict"]
