from google.protobuf import struct_pb2 as _struct_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class ApproveForConversationRequest(_message.Message):
    __slots__ = ("run_id", "confirmation_id")
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    CONFIRMATION_ID_FIELD_NUMBER: _ClassVar[int]
    run_id: str
    confirmation_id: str
    def __init__(self, run_id: _Optional[str] = ..., confirmation_id: _Optional[str] = ...) -> None: ...

class ApproveForConversationResponse(_message.Message):
    __slots__ = ("item",)
    ITEM_FIELD_NUMBER: _ClassVar[int]
    item: _struct_pb2.Struct
    def __init__(self, item: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class ListPermissionsRequest(_message.Message):
    __slots__ = ("conversation_id",)
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    conversation_id: str
    def __init__(self, conversation_id: _Optional[str] = ...) -> None: ...

class ListPermissionsResponse(_message.Message):
    __slots__ = ("items",)
    ITEMS_FIELD_NUMBER: _ClassVar[int]
    items: _containers.RepeatedCompositeFieldContainer[_struct_pb2.Struct]
    def __init__(self, items: _Optional[_Iterable[_Union[_struct_pb2.Struct, _Mapping]]] = ...) -> None: ...

class RevokePermissionRequest(_message.Message):
    __slots__ = ("conversation_id", "permission_id")
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    PERMISSION_ID_FIELD_NUMBER: _ClassVar[int]
    conversation_id: str
    permission_id: str
    def __init__(self, conversation_id: _Optional[str] = ..., permission_id: _Optional[str] = ...) -> None: ...

class RevokePermissionResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class CopyPermissionsRequest(_message.Message):
    __slots__ = ("source_conversation_id", "target_conversation_id")
    SOURCE_CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    TARGET_CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    source_conversation_id: str
    target_conversation_id: str
    def __init__(self, source_conversation_id: _Optional[str] = ..., target_conversation_id: _Optional[str] = ...) -> None: ...

class CopyPermissionsResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class DeletePermissionsRequest(_message.Message):
    __slots__ = ("conversation_id",)
    CONVERSATION_ID_FIELD_NUMBER: _ClassVar[int]
    conversation_id: str
    def __init__(self, conversation_id: _Optional[str] = ...) -> None: ...

class DeletePermissionsResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...
