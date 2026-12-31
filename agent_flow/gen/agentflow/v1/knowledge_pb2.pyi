import datetime

from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class KnowledgeDocumentStatus(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    KNOWLEDGE_DOCUMENT_STATUS_UNSPECIFIED: _ClassVar[KnowledgeDocumentStatus]
    KNOWLEDGE_DOCUMENT_STATUS_WAITING: _ClassVar[KnowledgeDocumentStatus]
    KNOWLEDGE_DOCUMENT_STATUS_PARSING: _ClassVar[KnowledgeDocumentStatus]
    KNOWLEDGE_DOCUMENT_STATUS_EMBEDDING: _ClassVar[KnowledgeDocumentStatus]
    KNOWLEDGE_DOCUMENT_STATUS_READY: _ClassVar[KnowledgeDocumentStatus]
    KNOWLEDGE_DOCUMENT_STATUS_FAILED: _ClassVar[KnowledgeDocumentStatus]
KNOWLEDGE_DOCUMENT_STATUS_UNSPECIFIED: KnowledgeDocumentStatus
KNOWLEDGE_DOCUMENT_STATUS_WAITING: KnowledgeDocumentStatus
KNOWLEDGE_DOCUMENT_STATUS_PARSING: KnowledgeDocumentStatus
KNOWLEDGE_DOCUMENT_STATUS_EMBEDDING: KnowledgeDocumentStatus
KNOWLEDGE_DOCUMENT_STATUS_READY: KnowledgeDocumentStatus
KNOWLEDGE_DOCUMENT_STATUS_FAILED: KnowledgeDocumentStatus

class KnowledgeBase(_message.Message):
    __slots__ = ("base_id", "name", "description", "document_count", "ready_count", "size", "created_at", "updated_at")
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    DESCRIPTION_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_COUNT_FIELD_NUMBER: _ClassVar[int]
    READY_COUNT_FIELD_NUMBER: _ClassVar[int]
    SIZE_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    base_id: str
    name: str
    description: str
    document_count: int
    ready_count: int
    size: int
    created_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    def __init__(self, base_id: _Optional[str] = ..., name: _Optional[str] = ..., description: _Optional[str] = ..., document_count: _Optional[int] = ..., ready_count: _Optional[int] = ..., size: _Optional[int] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class KnowledgeDocument(_message.Message):
    __slots__ = ("document_id", "base_id", "name", "size", "status", "error", "embedding_error", "chunk_count", "page_count", "created_at", "updated_at")
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    SIZE_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    EMBEDDING_ERROR_FIELD_NUMBER: _ClassVar[int]
    CHUNK_COUNT_FIELD_NUMBER: _ClassVar[int]
    PAGE_COUNT_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    UPDATED_AT_FIELD_NUMBER: _ClassVar[int]
    document_id: str
    base_id: str
    name: str
    size: int
    status: KnowledgeDocumentStatus
    error: str
    embedding_error: str
    chunk_count: int
    page_count: int
    created_at: _timestamp_pb2.Timestamp
    updated_at: _timestamp_pb2.Timestamp
    def __init__(self, document_id: _Optional[str] = ..., base_id: _Optional[str] = ..., name: _Optional[str] = ..., size: _Optional[int] = ..., status: _Optional[_Union[KnowledgeDocumentStatus, str]] = ..., error: _Optional[str] = ..., embedding_error: _Optional[str] = ..., chunk_count: _Optional[int] = ..., page_count: _Optional[int] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., updated_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class KnowledgeChunk(_message.Message):
    __slots__ = ("position", "heading", "page", "text")
    POSITION_FIELD_NUMBER: _ClassVar[int]
    HEADING_FIELD_NUMBER: _ClassVar[int]
    PAGE_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    position: int
    heading: str
    page: int
    text: str
    def __init__(self, position: _Optional[int] = ..., heading: _Optional[str] = ..., page: _Optional[int] = ..., text: _Optional[str] = ...) -> None: ...

class KnowledgeHit(_message.Message):
    __slots__ = ("base_id", "document_id", "document_name", "chunk", "keyword_score", "similarity", "by_keyword", "by_vector")
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_NAME_FIELD_NUMBER: _ClassVar[int]
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    KEYWORD_SCORE_FIELD_NUMBER: _ClassVar[int]
    SIMILARITY_FIELD_NUMBER: _ClassVar[int]
    BY_KEYWORD_FIELD_NUMBER: _ClassVar[int]
    BY_VECTOR_FIELD_NUMBER: _ClassVar[int]
    base_id: str
    document_id: str
    document_name: str
    chunk: KnowledgeChunk
    keyword_score: float
    similarity: float
    by_keyword: bool
    by_vector: bool
    def __init__(self, base_id: _Optional[str] = ..., document_id: _Optional[str] = ..., document_name: _Optional[str] = ..., chunk: _Optional[_Union[KnowledgeChunk, _Mapping]] = ..., keyword_score: _Optional[float] = ..., similarity: _Optional[float] = ..., by_keyword: _Optional[bool] = ..., by_vector: _Optional[bool] = ...) -> None: ...

class ListKnowledgeBasesRequest(_message.Message):
    __slots__ = ("owner_id",)
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    def __init__(self, owner_id: _Optional[str] = ...) -> None: ...

class ListKnowledgeBasesResponse(_message.Message):
    __slots__ = ("bases",)
    BASES_FIELD_NUMBER: _ClassVar[int]
    bases: _containers.RepeatedCompositeFieldContainer[KnowledgeBase]
    def __init__(self, bases: _Optional[_Iterable[_Union[KnowledgeBase, _Mapping]]] = ...) -> None: ...

class CreateKnowledgeBaseRequest(_message.Message):
    __slots__ = ("owner_id", "name", "description")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    DESCRIPTION_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    name: str
    description: str
    def __init__(self, owner_id: _Optional[str] = ..., name: _Optional[str] = ..., description: _Optional[str] = ...) -> None: ...

class CreateKnowledgeBaseResponse(_message.Message):
    __slots__ = ("base",)
    BASE_FIELD_NUMBER: _ClassVar[int]
    base: KnowledgeBase
    def __init__(self, base: _Optional[_Union[KnowledgeBase, _Mapping]] = ...) -> None: ...

class UpdateKnowledgeBaseRequest(_message.Message):
    __slots__ = ("owner_id", "base_id", "name", "description")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    DESCRIPTION_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    name: str
    description: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ..., name: _Optional[str] = ..., description: _Optional[str] = ...) -> None: ...

class UpdateKnowledgeBaseResponse(_message.Message):
    __slots__ = ("base",)
    BASE_FIELD_NUMBER: _ClassVar[int]
    base: KnowledgeBase
    def __init__(self, base: _Optional[_Union[KnowledgeBase, _Mapping]] = ...) -> None: ...

class DeleteKnowledgeBaseRequest(_message.Message):
    __slots__ = ("owner_id", "base_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ...) -> None: ...

class DeleteKnowledgeBaseResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListKnowledgeDocumentsRequest(_message.Message):
    __slots__ = ("owner_id", "base_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ...) -> None: ...

class ListKnowledgeDocumentsResponse(_message.Message):
    __slots__ = ("documents",)
    DOCUMENTS_FIELD_NUMBER: _ClassVar[int]
    documents: _containers.RepeatedCompositeFieldContainer[KnowledgeDocument]
    def __init__(self, documents: _Optional[_Iterable[_Union[KnowledgeDocument, _Mapping]]] = ...) -> None: ...

class UploadKnowledgeDocumentHeader(_message.Message):
    __slots__ = ("owner_id", "base_id", "name")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    name: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ..., name: _Optional[str] = ...) -> None: ...

class UploadKnowledgeDocumentRequest(_message.Message):
    __slots__ = ("header", "chunk", "sha256")
    HEADER_FIELD_NUMBER: _ClassVar[int]
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    header: UploadKnowledgeDocumentHeader
    chunk: bytes
    sha256: str
    def __init__(self, header: _Optional[_Union[UploadKnowledgeDocumentHeader, _Mapping]] = ..., chunk: _Optional[bytes] = ..., sha256: _Optional[str] = ...) -> None: ...

class UploadKnowledgeDocumentResponse(_message.Message):
    __slots__ = ("document", "existed")
    DOCUMENT_FIELD_NUMBER: _ClassVar[int]
    EXISTED_FIELD_NUMBER: _ClassVar[int]
    document: KnowledgeDocument
    existed: bool
    def __init__(self, document: _Optional[_Union[KnowledgeDocument, _Mapping]] = ..., existed: _Optional[bool] = ...) -> None: ...

class DeleteKnowledgeDocumentRequest(_message.Message):
    __slots__ = ("owner_id", "base_id", "document_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    document_id: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ..., document_id: _Optional[str] = ...) -> None: ...

class DeleteKnowledgeDocumentResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class RetryKnowledgeDocumentRequest(_message.Message):
    __slots__ = ("owner_id", "base_id", "document_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    document_id: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ..., document_id: _Optional[str] = ...) -> None: ...

class RetryKnowledgeDocumentResponse(_message.Message):
    __slots__ = ("document",)
    DOCUMENT_FIELD_NUMBER: _ClassVar[int]
    document: KnowledgeDocument
    def __init__(self, document: _Optional[_Union[KnowledgeDocument, _Mapping]] = ...) -> None: ...

class ListKnowledgeChunksRequest(_message.Message):
    __slots__ = ("owner_id", "base_id", "document_id", "start", "limit")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    START_FIELD_NUMBER: _ClassVar[int]
    LIMIT_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    document_id: str
    start: int
    limit: int
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ..., document_id: _Optional[str] = ..., start: _Optional[int] = ..., limit: _Optional[int] = ...) -> None: ...

class ListKnowledgeChunksResponse(_message.Message):
    __slots__ = ("document", "chunks")
    DOCUMENT_FIELD_NUMBER: _ClassVar[int]
    CHUNKS_FIELD_NUMBER: _ClassVar[int]
    document: KnowledgeDocument
    chunks: _containers.RepeatedCompositeFieldContainer[KnowledgeChunk]
    def __init__(self, document: _Optional[_Union[KnowledgeDocument, _Mapping]] = ..., chunks: _Optional[_Iterable[_Union[KnowledgeChunk, _Mapping]]] = ...) -> None: ...

class DownloadKnowledgeDocumentRequest(_message.Message):
    __slots__ = ("owner_id", "base_id", "document_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_ID_FIELD_NUMBER: _ClassVar[int]
    DOCUMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_id: str
    document_id: str
    def __init__(self, owner_id: _Optional[str] = ..., base_id: _Optional[str] = ..., document_id: _Optional[str] = ...) -> None: ...

class DownloadKnowledgeDocumentResponse(_message.Message):
    __slots__ = ("document", "chunk", "sha256")
    DOCUMENT_FIELD_NUMBER: _ClassVar[int]
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    document: KnowledgeDocument
    chunk: bytes
    sha256: str
    def __init__(self, document: _Optional[_Union[KnowledgeDocument, _Mapping]] = ..., chunk: _Optional[bytes] = ..., sha256: _Optional[str] = ...) -> None: ...

class SearchKnowledgeRequest(_message.Message):
    __slots__ = ("owner_id", "base_ids", "query")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    BASE_IDS_FIELD_NUMBER: _ClassVar[int]
    QUERY_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    base_ids: _containers.RepeatedScalarFieldContainer[str]
    query: str
    def __init__(self, owner_id: _Optional[str] = ..., base_ids: _Optional[_Iterable[str]] = ..., query: _Optional[str] = ...) -> None: ...

class SearchKnowledgeResponse(_message.Message):
    __slots__ = ("hits", "notice")
    HITS_FIELD_NUMBER: _ClassVar[int]
    NOTICE_FIELD_NUMBER: _ClassVar[int]
    hits: _containers.RepeatedCompositeFieldContainer[KnowledgeHit]
    notice: str
    def __init__(self, hits: _Optional[_Iterable[_Union[KnowledgeHit, _Mapping]]] = ..., notice: _Optional[str] = ...) -> None: ...
