"""application.ports.AgentCapabilities 的默认实现。"""
from __future__ import annotations

from infra.config import vlm_client
from infra.context import runtime as context_runtime
from infra.LLM.images import ImageRuntime
from infra.tool.builtin.delegate_agent import DelegateAgentTool


class NativeAgentCapabilities:
    def __init__(self, vision_client=None):
        self.vision_client = vision_client if vision_client is not None else vlm_client

    def create_image_runtime(self, client, resolve_upload):
        return ImageRuntime(client, resolve_upload=resolve_upload)

    def create_delegate_tool(self, *, text_llm, vision_llm, image_runtime, wrap_llm, publish_context):
        return DelegateAgentTool(text_llm=text_llm, vision_llm=vision_llm, image_runtime=image_runtime,
                                 wrap_llm=wrap_llm, publish_context=publish_context)

    def bind_context(self, agent, publish=None):
        context_runtime.bind_context_runtime(agent, publish=publish)

    async def ask_question(self, agent, questions):
        return await context_runtime.request_agent_question(agent, questions)
