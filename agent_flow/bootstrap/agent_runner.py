"""选择工具调用方式。"""
from __future__ import annotations

from enum import Enum

from application.ports.agents import AgentRunner, Guidance, ModelCalls, Observer, ReasoningEvents, ToolCalls
from application.ports.training import TurnRecorder
from infra.llm.text_model import ModelDirectory


class ToolCallMode(Enum):
    NATIVE = "native"  # 模型的原生工具调用，使用 OpenAI Agents SDK
    JSON = "json"      # 模型输出 JSON，由本项目解析


# 改这一处就能切换，应用层、RPC 和前端都不需要改。
TOOL_CALL_MODE = ToolCallMode.NATIVE


def build_agent_runner(mode: ToolCallMode, *, models: ModelDirectory, calls: ModelCalls, events: ReasoningEvents,
                       tools: ToolCalls, observer: Observer, recorder: TurnRecorder, guidance: Guidance, max_turns: int,
                       tracing: bool) -> AgentRunner:
    """recorder 只用于原生工具调用，JSON 方式的过程不能用来训练工具调用。"""
    if mode is ToolCallMode.NATIVE:
        from infra.agents_sdk.runner import NativeAgentRunner
        return NativeAgentRunner(models, calls, events, tools, recorder, guidance, max_turns=max_turns, tracing=tracing)
    from infra.json_protocol.runner import JsonAgentRunner
    return JsonAgentRunner(models, calls, events, tools, observer, guidance, max_turns=max_turns)
