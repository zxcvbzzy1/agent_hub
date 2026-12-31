"""知识库：管理、上传、下载和检索。"""
from __future__ import annotations

import asyncio
from collections.abc import AsyncIterator, Iterator
from pathlib import Path
from typing import Any

import grpc

from application.knowledge.retrieval import KnowledgeRetriever
from application.knowledge.service import MAX_FILE_BYTES, KnowledgeService
from gen.agentflow.v1 import knowledge_pb2 as pb
from gen.agentflow.v1 import knowledge_pb2_grpc
from rpc.convert import timestamp
from rpc.transfer import receive_file, receive_header, send_chunks

Context = grpc.aio.ServicerContext
CHUNK_BYTES = 256 * 1024
STATUSES = {name: pb.KnowledgeDocumentStatus.Value(f"KNOWLEDGE_DOCUMENT_STATUS_{name.upper()}")
            for name in ("waiting", "parsing", "embedding", "ready", "failed")}


def base_message(record: dict[str, Any]) -> pb.KnowledgeBase:
    return pb.KnowledgeBase(
        base_id=record["base_id"], name=record["name"], description=record["description"],
        document_count=record["document_count"], ready_count=record["ready_count"], size=record["size"],
        created_at=timestamp(record["created_at"]), updated_at=timestamp(record["updated_at"]))


def document_message(record: dict[str, Any]) -> pb.KnowledgeDocument:
    return pb.KnowledgeDocument(
        document_id=record["document_id"], base_id=record["base_id"], name=record["name"], size=record["size"],
        status=STATUSES[record["status"]], error=record["error"], embedding_error=record["embedding_error"],
        chunk_count=record["chunk_count"], page_count=record["page_count"], created_at=timestamp(record["created_at"]),
        updated_at=timestamp(record["updated_at"]))


def chunk_message(chunk: dict[str, Any]) -> pb.KnowledgeChunk:
    return pb.KnowledgeChunk(position=chunk["position"], heading=chunk["heading"], page=chunk["page"], text=chunk["text"])


def hit_message(hit: dict[str, Any]) -> pb.KnowledgeHit:
    return pb.KnowledgeHit(
        base_id=hit["base_id"], document_id=hit["document_id"], document_name=hit["document_name"],
        chunk=chunk_message(hit["chunk"]), keyword_score=hit["keyword_score"] or 0, similarity=hit["similarity"] or 0,
        by_keyword=hit["keyword_score"] is not None, by_vector=hit["similarity"] is not None)


def _read(path: Path) -> Iterator[bytes]:
    with path.open("rb") as stream:
        while chunk := stream.read(CHUNK_BYTES):
            yield chunk


class KnowledgeServicer(knowledge_pb2_grpc.KnowledgeServiceServicer):
    def __init__(self, knowledge: KnowledgeService, retriever: KnowledgeRetriever):
        self._knowledge, self._retriever = knowledge, retriever

    # ── 知识库 ───────────────────────────────────────────────────

    async def ListKnowledgeBases(self, request: pb.ListKnowledgeBasesRequest,
                                 context: Context) -> pb.ListKnowledgeBasesResponse:
        items = await asyncio.to_thread(self._knowledge.list_bases, request.owner_id)
        return pb.ListKnowledgeBasesResponse(bases=map(base_message, items))

    async def CreateKnowledgeBase(self, request: pb.CreateKnowledgeBaseRequest,
                                  context: Context) -> pb.CreateKnowledgeBaseResponse:
        return pb.CreateKnowledgeBaseResponse(base=base_message(await asyncio.to_thread(
            self._knowledge.create_base, request.owner_id, request.name, request.description)))

    async def UpdateKnowledgeBase(self, request: pb.UpdateKnowledgeBaseRequest,
                                  context: Context) -> pb.UpdateKnowledgeBaseResponse:
        return pb.UpdateKnowledgeBaseResponse(base=base_message(await asyncio.to_thread(
            self._knowledge.update_base, request.owner_id, request.base_id,
            name=request.name if request.HasField("name") else None,
            description=request.description if request.HasField("description") else None)))

    async def DeleteKnowledgeBase(self, request: pb.DeleteKnowledgeBaseRequest,
                                  context: Context) -> pb.DeleteKnowledgeBaseResponse:
        await asyncio.to_thread(self._knowledge.delete_base, request.owner_id, request.base_id)
        return pb.DeleteKnowledgeBaseResponse()

    # ── 资料 ─────────────────────────────────────────────────────

    async def ListKnowledgeDocuments(self, request: pb.ListKnowledgeDocumentsRequest,
                                     context: Context) -> pb.ListKnowledgeDocumentsResponse:
        items = await asyncio.to_thread(self._knowledge.list_documents, request.owner_id, request.base_id)
        return pb.ListKnowledgeDocumentsResponse(documents=map(document_message, items))

    async def UploadKnowledgeDocument(self, request_iterator: AsyncIterator[pb.UploadKnowledgeDocumentRequest],
                                      context: Context) -> pb.UploadKnowledgeDocumentResponse:
        header = await receive_header(request_iterator)
        await asyncio.to_thread(self._knowledge.check_upload, header.owner_id, header.base_id, header.name)
        async with receive_file(request_iterator, self._knowledge.temporary, MAX_FILE_BYTES) as (path, digest):
            document, existed = await asyncio.to_thread(
                self._knowledge.add_document, header.owner_id, header.base_id, name=header.name, sha256=digest, source=path)
        return pb.UploadKnowledgeDocumentResponse(document=document_message(document), existed=existed)

    async def DeleteKnowledgeDocument(self, request: pb.DeleteKnowledgeDocumentRequest,
                                      context: Context) -> pb.DeleteKnowledgeDocumentResponse:
        await asyncio.to_thread(self._knowledge.delete_document, request.owner_id, request.base_id, request.document_id)
        return pb.DeleteKnowledgeDocumentResponse()

    async def RetryKnowledgeDocument(self, request: pb.RetryKnowledgeDocumentRequest,
                                     context: Context) -> pb.RetryKnowledgeDocumentResponse:
        return pb.RetryKnowledgeDocumentResponse(document=document_message(await asyncio.to_thread(
            self._knowledge.retry, request.owner_id, request.base_id, request.document_id)))

    async def ListKnowledgeChunks(self, request: pb.ListKnowledgeChunksRequest,
                                  context: Context) -> pb.ListKnowledgeChunksResponse:
        document, chunks = await asyncio.to_thread(
            self._knowledge.chunks, request.owner_id, request.base_id, request.document_id, request.start, request.limit)
        return pb.ListKnowledgeChunksResponse(document=document_message(document), chunks=map(chunk_message, chunks))

    async def DownloadKnowledgeDocument(self, request: pb.DownloadKnowledgeDocumentRequest,
                                        context: Context) -> AsyncIterator[pb.DownloadKnowledgeDocumentResponse]:
        document, path = await asyncio.to_thread(
            self._knowledge.original, request.owner_id, request.base_id, request.document_id)
        yield pb.DownloadKnowledgeDocumentResponse(document=document_message(document))
        async for chunk in send_chunks(_read(path)):
            yield pb.DownloadKnowledgeDocumentResponse(chunk=chunk)
        yield pb.DownloadKnowledgeDocumentResponse(sha256=document["sha256"])

    # ── 检索 ─────────────────────────────────────────────────────

    async def SearchKnowledge(self, request: pb.SearchKnowledgeRequest, context: Context) -> pb.SearchKnowledgeResponse:
        result = await self._retriever.search_records(request.owner_id, request.base_ids, request.query)
        return pb.SearchKnowledgeResponse(hits=map(hit_message, result["hits"]), notice=result["notice"])
