"""模型服务的连接，以及统一的超时和重试。两种工具调用方式都经过这里。"""
from __future__ import annotations

import asyncio
import logging
import math
import time
import uuid
from collections.abc import AsyncIterator, Callable
from contextlib import aclosing
from dataclasses import dataclass
from typing import Any, Literal

import httpx
from openai import APIConnectionError, APIStatusError, AsyncOpenAI

from application.ports.metrics import CallMetrics
from application.ports.runtime import RuntimeUnavailable

log = logging.getLogger(__name__)
Progress = Callable[[dict[str, Any]], None]
# body 是会展示给用户的内容，progress 只表示模型仍在工作。
Fragment = Literal["body", "progress"] | None


@dataclass(frozen=True)
class CallPolicy:
    connect_timeout: float = 10
    first_output_timeout: float = 180
    idle_timeout: float = 90
    total_timeout: float = 900
    max_retries: int = 3
    retry_delay: float = 10
    backoff: float = 1.5

    def __post_init__(self):
        for name in ("connect_timeout", "first_output_timeout", "idle_timeout", "total_timeout", "retry_delay", "backoff"):
            value = getattr(self, name)
            if not math.isfinite(value) or value <= 0:
                raise ValueError(f"{name} 必须为正数")
        if not isinstance(self.max_retries, int) or self.max_retries < 0:
            raise ValueError("max_retries 必须为非负整数")


class GatewayTimeout(TimeoutError):
    def __init__(self, stage: str):
        self.stage = stage
        super().__init__({"first_output": "等待模型有效输出超时", "idle": "模型流连续无有效片段",
                          "total": "模型调用总预算耗尽"}[stage])


@dataclass(frozen=True)
class ModelEndpoint:
    model: str
    base_url: str
    api_key: str
    max_tokens: int = 131072
    context_window: int = 131072

    def __post_init__(self):
        if self.max_tokens <= 0 or self.context_window <= 0:
            raise ValueError("max_tokens 和 context_window 必须为正数")


def _retryable(error: Exception) -> bool:
    if isinstance(error, APIStatusError):
        override = error.response.headers.get("x-should-retry")
        if override in {"true", "false"}:
            return override == "true"
        return error.status_code in {408, 409, 429} or error.status_code >= 500
    return isinstance(error, (APIConnectionError, httpx.TransportError, GatewayTimeout))


def _failure(error: Exception | None) -> tuple[str, str]:
    """给界面看的错误码和说明，不包含服务端返回的正文。"""
    if error is None:
        return "", ""
    if isinstance(error, GatewayTimeout):
        return f"{error.stage}_timeout", str(error)
    if isinstance(error, APIStatusError):
        return f"http_{error.status_code}", f"网关返回 HTTP {error.status_code}"
    if isinstance(error, (APIConnectionError, httpx.TransportError)):
        return "connection_error", "模型网关连接异常"
    return "gateway_error", f"模型调用异常（{type(error).__name__}）"


def record_usage(metrics: CallMetrics, usage: Any) -> None:
    """记录服务端返回的用量。没有返回缓存命中数量时保留 None，和没有命中区分开。"""
    if usage is None:
        return
    details = getattr(usage, "prompt_tokens_details", None)
    cached = getattr(details, "cached_tokens", None)
    if cached is None:
        cached = getattr(usage, "prompt_cache_hit_tokens", None)  # DeepSeek 的另一种写法
    metrics.prompt_tokens, metrics.output_tokens = usage.prompt_tokens, usage.completion_tokens
    metrics.cached_tokens = cached


class ModelGateway:
    def __init__(self, endpoint: ModelEndpoint, policy: CallPolicy | None = None, *,
                 client: AsyncOpenAI | None = None):
        self.endpoint, self.policy = endpoint, policy or CallPolicy()
        self.model, self.max_tokens = endpoint.model, endpoint.max_tokens
        self.context_window = endpoint.context_window
        self._client = client
        self._clock, self._sleep = time.monotonic, asyncio.sleep

    def ready(self) -> bool:
        return self._client is not None or bool(self.endpoint.api_key)

    @property
    def client(self) -> AsyncOpenAI:
        if self._client is None:
            if not self.endpoint.api_key:
                raise RuntimeUnavailable(f"没有配置模型 {self.model} 的 api_key，请检查 agent_flow.yaml")
            self._client = AsyncOpenAI(api_key=self.endpoint.api_key, base_url=self.endpoint.base_url)
        return self._client

    @property
    def request_client(self) -> AsyncOpenAI:
        """推理专用：重试和超时由这里统一控制，不影响文件上传的设置。"""
        connect = self.policy.connect_timeout
        return self.client.with_options(max_retries=0, timeout=httpx.Timeout(
            connect=connect, pool=connect, read=None, write=None))

    async def close(self) -> None:
        if self._client is not None:
            await self._client.close()

    # ── 普通文本补全 ─────────────────────────────────────────────

    async def stream_chat(self, messages: list[dict[str, Any]], *, max_tokens: int | None = None,
                          progress: Progress | None = None, metrics: CallMetrics | None = None,
                          call_id: str = "") -> AsyncIterator[str]:
        metrics = metrics or CallMetrics()

        async def open_stream():
            stream = await self.request_client.chat.completions.create(
                model=self.model, messages=messages, max_tokens=max_tokens or self.max_tokens, stream=True,
                stream_options={"include_usage": True}, extra_body={"reasoning_split": True})
            try:
                async for chunk in stream:
                    record_usage(metrics, chunk.usage)
                    yield chunk
            finally:
                await asyncio.wait_for(stream.close(), 5)

        def classify(chunk: Any) -> Fragment:
            if not chunk.choices:
                return None  # 例如只有用量的片段，不算推理进展。
            delta = chunk.choices[0].delta
            return "body" if delta.content else "progress" if getattr(delta, "reasoning_content", None) else None

        attempts = self.attempts(open_stream, classify, progress=progress, metrics=metrics, call_id=call_id)
        async with aclosing(attempts) as chunks:
            async for chunk in chunks:
                if classify(chunk) == "body":
                    yield chunk.choices[0].delta.content

    async def chat(self, messages: list[dict[str, Any]], *, max_tokens: int | None = None) -> str:
        return "".join([part async for part in self.stream_chat(messages, max_tokens=max_tokens)])

    # ── 超时和重试 ───────────────────────────────────────────────

    async def attempts(self, open_stream: Callable[[], AsyncIterator[Any]], classify: Callable[[Any], Fragment], *,
                       progress: Progress | None = None, metrics: CallMetrics | None = None,
                       call_id: str = "") -> AsyncIterator[Any]:
        """只在出现正文之前重试，正文开始后失败直接抛出，不会重复执行工具。

        正文之前的片段先留着，确定这次请求有效后再一起交给调用方。
        """
        run = _Attempts(self, progress, metrics or CallMetrics(), call_id or str(uuid.uuid4()))
        for attempt in range(1, self.policy.max_retries + 2):
            run.begin(attempt)
            pending: list[Any] | None = []
            error: Exception | None = None
            stream = open_stream()
            try:
                while True:
                    try:
                        item = await run.before(stream.__anext__)
                    except StopAsyncIteration:
                        for held in pending or []:
                            yield held
                        return
                    kind = classify(item)
                    if kind:
                        run.effective(kind)
                    if pending is not None:
                        pending.append(item)
                        if kind != "body":
                            continue
                        held_items, pending = pending, None
                        for held in held_items:
                            yield held
                        continue
                    yield item
            except Exception as exc:
                error = exc
            finally:
                await run.close(stream)
            await run.retry_or_raise(error, body_started=pending is None)


class _Attempts:
    """一次调用的计时、状态上报和重试判断。"""

    def __init__(self, gateway: ModelGateway, progress: Progress | None, metrics: CallMetrics, call_id: str):
        self._gateway, self._progress, self._metrics, self._call_id = gateway, progress, metrics, call_id
        self._policy = gateway.policy
        self._started = gateway._clock()
        self._total_deadline = self._started + self._policy.total_timeout
        self._attempt, self._stage, self._deadline, self._sent = 0, "first_output", 0.0, self._started

    def begin(self, attempt: int) -> None:
        self._attempt, self._stage = attempt, "first_output"
        self._sent = self._gateway._clock()
        self._deadline = self._sent + self._policy.first_output_timeout
        self._metrics.restart()
        self._report("waiting")

    def effective(self, kind: Fragment) -> None:
        now = self._gateway._clock()
        self._metrics.received((now - self._sent) * 1000, body=kind == "body")
        self._stage = "idle"
        self._deadline = now + self._policy.idle_timeout

    async def before(self, operation: Callable[[], Any], *, total_only: bool = False) -> Any:
        clock = self._gateway._clock
        deadline = self._total_deadline if total_only else min(self._deadline, self._total_deadline)
        remaining = deadline - clock()
        if remaining <= 0:
            raise GatewayTimeout("total" if total_only or clock() >= self._total_deadline else self._stage)
        try:
            return await asyncio.wait_for(operation(), remaining)
        except TimeoutError as exc:
            raise GatewayTimeout("total" if total_only or clock() >= self._total_deadline else self._stage) from exc

    async def close(self, stream: Any) -> None:
        try:
            await stream.aclose()
        except Exception:
            log.warning("Could not close model response stream", exc_info=True)

    async def retry_or_raise(self, error: Exception, *, body_started: bool) -> None:
        """等待后返回表示可以重试，否则抛出原来的错误。"""
        expired = self._gateway._clock() >= self._total_deadline
        if body_started or expired or not _retryable(error) or self._attempt > self._policy.max_retries:
            self._report("failed", error)
            raise error
        delay = self._policy.retry_delay * self._policy.backoff ** (self._attempt - 1)
        self._report("retrying", error, delay)
        try:
            await self.before(lambda: self._gateway._sleep(delay), total_only=True)
            if self._gateway._clock() >= self._total_deadline:
                raise GatewayTimeout("total")
        except GatewayTimeout as exc:
            self._report("failed", exc)
            raise

    def _report(self, status: str, error: Exception | None = None, delay: float = 0) -> None:
        code, reason = _failure(error)
        attempts, elapsed = self._policy.max_retries + 1, max(0.0, self._gateway._clock() - self._started)
        log.log(logging.WARNING if error else logging.INFO,
                "Model gateway call=%s model=%s status=%s attempt=%s/%s elapsed=%.3f error=%s",
                self._call_id, self._gateway.model, status, self._attempt, attempts, elapsed, code)
        if self._progress is None:
            return
        try:
            self._progress({"status": status, "attempt": self._attempt, "max_attempts": attempts, "retry_delay": delay,
                            "elapsed_seconds": elapsed, "error_code": code, "reason": reason})
        except Exception:
            log.warning("Model progress callback failed call=%s", self._call_id, exc_info=True)
