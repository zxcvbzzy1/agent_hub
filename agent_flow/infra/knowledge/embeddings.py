"""向量服务，使用 OpenAI 兼容的 /embeddings 接口。"""
from __future__ import annotations

import logging
from collections.abc import Sequence

import numpy as np
from openai import APIConnectionError, APIStatusError, APITimeoutError, AsyncOpenAI, OpenAIError, Timeout

from application.ports.knowledge import EmbeddingFailed

log = logging.getLogger(__name__)
TIMEOUT = 60
MAX_RETRIES = 3


class DisabledEmbedder:
    """没有配置向量服务，只用关键词检索。"""

    model = ""

    async def embed(self, texts: Sequence[str]) -> list[bytes]:
        raise EmbeddingFailed("没有配置向量服务")

    async def close(self) -> None:
        return None


class OpenAIEmbedder:
    def __init__(self, base_url: str, model: str, api_key: str, *, client: AsyncOpenAI | None = None):
        """client 只在测试时传入。"""
        self._name = model
        # 不同服务上的同名模型不一定是同一个版本，所以标识里带上地址。
        self.model = f"{model}@{base_url.rstrip('/')}"
        # 本机的 Ollama 不需要密钥，但客户端要求必须填写。
        self._client = client or AsyncOpenAI(base_url=base_url, api_key=api_key or "none", max_retries=MAX_RETRIES,
                                             timeout=Timeout(TIMEOUT, connect=10))

    async def embed(self, texts: Sequence[str]) -> list[bytes]:
        try:
            response = await self._client.embeddings.create(model=self._name, input=list(texts), encoding_format="float")
        except OpenAIError as exc:
            log.warning("Embedding request failed: %s", type(exc).__name__)
            raise EmbeddingFailed(_reason(exc)) from exc
        rows = sorted(response.data or [], key=lambda item: item.index)
        if len(rows) != len(texts):
            raise EmbeddingFailed("向量服务返回的数量不对")
        try:
            vectors = np.array([row.embedding for row in rows], dtype=np.float32)
        except (TypeError, ValueError) as exc:
            raise EmbeddingFailed("向量服务返回的内容无法识别") from exc
        if vectors.ndim != 2 or not vectors.shape[1] or not np.isfinite(vectors).all():
            raise EmbeddingFailed("向量服务返回的内容无法识别")
        lengths = np.linalg.norm(vectors, axis=1, keepdims=True)
        return [row.tobytes() for row in vectors / np.where(lengths == 0, 1, lengths)]

    async def close(self) -> None:
        await self._client.close()


def _reason(error: OpenAIError) -> str:
    """给用户看的说明，不包含服务端返回的正文。"""
    if isinstance(error, APITimeoutError):
        return "向量服务响应超时"
    if isinstance(error, APIStatusError):
        hint = {401: "，请检查 api_key", 403: "，请检查 api_key", 404: "，请检查 base_url 和 model",
                429: "，请求太频繁或额度不足"}.get(error.status_code, "")
        return f"向量服务返回 HTTP {error.status_code}{hint}"
    if isinstance(error, APIConnectionError):
        return "连接不上向量服务"
    return "向量服务调用失败"
