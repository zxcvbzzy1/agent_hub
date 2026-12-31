"""会话对工具审批的设置：完全访问、工具名单和已经允许的操作。对会话里的全部智能体有效。"""
from __future__ import annotations

from collections.abc import Mapping
from dataclasses import dataclass, field
from typing import Literal

from domain.permission import Permission, covered
from domain.tool import ReviewDecision

# allow 是白名单，始终直接执行；ask 是黑名单，每次都要审批，完全访问也一样。
ToolRule = Literal["allow", "ask"]
TOOL_RULES = frozenset({"allow", "ask"})
# 这些工具本来就要用户填写或确认内容，不能放进名单。完全访问时 im_server 会直接创建智能体，不等用户确认。
FIXED_TOOLS = frozenset({"ask_user", "create_agent"})


@dataclass(frozen=True)
class ConversationAccess:
    full: bool = False
    tools: Mapping[str, ToolRule] = field(default_factory=dict)
    granted: tuple[Permission, ...] = ()

    def judge(self, tool: str, decision: ReviewDecision) -> ReviewDecision:
        """结合工具自己的审核结果，得出这次调用要不要审批。适用于所有工具，包括没有审核函数的。"""
        rule = self.tools.get(tool)
        if rule == "ask":
            # 智能体设置的直接拒绝仍然有效，完全访问时改为询问。不带范围，所以只能允许一次。
            if decision.verdict == "reject" and not self.full:
                return decision
            return ReviewDecision("ask", decision.reason or "本会话设置了每次使用这个工具都要审批")
        if decision.verdict == "allow":
            return decision
        if self.full or rule == "allow" or (decision.verdict == "ask" and covered(decision.permissions, self.granted)):
            return ReviewDecision("allow", decision.reason, decision.permissions)
        return decision
