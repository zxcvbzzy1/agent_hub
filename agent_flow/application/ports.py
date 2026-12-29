"""应用层对外部能力的要求。实现放在 infra，由 bootstrap 或宿主装配后传入。"""
from __future__ import annotations

from collections.abc import Awaitable, Callable
from typing import Any, Protocol

from domain.agent_base import AgentBase
from domain.tool import Tool

ContextPublisher = Callable[[str, dict[str, Any]], Awaitable[None]]
LLMWrapper = Callable[[Any, AgentBase, AgentBase], Any]
QuestionAsker = Callable[[AgentBase, list[dict[str, Any]]], Awaitable[dict[str, Any]]]
InvalidReplanHandler = Callable[[AgentBase, Any, Any], Awaitable[str]]


class DocumentStore(Protocol):
    """按集合读写文档。查询条件沿用现有的 MongoDB 写法。"""

    def insert_one(self, collection: str, document: dict[str, Any]) -> dict[str, Any]: ...

    def find_one(self, collection: str, query: dict[str, Any]) -> dict[str, Any] | None: ...

    def find_many(
        self, collection: str, query: dict[str, Any] | None = None,
        sort: list[tuple[str, int]] | None = None, limit: int | None = None,
        projection: dict[str, Any] | None = None, skip: int = 0,
    ) -> list[dict[str, Any]]: ...

    def update_one(
        self, collection: str, query: dict[str, Any], updates: dict[str, Any], upsert: bool = False,
    ) -> dict[str, Any] | None: ...

    def update_operators(
        self, collection: str, query: dict[str, Any], operators: dict[str, Any], *, upsert: bool = False,
    ) -> dict[str, Any] | None: ...

    def delete_one(self, collection: str, query: dict[str, Any]) -> int: ...

    def delete_many(self, collection: str, query: dict[str, Any]) -> int: ...


class ExecutionRuntime(Protocol):
    """跨进程的执行控制：占用、取消、人工确认，以及事件的实时传输和归档。"""

    cache: Any
    journal: Any
    redis_available: bool
    on_orphan: Callable[[dict[str, Any]], Awaitable[None]] | None
    on_health: Callable[[dict[str, Any]], Awaitable[None]] | None

    async def append(self, category: str, scope_id: str, event: dict[str, Any], *, durable: bool = False) -> Any: ...

    async def retry_redis(self, operation: Callable[[], Awaitable[Any]], *, revalidate: bool = False) -> Any: ...

    def redis_failed(self) -> None: ...

    async def claim(self, kind: str, target_id: str, fields: dict[str, Any]) -> bool: ...

    async def get_state(self, kind: str, target_id: str) -> dict[str, Any] | None: ...

    async def put_state(self, kind: str, target_id: str, changes: dict[str, Any]) -> dict[str, Any] | None: ...

    async def request_cancel(self, kind: str, target_id: str) -> dict[str, Any] | None: ...

    async def save_confirmation(self, item: dict[str, Any]) -> Any: ...

    async def get_confirmation(self, confirmation_id: str) -> dict[str, Any] | None: ...

    async def confirmations(self, run_id: str) -> list[dict[str, Any]]: ...


class LLMClient(Protocol):
    model: str
    max_tokens: int
    context_window: int


class ImageRuntime(Protocol):
    """在一次任务内读取、校验并缓存图片。"""

    def scope(self) -> Any: ...

    async def load(self, images: list[Any], work_path: str) -> Any: ...


class AgentCapabilities(Protocol):
    """智能体运行时需要的外部能力。"""

    vision_client: LLMClient

    def create_image_runtime(self, client: Any, resolve_upload: Callable[[str], Any]) -> ImageRuntime: ...

    def create_delegate_tool(
        self, *, text_llm: Any, vision_llm: Any, image_runtime: ImageRuntime | None,
        wrap_llm: LLMWrapper | None, publish_context: ContextPublisher | None,
    ) -> Any: ...

    def bind_context(self, agent: AgentBase, publish: ContextPublisher | None = None) -> None: ...

    async def ask_question(self, agent: AgentBase, questions: list[dict[str, Any]]) -> dict[str, Any]: ...


class ToolCatalog(Protocol):
    """工具的加载和登记。工具定义在 domain.tool，执行方式由实现决定。"""

    def load_builtin(self) -> None: ...

    def configure_bash(self, *, danger_policy: str | None, auto_confirm: str | None) -> None: ...

    def register(self, tool: Tool) -> None: ...

    def unregister(self, name: str) -> None: ...

    def event_names(self, name: str) -> list[str]: ...
