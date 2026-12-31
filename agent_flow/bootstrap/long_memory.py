"""装配长期记忆服务。"""
from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path

from redis import Redis

from application.memory.documents import MemoryDocumentService
from application.memory.processing import MemoryProcessingService
from application.memory.service import LongTermMemoryService
from bootstrap.models import build_extractor
from bootstrap.settings import Settings
from domain.memory.long.chunking import EstimatedTokenCounter
from infra.jev import JevClient
from infra.memory.documents import MongoMemoryDocuments
from infra.memory.files import MarkdownSourceFiles
from infra.memory.jev import JevClassifier
from infra.memory.mongodb import MongoMemoryRepository
from infra.memory.processing import MemoryProcessingRepository
from infra.memory.settings import MongoMemorySettings
from infra.persistence.mongodb import DocumentStore


@dataclass(frozen=True)
class LongMemory:
    service: LongTermMemoryService
    documents: MemoryDocumentService
    processing: MemoryProcessingService


def build_long_memory(settings: Settings, store: DocumentStore, preferences: MongoMemorySettings,
                      root: Path) -> LongMemory:
    config, extractor = settings.memory, build_extractor(settings.memory, settings.llm)
    memories, files, counter = MongoMemoryRepository(store), MarkdownSourceFiles(root), EstimatedTokenCounter()
    # 批次处理在线程里运行，所以使用同步客户端。
    redis = Redis.from_url(settings.redis.url, decode_responses=True, socket_connect_timeout=5, socket_timeout=5)
    batches = MemoryProcessingRepository(store, preferences, redis, settings.redis.key_prefix)
    documents = MemoryDocumentService(
        memories, MongoMemoryDocuments(store, files), extractor, batches, counter,
        input_budget=config.document_input_budget, token_budget=config.document_token_budget)
    service = LongTermMemoryService(memories, files, counter=counter, settings_loader=preferences.retrieval,
                                    processing_settings=batches.settings, documents=documents)
    processing = MemoryProcessingService(
        service, batches, JevClassifier(JevClient(config.typesafe_api_key, config.jev_model)), extractor,
        input_budget=config.extraction_input_budget)
    return LongMemory(service, documents, processing)
