"""把运行过程记录到 Langfuse。在后台发送，出错只记日志，不影响任务。"""
from __future__ import annotations

import logging
from collections.abc import Callable, Iterable, Iterator
from contextlib import AbstractContextManager, contextmanager
from typing import Any

from langfuse import Langfuse, propagate_attributes
from openinference.instrumentation import TraceConfig
from openinference.instrumentation.openai_agents import OpenAIAgentsInstrumentor
from opentelemetry.sdk.trace import TracerProvider

from domain.agent.agent import Agent
from infra.observability.masking import SpanMask
from infra.observability.null import NullSpan

log = logging.getLogger(__name__)


class LangfuseSpan:
    def __init__(self, observation: Any):
        self._observation = observation

    def finish(self, output: Any = None, *, success: bool = True, usage: dict[str, int] | None = None) -> None:
        self._update(output=output, level=None if success else "ERROR", **({"usage_details": usage} if usage else {}))

    def fail(self, error: BaseException) -> None:
        self._update(level="ERROR", status_message=type(error).__name__)

    def _update(self, **values: Any) -> None:
        try:
            self._observation.update(**values)
        except Exception:
            log.warning("Could not update monitoring data", exc_info=True)


class LangfuseObserver:
    def __init__(self, *, base_url: str, public_key: str, secret_key: str, environment: str, metadata_only: bool,
                 automatic: bool, secrets: Iterable[str] = ()):
        """automatic 表示智能体、模型和工具由 SDK 插件记录，这里只补上插件看不到的部分。"""
        self._automatic = automatic
        # 使用单独的 provider，不影响进程里其他的 OpenTelemetry 设置。
        self._provider = TracerProvider()
        self._client = Langfuse(
            base_url=base_url, public_key=public_key, secret_key=secret_key, environment=environment,
            tracer_provider=self._provider, should_export_span=lambda _: True,
            mask_otel_spans=SpanMask(metadata_only=metadata_only, secrets=[secret_key, *secrets]))
        self._instrumentor = OpenAIAgentsInstrumentor() if automatic else None
        if self._instrumentor is not None:
            self._instrumentor.instrument(tracer_provider=self._provider, exclusive_processor=True, config=TraceConfig(
                hide_inputs=metadata_only, hide_outputs=metadata_only, hide_llm_tools=metadata_only))

    @contextmanager
    def run(self, record: dict[str, Any]) -> Iterator[Any]:
        run_id = record["run_id"]
        scope = record.get("memory_scope") or {}

        @contextmanager
        def open_run():
            with propagate_attributes(user_id=record.get("owner_id") or None,
                                      session_id=scope.get("conversation_id") or None, trace_name="agent_run"):
                with self._client.start_as_current_observation(
                        trace_context={"trace_id": self._client.create_trace_id(seed=run_id)}, name="agent_run",
                        as_type="chain", input=record.get("prompt"),
                        metadata={"run_id": run_id, "mode": record.get("mode", "")}) as observation:
                    yield observation

        with self._observe(open_run) as span:
            yield span

    def agent(self, agent: Agent, phase: str) -> AbstractContextManager[Any]:
        return self._manual(name=agent.name, as_type="agent", input=agent.states.get("prompt"),
                            metadata={**agent.identity(), "phase": phase})

    def tool(self, agent: Agent, name: str, arguments: dict[str, Any]) -> AbstractContextManager[Any]:
        return self._manual(name=name, as_type="tool", input=arguments, metadata={"agent_id": agent.id})

    def generation(self, agent: Agent, role: str, model: str,
                   messages: list[dict[str, Any]]) -> AbstractContextManager[Any]:
        """插件只记录 SDK 发起的调用，所以摘要和总结始终在这里记录。"""
        return self._observe(lambda: self._client.start_as_current_observation(
            name=role, as_type="generation", model=model, input=messages, metadata={"agent_id": agent.id}))

    def _manual(self, **values: Any) -> AbstractContextManager[Any]:
        if self._automatic:
            return _nothing()
        return self._observe(lambda: self._client.start_as_current_observation(**values))

    @contextmanager
    def _observe(self, start: Callable[[], AbstractContextManager[Any]]) -> Iterator[Any]:
        try:
            manager = start()
            span: Any = LangfuseSpan(manager.__enter__())
        except Exception:
            log.warning("Monitoring is unavailable", exc_info=True)
            yield NullSpan()
            return
        try:
            yield span
        except BaseException as exc:
            span.fail(exc)
            raise
        finally:
            try:
                manager.__exit__(None, None, None)
            except Exception:
                log.warning("Could not close monitoring span", exc_info=True)

    def close(self) -> None:
        try:
            if self._instrumentor is not None:
                self._instrumentor.uninstrument()
            self._client.shutdown()
        except Exception:
            log.warning("Could not send remaining monitoring data", exc_info=True)


@contextmanager
def _nothing() -> Iterator[NullSpan]:
    yield NullSpan()
