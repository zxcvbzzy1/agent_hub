"""需要让调用方区别处理的错误。其余情况用 ValueError 表示参数不对，用 KeyError 表示不存在。"""
from __future__ import annotations


class StateConflict(ValueError):
    """操作本身没有错，但当前状态不允许，例如运行已经结束。"""
