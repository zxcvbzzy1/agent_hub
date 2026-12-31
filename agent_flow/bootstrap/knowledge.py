"""装配知识库。"""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path

from application.knowledge.processing import KnowledgeProcessor
from application.knowledge.retrieval import KnowledgeRetriever
from application.knowledge.service import KnowledgeService
from application.ports.knowledge import Embedder
from bootstrap.settings import EmbeddingSettings
from infra.knowledge.embeddings import DisabledEmbedder, OpenAIEmbedder
from infra.knowledge.index import NumpyChunkIndex
from infra.knowledge.mongodb import MongoKnowledgeBases, MongoKnowledgeChunks, MongoKnowledgeDocuments
from infra.knowledge.parsing import SubprocessParser
from infra.persistence.mongodb import DocumentStore
from infra.storage.inputs import LocalFileStore


@dataclass(frozen=True)
class Knowledge:
    service: KnowledgeService
    processor: KnowledgeProcessor
    retriever: KnowledgeRetriever


def build_embedder(settings: EmbeddingSettings) -> Embedder:
    if not settings.base_url:
        return DisabledEmbedder()
    return OpenAIEmbedder(settings.base_url, settings.model, settings.api_key)


def build_knowledge(embedder: Embedder, store: DocumentStore, root: Path) -> Knowledge:
    documents, chunks = MongoKnowledgeDocuments(store), MongoKnowledgeChunks(store)
    files, parser = LocalFileStore(root), SubprocessParser()
    processor = KnowledgeProcessor(documents, chunks, files, parser, embedder)
    return Knowledge(
        KnowledgeService(MongoKnowledgeBases(store), documents, chunks, files, parser, processor.submit),
        processor, KnowledgeRetriever(documents, chunks, embedder, NumpyChunkIndex))
