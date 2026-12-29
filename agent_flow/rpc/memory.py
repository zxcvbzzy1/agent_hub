"""长期记忆的查看和管理。"""
from __future__ import annotations

import asyncio
from typing import Any

import grpc

from application.memory.management import MemoryManagementService
from domain.memory.long.processing import ProcessingConfig
from domain.memory.long.settings import RetrievalSettings
from gen.agentflow.v1 import memory_pb2, memory_pb2_grpc
from rpc.convert import plain, struct

Context = grpc.aio.ServicerContext


def _config(kind: type, values: dict[str, Any]) -> Any:
    try:
        return kind(**values)
    except TypeError as exc:
        raise ValueError(f"设置里有不支持的字段或类型：{exc}") from exc


class MemoryServicer(memory_pb2_grpc.MemoryServiceServicer):
    def __init__(self, memory: MemoryManagementService):
        self._memory = memory

    async def ListMemories(self, request: memory_pb2.ListMemoriesRequest,
                           context: Context) -> memory_pb2.ListMemoriesResponse:
        return memory_pb2.ListMemoriesResponse(result=struct(await asyncio.to_thread(
            self._memory.list_blocks, request.user_id, q=request.query, status=request.status or "active",
            conversation_id=request.conversation_id, page=request.page or 1, page_size=request.page_size or 20)))

    async def GetMemory(self, request: memory_pb2.GetMemoryRequest, context: Context) -> memory_pb2.GetMemoryResponse:
        return memory_pb2.GetMemoryResponse(result=struct(await asyncio.to_thread(
            self._memory.block_detail, request.user_id, request.block_id)))

    async def DeleteMemory(self, request: memory_pb2.DeleteMemoryRequest,
                           context: Context) -> memory_pb2.DeleteMemoryResponse:
        return memory_pb2.DeleteMemoryResponse(result=struct(await asyncio.to_thread(
            self._memory.delete_block, request.user_id, request.block_id)))

    async def GetMemorySource(self, request: memory_pb2.GetMemorySourceRequest,
                              context: Context) -> memory_pb2.GetMemorySourceResponse:
        return memory_pb2.GetMemorySourceResponse(result=struct(await asyncio.to_thread(
            self._memory.source_detail, request.user_id, request.source_id)))

    async def GetMemoryDocument(self, request: memory_pb2.GetMemoryDocumentRequest,
                                context: Context) -> memory_pb2.GetMemoryDocumentResponse:
        return memory_pb2.GetMemoryDocumentResponse(result=struct(await asyncio.to_thread(
            self._memory.document, request.user_id)))

    async def ListMemoryConversations(self, request: memory_pb2.ListMemoryConversationsRequest,
                                      context: Context) -> memory_pb2.ListMemoryConversationsResponse:
        return memory_pb2.ListMemoryConversationsResponse(conversation_ids=await asyncio.to_thread(
            self._memory.conversations, request.user_id))

    async def GetRetrievalSettings(self, request: memory_pb2.GetRetrievalSettingsRequest,
                                   context: Context) -> memory_pb2.GetRetrievalSettingsResponse:
        return memory_pb2.GetRetrievalSettingsResponse(result=struct(await asyncio.to_thread(
            self._memory.settings, request.user_id)))

    async def UpdateRetrievalSettings(self, request: memory_pb2.UpdateRetrievalSettingsRequest,
                                      context: Context) -> memory_pb2.UpdateRetrievalSettingsResponse:
        config = _config(RetrievalSettings, plain(request.settings))
        return memory_pb2.UpdateRetrievalSettingsResponse(result=struct(await asyncio.to_thread(
            self._memory.save_settings, request.user_id, config)))

    async def TestRecall(self, request: memory_pb2.TestRecallRequest,
                         context: Context) -> memory_pb2.TestRecallResponse:
        config = _config(RetrievalSettings, plain(request.settings)) if request.HasField("settings") else None
        return memory_pb2.TestRecallResponse(result=struct(await asyncio.to_thread(
            self._memory.recall_test, request.user_id, request.query, config)))

    async def GetProcessingSettings(self, request: memory_pb2.GetProcessingSettingsRequest,
                                    context: Context) -> memory_pb2.GetProcessingSettingsResponse:
        return memory_pb2.GetProcessingSettingsResponse(result=struct(await asyncio.to_thread(
            self._memory.processing_settings, request.user_id)))

    async def UpdateProcessingSettings(self, request: memory_pb2.UpdateProcessingSettingsRequest,
                                       context: Context) -> memory_pb2.UpdateProcessingSettingsResponse:
        config = _config(ProcessingConfig, plain(request.settings))
        return memory_pb2.UpdateProcessingSettingsResponse(result=struct(await asyncio.to_thread(
            self._memory.save_processing_settings, request.user_id, config)))

    async def ListMemoryBatches(self, request: memory_pb2.ListMemoryBatchesRequest,
                                context: Context) -> memory_pb2.ListMemoryBatchesResponse:
        return memory_pb2.ListMemoryBatchesResponse(result=struct(await asyncio.to_thread(
            self._memory.batches, request.user_id, request.page or 1, request.page_size or 20)))

    async def GetMemoryBatch(self, request: memory_pb2.GetMemoryBatchRequest,
                             context: Context) -> memory_pb2.GetMemoryBatchResponse:
        return memory_pb2.GetMemoryBatchResponse(result=struct(await asyncio.to_thread(
            self._memory.batch_detail, request.user_id, request.batch_id)))

    async def RetryMemoryBatch(self, request: memory_pb2.RetryMemoryBatchRequest,
                               context: Context) -> memory_pb2.RetryMemoryBatchResponse:
        return memory_pb2.RetryMemoryBatchResponse(result=struct(await asyncio.to_thread(
            self._memory.retry_batch, request.user_id, request.batch_id)))

    async def DeleteMemoryBatch(self, request: memory_pb2.DeleteMemoryBatchRequest,
                                context: Context) -> memory_pb2.DeleteMemoryBatchResponse:
        return memory_pb2.DeleteMemoryBatchResponse(result=struct(await asyncio.to_thread(
            self._memory.delete_batch, request.user_id, request.batch_id)))
