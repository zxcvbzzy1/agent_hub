"""装配长期记忆服务。"""
from __future__ import annotations

import os
from collections.abc import Callable
from pathlib import Path

from application.services.long_memory import LongTermMemoryService
from application.services.memory_commands import MemoryCommandService
from application.services.memory_documents import MemoryDocumentService
from application.services.memory_processing import MemoryProcessingService
from domain.runtime_hooks import register_memory_commands
from infra.config import llm_client
from infra.memory.documents import MongoMemoryDocuments
from infra.memory.extraction import LLMExtractionAdapter
from infra.memory.files import MarkdownSourceFiles
from infra.memory.jev import JevClassifier
from infra.memory.mongodb import MongoMemoryRepository
from infra.memory.processing import MemoryProcessingRepository


def build_long_memory(store, root: str | Path, *,
                      settings_loader: Callable[[str], dict | None] | None = None, runtime=None) -> LongTermMemoryService:
    """Assemble the memory service for the native API or IM bridge."""
    memory = LongTermMemoryService(MongoMemoryRepository(store), MarkdownSourceFiles(root), settings_loader=settings_loader)
    memory.processing = MemoryProcessingService(memory, MemoryProcessingRepository(store, runtime=runtime), JevClassifier(),
        LLMExtractionAdapter(llm_client), input_budget=int(os.getenv("MEMORY_EXTRACTION_INPUT_BUDGET", "12000")))
    memory.documents = MemoryDocumentService(memory, MongoMemoryDocuments(store, memory.files),
        LLMExtractionAdapter(llm_client), memory.processing.repository,
        input_budget=int(os.getenv("MEMORY_DOCUMENT_INPUT_BUDGET", "12000")),
        token_budget=int(os.getenv("MEMORY_DOCUMENT_TOKEN_BUDGET", "4000")))

    register_memory_commands(MemoryCommandService(memory, store))
    return memory
