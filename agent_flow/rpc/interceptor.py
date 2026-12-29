"""所有调用共用的处理：检查服务令牌，并把业务错误转换成 gRPC 状态。"""
from __future__ import annotations

import hmac
import logging
from collections.abc import Awaitable, Callable
from typing import Any, NoReturn

import grpc
from google.protobuf.message import Message

from application.ports.files import FileConflict
from application.ports.runtime import RuntimeUnavailable
from domain.errors import StateConflict

log = logging.getLogger(__name__)
HEALTH_PREFIX = "/grpc.health.v1.Health/"
CONFLICT_METADATA = "x-current-sha256"
Handler = grpc.RpcMethodHandler


class ServiceInterceptor(grpc.aio.ServerInterceptor):
    def __init__(self, token: str, unavailable: tuple[type[Exception], ...] = ()):
        """unavailable 是数据库等外部服务不可用时的错误类型，由装配层提供。"""
        self._expected = f"Bearer {token}".encode()
        self._unavailable = (RuntimeUnavailable, *unavailable)

    async def intercept_service(self, continuation: Callable[[grpc.HandlerCallDetails], Awaitable[Handler]],
                                details: grpc.HandlerCallDetails) -> Handler:
        handler = await continuation(details)
        # 健康检查只返回服务是否可用，不需要令牌。
        if handler is None or details.method.startswith(HEALTH_PREFIX):
            return handler
        metadata = dict(details.invocation_metadata or ())
        allowed = hmac.compare_digest(str(metadata.get("authorization", "")).encode(), self._expected)
        return self._streaming(handler, allowed) if handler.response_streaming else self._unary(handler, allowed)

    def _unary(self, handler: Handler, allowed: bool) -> Handler:
        call = handler.stream_unary if handler.request_streaming else handler.unary_unary

        async def invoke(request: Any, context: grpc.aio.ServicerContext) -> Message:
            await _authorize(context, allowed)
            try:
                return await call(request, context)
            except Exception as exc:
                await self._abort(context, exc)
        build = grpc.stream_unary_rpc_method_handler if handler.request_streaming else grpc.unary_unary_rpc_method_handler
        return build(invoke, handler.request_deserializer, handler.response_serializer)

    def _streaming(self, handler: Handler, allowed: bool) -> Handler:
        call = handler.stream_stream if handler.request_streaming else handler.unary_stream

        async def invoke(request: Any, context: grpc.aio.ServicerContext):
            await _authorize(context, allowed)
            try:
                async for item in call(request, context):
                    yield item
            except Exception as exc:
                await self._abort(context, exc)
        build = grpc.stream_stream_rpc_method_handler if handler.request_streaming else grpc.unary_stream_rpc_method_handler
        return build(invoke, handler.request_deserializer, handler.response_serializer)

    async def _abort(self, context: grpc.aio.ServicerContext, exc: Exception) -> NoReturn:
        if isinstance(exc, grpc.aio.AbortError):
            raise exc
        code, message = self._status(exc)
        trailing = ((CONFLICT_METADATA, exc.current_sha256),) if isinstance(exc, FileConflict) else ()
        await context.abort(code, message, trailing)

    def _status(self, exc: Exception) -> tuple[grpc.StatusCode, str]:
        message = str(exc.args[0]) if exc.args else type(exc).__name__
        if isinstance(exc, (StateConflict, FileConflict)):
            return grpc.StatusCode.FAILED_PRECONDITION, message
        if isinstance(exc, (KeyError, FileNotFoundError)):
            return grpc.StatusCode.NOT_FOUND, message if isinstance(exc, KeyError) else "文件不存在"
        if isinstance(exc, ValueError):
            return grpc.StatusCode.INVALID_ARGUMENT, message
        if isinstance(exc, TimeoutError):
            return grpc.StatusCode.DEADLINE_EXCEEDED, "处理超时，请重试"
        if isinstance(exc, self._unavailable):
            log.warning("Dependency unavailable", exc_info=exc)
            return grpc.StatusCode.UNAVAILABLE, message if isinstance(exc, RuntimeUnavailable) else "依赖的服务暂时不可用，请稍后重试"
        log.error("Unexpected RPC error", exc_info=exc)
        return grpc.StatusCode.INTERNAL, "agent_flow 内部错误"


async def _authorize(context: grpc.aio.ServicerContext, allowed: bool) -> None:
    if not allowed:
        await context.abort(grpc.StatusCode.UNAUTHENTICATED, "服务令牌无效")
