"""根据配置创建模型连接。"""
from __future__ import annotations

from bootstrap.settings import LlmSettings, MemorySettings, ProviderSettings
from infra.llm.gateway import ModelEndpoint, ModelGateway
from infra.llm.text_model import ModelDirectory
from infra.memory.extraction import LLMExtractionAdapter

CONTEXT_WINDOWS = {"deepseek": 1048576, "glm": 202752, "minimax": 204800}
DEFAULT_CONTEXT_WINDOW = 131072


def _endpoint(name: str, provider: ProviderSettings, model: str) -> ModelEndpoint:
    return ModelEndpoint(model, provider.base_url, provider.api_key, provider.max_tokens,
                         provider.context_window or CONTEXT_WINDOWS.get(name, DEFAULT_CONTEXT_WINDOW))


def build_models(settings: LlmSettings) -> ModelDirectory:
    provider = settings.selected()
    text = ModelGateway(_endpoint(settings.default, provider, provider.model))
    if not provider.vision_model or provider.vision_model == provider.model:
        return ModelDirectory(text, text)
    return ModelDirectory(text, ModelGateway(_endpoint(settings.default, provider, provider.vision_model)))


def build_extractor(memory: MemorySettings, llm: LlmSettings) -> LLMExtractionAdapter:
    provider = llm.selected()
    return LLMExtractionAdapter(model=memory.model or provider.model, base_url=memory.base_url or provider.base_url,
                                api_key=memory.api_key or provider.api_key, max_tokens=provider.max_tokens)
