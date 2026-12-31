import datetime

from google.protobuf import struct_pb2 as _struct_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class RunMode(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    RUN_MODE_UNSPECIFIED: _ClassVar[RunMode]
    RUN_MODE_REACT: _ClassVar[RunMode]
    RUN_MODE_PLAN: _ClassVar[RunMode]

class RunStatus(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    RUN_STATUS_UNSPECIFIED: _ClassVar[RunStatus]
    RUN_STATUS_PENDING: _ClassVar[RunStatus]
    RUN_STATUS_RUNNING: _ClassVar[RunStatus]
    RUN_STATUS_FINISHED: _ClassVar[RunStatus]
    RUN_STATUS_FAILED: _ClassVar[RunStatus]
    RUN_STATUS_CANCELLED: _ClassVar[RunStatus]

class RunRating(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    RUN_RATING_UNSPECIFIED: _ClassVar[RunRating]
    RUN_RATING_GOOD: _ClassVar[RunRating]
    RUN_RATING_BAD: _ClassVar[RunRating]

class RunMessageStatus(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = ()
    RUN_MESSAGE_STATUS_UNSPECIFIED: _ClassVar[RunMessageStatus]
    RUN_MESSAGE_STATUS_QUEUED: _ClassVar[RunMessageStatus]
    RUN_MESSAGE_STATUS_DELIVERED: _ClassVar[RunMessageStatus]
    RUN_MESSAGE_STATUS_WITHDRAWN: _ClassVar[RunMessageStatus]
    RUN_MESSAGE_STATUS_CLOSED: _ClassVar[RunMessageStatus]
RUN_MODE_UNSPECIFIED: RunMode
RUN_MODE_REACT: RunMode
RUN_MODE_PLAN: RunMode
RUN_STATUS_UNSPECIFIED: RunStatus
RUN_STATUS_PENDING: RunStatus
RUN_STATUS_RUNNING: RunStatus
RUN_STATUS_FINISHED: RunStatus
RUN_STATUS_FAILED: RunStatus
RUN_STATUS_CANCELLED: RunStatus
RUN_RATING_UNSPECIFIED: RunRating
RUN_RATING_GOOD: RunRating
RUN_RATING_BAD: RunRating
RUN_MESSAGE_STATUS_UNSPECIFIED: RunMessageStatus
RUN_MESSAGE_STATUS_QUEUED: RunMessageStatus
RUN_MESSAGE_STATUS_DELIVERED: RunMessageStatus
RUN_MESSAGE_STATUS_WITHDRAWN: RunMessageStatus
RUN_MESSAGE_STATUS_CLOSED: RunMessageStatus

class Run(_message.Message):
    __slots__ = ("run_id", "status", "mode", "lead_agent_id", "final", "finish_reason", "error", "error_code", "cancel_requested", "plan", "execution_health", "started_at", "finished_at")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    MODE_FIELD_NUMBER: _ClassVar[int]
    LEAD_AGENT_ID_FIELD_NUMBER: _ClassVar[int]
    FINAL_FIELD_NUMBER: _ClassVar[int]
    FINISH_REASON_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    ERROR_CODE_FIELD_NUMBER: _ClassVar[int]
    CANCEL_REQUESTED_FIELD_NUMBER: _ClassVar[int]
    PLAN_FIELD_NUMBER: _ClassVar[int]
    EXECUTION_HEALTH_FIELD_NUMBER: _ClassVar[int]
    STARTED_AT_FIELD_NUMBER: _ClassVar[int]
    FINISHED_AT_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    status: RunStatus
    mode: RunMode
    lead_agent_id: str
    final: str
    finish_reason: str
    error: str
    error_code: str
    cancel_requested: bool
    plan: _struct_pb2.Struct
    execution_health: _struct_pb2.Struct
    started_at: _timestamp_pb2.Timestamp
    finished_at: _timestamp_pb2.Timestamp
    def __init__(self, run_id: _Optional[str] = ..., status: _Optional[_Union[RunStatus, str]] = ..., mode: _Optional[_Union[RunMode, str]] = ..., lead_agent_id: _Optional[str] = ..., final: _Optional[str] = ..., finish_reason: _Optional[str] = ..., error: _Optional[str] = ..., error_code: _Optional[str] = ..., cancel_requested: _Optional[bool] = ..., plan: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ..., execution_health: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ..., started_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., finished_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class RunEvent(_message.Message):
    __slots__ = ("event_id", "name", "agent_id", "execution_id", "payload", "created_at")
    EVENT_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    AGENT_ID_FIELD_NUMBER: _ClassVar[int]
    EXECUTION_ID_FIELD_NUMBER: _ClassVar[int]
    PAYLOAD_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    event_id: str
    name: str
    agent_id: str
    execution_id: str
    payload: _struct_pb2.Struct
    created_at: _timestamp_pb2.Timestamp
    def __init__(self, event_id: _Optional[str] = ..., name: _Optional[str] = ..., agent_id: _Optional[str] = ..., execution_id: _Optional[str] = ..., payload: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class HistoryMessage(_message.Message):
    __slots__ = ("role", "content")
    ROLE_FIELD_NUMBER: _ClassVar[int]
    CONTENT_FIELD_NUMBER: _ClassVar[int]
    role: str
    content: str
    def __init__(self, role: _Optional[str] = ..., content: _Optional[str] = ...) -> None: ...

class InputFile(_message.Message):
    __slots__ = ("file_id", "sha256")
    FILE_ID_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    file_id: str
    sha256: str
    def __init__(self, file_id: _Optional[str] = ..., sha256: _Optional[str] = ...) -> None: ...

class RunOptions(_message.Message):
    __slots__ = ("owner_id", "workspace_id", "memory_write", "knowledge", "allow_dispatch")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    WORKSPACE_ID_FIELD_NUMBER: _ClassVar[int]
    MEMORY_WRITE_FIELD_NUMBER: _ClassVar[int]
    KNOWLEDGE_FIELD_NUMBER: _ClassVar[int]
    ALLOW_DISPATCH_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    workspace_id: str
    memory_write: bool
    knowledge: KnowledgeScope
    allow_dispatch: bool
    def __init__(self, owner_id: _Optional[str] = ..., workspace_id: _Optional[str] = ..., memory_write: _Optional[bool] = ..., knowledge: _Optional[_Union[KnowledgeScope, _Mapping]] = ..., allow_dispatch: _Optional[bool] = ...) -> None: ...

class KnowledgeScope(_message.Message):
    __slots__ = ("all", "base_ids")
    ALL_FIELD_NUMBER: _ClassVar[int]
    BASE_IDS_FIELD_NUMBER: _ClassVar[int]
    all: bool
    base_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, all: _Optional[bool] = ..., base_ids: _Optional[_Iterable[str]] = ...) -> None: ...

class MemoryScope(_message.Message):
    __slots__ = ("user_id", "conversation_id")
    USER_ID_FIELD_NUMBER: _ClassVar[int]
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    user_id: str
    conversation_id: str
    def __init__(self, user_id: _Optional[str] = ..., conversation_id: _Optional[str] = ...) -> None: ...

class PeerConversation(_message.Message):
    __slots__ = ("conversation_id", "title", "running", "lead")
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    RUNNING_FIELD_NUMBER: _ClassVar[int]
    LEAD_FIELD_NUMBER: _ClassVar[int]
    conversation_id: str
    title: str
    running: bool
    lead: bool
    def __init__(self, conversation_id: _Optional[str] = ..., title: _Optional[str] = ..., running: _Optional[bool] = ..., lead: _Optional[bool] = ...) -> None: ...

class StartRunRequest(_message.Message):
    __slots__ = ("run_id", "mode", "prompt", "user_question", "lead_agent_id", "available_agent_ids", "history", "pinned_context", "input_files", "options", "memory_scope", "required_agent_ids", "peer_conversations")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    MODE_FIELD_NUMBER: _ClassVar[int]
    PROMPT_FIELD_NUMBER: _ClassVar[int]
    USER_QUESTION_FIELD_NUMBER: _ClassVar[int]
    LEAD_AGENT_ID_FIELD_NUMBER: _ClassVar[int]
    AVAILABLE_AGENT_IDS_FIELD_NUMBER: _ClassVar[int]
    HISTORY_FIELD_NUMBER: _ClassVar[int]
    PINNED_CONTEXT_FIELD_NUMBER: _ClassVar[int]
    INPUT_FILES_FIELD_NUMBER: _ClassVar[int]
    OPTIONS_FIELD_NUMBER: _ClassVar[int]
    MEMORY_SCOPE_FIELD_NUMBER: _ClassVar[int]
    REQUIRED_AGENT_IDS_FIELD_NUMBER: _ClassVar[int]
    PEER_CONVERSATIONS_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    mode: RunMode
    prompt: str
    user_question: str
    lead_agent_id: str
    available_agent_ids: _containers.RepeatedScalarFieldContainer[str]
    history: _containers.RepeatedCompositeFieldContainer[HistoryMessage]
    pinned_context: _containers.RepeatedScalarFieldContainer[str]
    input_files: _containers.RepeatedCompositeFieldContainer[InputFile]
    options: RunOptions
    memory_scope: MemoryScope
    required_agent_ids: _containers.RepeatedScalarFieldContainer[str]
    peer_conversations: _containers.RepeatedCompositeFieldContainer[PeerConversation]
    def __init__(self, run_id: _Optional[str] = ..., mode: _Optional[_Union[RunMode, str]] = ..., prompt: _Optional[str] = ..., user_question: _Optional[str] = ..., lead_agent_id: _Optional[str] = ..., available_agent_ids: _Optional[_Iterable[str]] = ..., history: _Optional[_Iterable[_Union[HistoryMessage, _Mapping]]] = ..., pinned_context: _Optional[_Iterable[str]] = ..., input_files: _Optional[_Iterable[_Union[InputFile, _Mapping]]] = ..., options: _Optional[_Union[RunOptions, _Mapping]] = ..., memory_scope: _Optional[_Union[MemoryScope, _Mapping]] = ..., required_agent_ids: _Optional[_Iterable[str]] = ..., peer_conversations: _Optional[_Iterable[_Union[PeerConversation, _Mapping]]] = ...) -> None: ...

class StartRunResponse(_message.Message):
    __slots__ = ("run",)
    RUN_FIELD_NUMBER: _ClassVar[int]
    run: Run
    def __init__(self, run: _Optional[_Union[Run, _Mapping]] = ...) -> None: ...

class WatchRunRequest(_message.Message):
    __slots__ = ("run_id", "cursor", "agent_id")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    CURSOR_FIELD_NUMBER: _ClassVar[int]
    AGENT_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    cursor: str
    agent_id: str
    def __init__(self, run_id: _Optional[str] = ..., cursor: _Optional[str] = ..., agent_id: _Optional[str] = ...) -> None: ...

class WatchRunResponse(_message.Message):
    __slots__ = ("cursor", "event", "reset", "ready")
    CURSOR_FIELD_NUMBER: _ClassVar[int]
    EVENT_FIELD_NUMBER: _ClassVar[int]
    RESET_FIELD_NUMBER: _ClassVar[int]
    READY_FIELD_NUMBER: _ClassVar[int]
    cursor: str
    event: RunEvent
    reset: StreamReset
    ready: StreamReady
    def __init__(self, cursor: _Optional[str] = ..., event: _Optional[_Union[RunEvent, _Mapping]] = ..., reset: _Optional[_Union[StreamReset, _Mapping]] = ..., ready: _Optional[_Union[StreamReady, _Mapping]] = ...) -> None: ...

class StreamReset(_message.Message):
    __slots__ = ("reason",)
    REASON_FIELD_NUMBER: _ClassVar[int]
    reason: str
    def __init__(self, reason: _Optional[str] = ...) -> None: ...

class StreamReady(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class GetRunRequest(_message.Message):
    __slots__ = ("run_id",)
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    def __init__(self, run_id: _Optional[str] = ...) -> None: ...

class GetRunResponse(_message.Message):
    __slots__ = ("run",)
    RUN_FIELD_NUMBER: _ClassVar[int]
    run: Run
    def __init__(self, run: _Optional[_Union[Run, _Mapping]] = ...) -> None: ...

class CancelRunRequest(_message.Message):
    __slots__ = ("run_id",)
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    def __init__(self, run_id: _Optional[str] = ...) -> None: ...

class CancelRunResponse(_message.Message):
    __slots__ = ("run",)
    RUN_FIELD_NUMBER: _ClassVar[int]
    run: Run
    def __init__(self, run: _Optional[_Union[Run, _Mapping]] = ...) -> None: ...

class DeleteRunRequest(_message.Message):
    __slots__ = ("run_id",)
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    def __init__(self, run_id: _Optional[str] = ...) -> None: ...

class DeleteRunResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ListRunEventsRequest(_message.Message):
    __slots__ = ("run_id",)
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    def __init__(self, run_id: _Optional[str] = ...) -> None: ...

class ListRunEventsResponse(_message.Message):
    __slots__ = ("events",)
    EVENTS_FIELD_NUMBER: _ClassVar[int]
    events: _containers.RepeatedCompositeFieldContainer[RunEvent]
    def __init__(self, events: _Optional[_Iterable[_Union[RunEvent, _Mapping]]] = ...) -> None: ...

class GetContextUsageRequest(_message.Message):
    __slots__ = ("run_id",)
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    def __init__(self, run_id: _Optional[str] = ...) -> None: ...

class GetContextUsageResponse(_message.Message):
    __slots__ = ("items",)
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    items: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Struct]
    def __init__(self, items: _Optional[_Iterable[_Union[_struct_pb2.Struct, _Mapping]]] = ...) -> None: ...

class GetContextSnapshotRequest(_message.Message):
    __slots__ = ("run_id", "agent_id")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    AGENT_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    agent_id: str
    def __init__(self, run_id: _Optional[str] = ..., agent_id: _Optional[str] = ...) -> None: ...

class GetContextSnapshotResponse(_message.Message):
    __slots__ = ("item",)
    ITEM_FIELD_NUMBER: _ClassVar[int]
    item: _struct_pb2.Struct
    def __init__(self, item: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class ListConfirmationsRequest(_message.Message):
    __slots__ = ("run_id",)
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    def __init__(self, run_id: _Optional[str] = ...) -> None: ...

class ListConfirmationsResponse(_message.Message):
    __slots__ = ("items",)
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    items: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Struct]
    def __init__(self, items: _Optional[_Iterable[_Union[_struct_pb2.Struct, _Mapping]]] = ...) -> None: ...

class ResolveConfirmationRequest(_message.Message):
    __slots__ = ("run_id", "confirmation_id", "approved", "reason", "result")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    CONFIRMATION_ID_FIELD_NUMBER: _ClassVar[int]
    APPROVED_FIELD_NUMBER: _ClassVar[int]
    REASON_FIELD_NUMBER: _ClassVar[int]
    RESULT_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    confirmation_id: str
    approved: bool
    reason: str
    result: _struct_pb2.Struct
    def __init__(self, run_id: _Optional[str] = ..., confirmation_id: _Optional[str] = ..., approved: _Optional[bool] = ..., reason: _Optional[str] = ..., result: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class ResolveConfirmationResponse(_message.Message):
    __slots__ = ("item",)
    ITEM_FIELD_NUMBER: _ClassVar[int]
    item: _struct_pb2.Struct
    def __init__(self, item: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class QuestionAnswer(_message.Message):
    __slots__ = ("question_id", "selected_option_ids", "text")
    QUESTION_ID_FIELD_NUMBER: _ClassVar[int]
    SELECTED_OPTION_IDS_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    question_id: str
    selected_option_ids: _containers.RepeatedScalarFieldContainer[str]
    text: str
    def __init__(self, question_id: _Optional[str] = ..., selected_option_ids: _Optional[_Iterable[str]] = ..., text: _Optional[str] = ...) -> None: ...

class AnswerQuestionRequest(_message.Message):
    __slots__ = ("run_id", "confirmation_id", "answers", "attachments")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    CONFIRMATION_ID_FIELD_NUMBER: _ClassVar[int]
    ANSWERS_FIELD_NUMBER: _ClassVar[int]
    ATTACHMENTS_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    confirmation_id: str
    answers: _containers.RepeatedCompositeFieldContainer[QuestionAnswer]
    attachments: _containers.RepeatedCompositeFieldContainer[InputFile]
    def __init__(self, run_id: _Optional[str] = ..., confirmation_id: _Optional[str] = ..., answers: _Optional[_Iterable[_Union[QuestionAnswer, _Mapping]]] = ..., attachments: _Optional[_Iterable[_Union[InputFile, _Mapping]]] = ...) -> None: ...

class AnswerQuestionResponse(_message.Message):
    __slots__ = ("item",)
    ITEM_FIELD_NUMBER: _ClassVar[int]
    item: _struct_pb2.Struct
    def __init__(self, item: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class SendRunMessageRequest(_message.Message):
    __slots__ = ("run_id", "message_id", "text", "input_files", "source")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_ID_FIELD_NUMBER: _ClassVar[int]
    TEXT_FIELD_NUMBER: _ClassVar[int]
    INPUT_FILES_FIELD_NUMBER: _ClassVar[int]
    SOURCE_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    message_id: str
    text: str
    input_files: _containers.RepeatedCompositeFieldContainer[InputFile]
    source: str
    def __init__(self, run_id: _Optional[str] = ..., message_id: _Optional[str] = ..., text: _Optional[str] = ..., input_files: _Optional[_Iterable[_Union[InputFile, _Mapping]]] = ..., source: _Optional[str] = ...) -> None: ...

class SendRunMessageResponse(_message.Message):
    __slots__ = ("status",)
    STATUS_FIELD_NUMBER: _ClassVar[int]
    status: RunMessageStatus
    def __init__(self, status: _Optional[_Union[RunMessageStatus, str]] = ...) -> None: ...

class WithdrawRunMessageRequest(_message.Message):
    __slots__ = ("run_id", "message_id")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    MESSAGE_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    message_id: str
    def __init__(self, run_id: _Optional[str] = ..., message_id: _Optional[str] = ...) -> None: ...

class WithdrawRunMessageResponse(_message.Message):
    __slots__ = ("status",)
    STATUS_FIELD_NUMBER: _ClassVar[int]
    status: RunMessageStatus
    def __init__(self, status: _Optional[_Union[RunMessageStatus, str]] = ...) -> None: ...

class RateRunRequest(_message.Message):
    __slots__ = ("run_id", "owner_id", "rating")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    RATING_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    owner_id: str
    rating: RunRating
    def __init__(self, run_id: _Optional[str] = ..., owner_id: _Optional[str] = ..., rating: _Optional[_Union[RunRating, str]] = ...) -> None: ...

class RateRunResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...
