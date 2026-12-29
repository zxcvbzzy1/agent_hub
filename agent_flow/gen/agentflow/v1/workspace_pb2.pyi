import datetime

from google.protobuf import struct_pb2 as _struct_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from collections.abc import Iterable as _Iterable, Mapping as _Mapping
from typing import ClassVar as _ClassVar, Optional as _Optional, Union as _Union

DESCRIPTOR: _descriptor.FileDescriptor

class WorkspaceRef(_message.Message):
    __slots__ = ("workspace_id", "owner_id")
    WORKSPACE_ID_FIELD_NUMBER: _ClassVar[int]
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    workspace_id: str
    owner_id: str
    def __init__(self, workspace_id: _Optional[str] = ..., owner_id: _Optional[str] = ...) -> None: ...

class CreateWorkspaceRequest(_message.Message):
    __slots__ = ("owner_id", "path")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    path: str
    def __init__(self, owner_id: _Optional[str] = ..., path: _Optional[str] = ...) -> None: ...

class CreateWorkspaceResponse(_message.Message):
    __slots__ = ("workspace_id", "managed")
    WORKSPACE_ID_FIELD_NUMBER: _ClassVar[int]
    MANAGED_FIELD_NUMBER: _ClassVar[int]
    workspace_id: str
    managed: bool
    def __init__(self, workspace_id: _Optional[str] = ..., managed: _Optional[bool] = ...) -> None: ...

class DeleteWorkspaceRequest(_message.Message):
    __slots__ = ("workspace",)
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ...) -> None: ...

class DeleteWorkspaceResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class FileInfo(_message.Message):
    __slots__ = ("path", "is_dir", "size", "modified_at", "sha256")
    PATH_FIELD_NUMBER: _ClassVar[int]
    IS_DIR_FIELD_NUMBER: _ClassVar[int]
    SIZE_FIELD_NUMBER: _ClassVar[int]
    MODIFIED_AT_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    path: str
    is_dir: bool
    size: int
    modified_at: _timestamp_pb2.Timestamp
    sha256: str
    def __init__(self, path: _Optional[str] = ..., is_dir: _Optional[bool] = ..., size: _Optional[int] = ..., modified_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., sha256: _Optional[str] = ...) -> None: ...

class ListFilesRequest(_message.Message):
    __slots__ = ("workspace", "path", "recursive")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    RECURSIVE_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    path: str
    recursive: bool
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., path: _Optional[str] = ..., recursive: _Optional[bool] = ...) -> None: ...

class ListFilesResponse(_message.Message):
    __slots__ = ("files",)
    FILES_FIELD_NUMBER: _ClassVar[int]
    files: _containers.RepeatedCompositeFieldContainer[FileInfo]
    def __init__(self, files: _Optional[_Iterable[_Union[FileInfo, _Mapping]]] = ...) -> None: ...

class ReadFileRequest(_message.Message):
    __slots__ = ("workspace", "path")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    path: str
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., path: _Optional[str] = ...) -> None: ...

class ReadFileResponse(_message.Message):
    __slots__ = ("info", "chunk")
    INFO_FIELD_NUMBER: _ClassVar[int]
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    info: FileInfo
    chunk: bytes
    def __init__(self, info: _Optional[_Union[FileInfo, _Mapping]] = ..., chunk: _Optional[bytes] = ...) -> None: ...

class WriteFileHeader(_message.Message):
    __slots__ = ("workspace", "path", "base_sha256")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    BASE_SHA256_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    path: str
    base_sha256: str
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., path: _Optional[str] = ..., base_sha256: _Optional[str] = ...) -> None: ...

class WriteFileRequest(_message.Message):
    __slots__ = ("header", "chunk", "sha256")
    HEADER_FIELD_NUMBER: _ClassVar[int]
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    header: WriteFileHeader
    chunk: bytes
    sha256: str
    def __init__(self, header: _Optional[_Union[WriteFileHeader, _Mapping]] = ..., chunk: _Optional[bytes] = ..., sha256: _Optional[str] = ...) -> None: ...

class WriteFileResponse(_message.Message):
    __slots__ = ("sha256",)
    SHA256_FIELD_NUMBER: _ClassVar[int]
    sha256: str
    def __init__(self, sha256: _Optional[str] = ...) -> None: ...

class InputFileRef(_message.Message):
    __slots__ = ("file_id", "sha256")
    FILE_ID_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    file_id: str
    sha256: str
    def __init__(self, file_id: _Optional[str] = ..., sha256: _Optional[str] = ...) -> None: ...

class ListMissingInputFilesRequest(_message.Message):
    __slots__ = ("owner_id", "files")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    FILES_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    files: _containers.RepeatedCompositeFieldContainer[InputFileRef]
    def __init__(self, owner_id: _Optional[str] = ..., files: _Optional[_Iterable[_Union[InputFileRef, _Mapping]]] = ...) -> None: ...

class ListMissingInputFilesResponse(_message.Message):
    __slots__ = ("file_ids",)
    FILE_IDS_FIELD_NUMBER: _ClassVar[int]
    file_ids: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, file_ids: _Optional[_Iterable[str]] = ...) -> None: ...

class UploadInputFileHeader(_message.Message):
    __slots__ = ("owner_id", "file_id", "name", "mime_type")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    FILE_ID_FIELD_NUMBER: _ClassVar[int]
    NAME_FIELD_NUMBER: _ClassVar[int]
    MIME_TYPE_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    file_id: str
    name: str
    mime_type: str
    def __init__(self, owner_id: _Optional[str] = ..., file_id: _Optional[str] = ..., name: _Optional[str] = ..., mime_type: _Optional[str] = ...) -> None: ...

class UploadInputFileRequest(_message.Message):
    __slots__ = ("header", "chunk", "sha256")
    HEADER_FIELD_NUMBER: _ClassVar[int]
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    header: UploadInputFileHeader
    chunk: bytes
    sha256: str
    def __init__(self, header: _Optional[_Union[UploadInputFileHeader, _Mapping]] = ..., chunk: _Optional[bytes] = ..., sha256: _Optional[str] = ...) -> None: ...

class UploadInputFileResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class DeleteInputFileRequest(_message.Message):
    __slots__ = ("owner_id", "file_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    FILE_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    file_id: str
    def __init__(self, owner_id: _Optional[str] = ..., file_id: _Optional[str] = ...) -> None: ...

class DeleteInputFileResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class ApplyEditRequest(_message.Message):
    __slots__ = ("workspace", "edit_id")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    EDIT_ID_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    edit_id: str
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., edit_id: _Optional[str] = ...) -> None: ...

class ApplyEditResponse(_message.Message):
    __slots__ = ("result",)
    RESULT_FIELD_NUMBER: _ClassVar[int]
    result: _struct_pb2.Struct
    def __init__(self, result: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class SaveTextRequest(_message.Message):
    __slots__ = ("workspace", "path", "content", "base_sha256")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    CONTENT_FIELD_NUMBER: _ClassVar[int]
    BASE_SHA256_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    path: str
    content: str
    base_sha256: str
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., path: _Optional[str] = ..., content: _Optional[str] = ..., base_sha256: _Optional[str] = ...) -> None: ...

class SaveTextResponse(_message.Message):
    __slots__ = ("result",)
    RESULT_FIELD_NUMBER: _ClassVar[int]
    result: _struct_pb2.Struct
    def __init__(self, result: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class GetFileHistoryRequest(_message.Message):
    __slots__ = ("workspace", "path")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    path: str
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., path: _Optional[str] = ...) -> None: ...

class GetFileHistoryResponse(_message.Message):
    __slots__ = ("result",)
    RESULT_FIELD_NUMBER: _ClassVar[int]
    result: _struct_pb2.Struct
    def __init__(self, result: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class RevertFileRequest(_message.Message):
    __slots__ = ("workspace", "path", "version")
    WORKSPACE_FIELD_NUMBER: _ClassVar[int]
    PATH_FIELD_NUMBER: _ClassVar[int]
    VERSION_FIELD_NUMBER: _ClassVar[int]
    workspace: WorkspaceRef
    path: str
    version: int
    def __init__(self, workspace: _Optional[_Union[WorkspaceRef, _Mapping]] = ..., path: _Optional[str] = ..., version: _Optional[int] = ...) -> None: ...

class RevertFileResponse(_message.Message):
    __slots__ = ("result",)
    RESULT_FIELD_NUMBER: _ClassVar[int]
    result: _struct_pb2.Struct
    def __init__(self, result: _Optional[_Union[_struct_pb2.Struct, _Mapping]] = ...) -> None: ...

class Deployment(_message.Message):
    __slots__ = ("deployment_id", "workspace_id", "run_id", "agent_id", "kind", "title", "url", "port", "status", "command", "command_template", "entry", "error", "created_at", "last_seen")
    DEPLOYMENT_ID_FIELD_NUMBER: _ClassVar[int]
    WORKSPACE_ID_FIELD_NUMBER: _ClassVar[int]
    RUN_ID_FIELD_NUMBER: _ClassVar[int]
    AGENT_ID_FIELD_NUMBER: _ClassVar[int]
    KIND_FIELD_NUMBER: _ClassVar[int]
    TITLE_FIELD_NUMBER: _ClassVar[int]
    URL_FIELD_NUMBER: _ClassVar[int]
    PORT_FIELD_NUMBER: _ClassVar[int]
    STATUS_FIELD_NUMBER: _ClassVar[int]
    COMMAND_FIELD_NUMBER: _ClassVar[int]
    COMMAND_TEMPLATE_FIELD_NUMBER: _ClassVar[int]
    ENTRY_FIELD_NUMBER: _ClassVar[int]
    ERROR_FIELD_NUMBER: _ClassVar[int]
    CREATED_AT_FIELD_NUMBER: _ClassVar[int]
    LAST_SEEN_FIELD_NUMBER: _ClassVar[int]
    deployment_id: str
    workspace_id: str
    run_id: str
    agent_id: str
    kind: str
    title: str
    url: str
    port: int
    status: str
    command: str
    command_template: str
    entry: str
    error: str
    created_at: _timestamp_pb2.Timestamp
    last_seen: _timestamp_pb2.Timestamp
    def __init__(self, deployment_id: _Optional[str] = ..., workspace_id: _Optional[str] = ..., run_id: _Optional[str] = ..., agent_id: _Optional[str] = ..., kind: _Optional[str] = ..., title: _Optional[str] = ..., url: _Optional[str] = ..., port: _Optional[int] = ..., status: _Optional[str] = ..., command: _Optional[str] = ..., command_template: _Optional[str] = ..., entry: _Optional[str] = ..., error: _Optional[str] = ..., created_at: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ..., last_seen: _Optional[_Union[datetime.datetime, _timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class ListDeploymentsRequest(_message.Message):
    __slots__ = ("owner_id",)
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    def __init__(self, owner_id: _Optional[str] = ...) -> None: ...

class ListDeploymentsResponse(_message.Message):
    __slots__ = ("deployments",)
    DEPLOYMENTS_FIELD_NUMBER: _ClassVar[int]
    deployments: _containers.RepeatedCompositeFieldContainer[Deployment]
    def __init__(self, deployments: _Optional[_Iterable[_Union[Deployment, _Mapping]]] = ...) -> None: ...

class StopDeploymentRequest(_message.Message):
    __slots__ = ("owner_id", "deployment_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    DEPLOYMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    deployment_id: str
    def __init__(self, owner_id: _Optional[str] = ..., deployment_id: _Optional[str] = ...) -> None: ...

class StopDeploymentResponse(_message.Message):
    __slots__ = ("deployment",)
    DEPLOYMENT_FIELD_NUMBER: _ClassVar[int]
    deployment: Deployment
    def __init__(self, deployment: _Optional[_Union[Deployment, _Mapping]] = ...) -> None: ...

class RestartDeploymentRequest(_message.Message):
    __slots__ = ("owner_id", "deployment_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    DEPLOYMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    deployment_id: str
    def __init__(self, owner_id: _Optional[str] = ..., deployment_id: _Optional[str] = ...) -> None: ...

class RestartDeploymentResponse(_message.Message):
    __slots__ = ("deployment",)
    DEPLOYMENT_FIELD_NUMBER: _ClassVar[int]
    deployment: Deployment
    def __init__(self, deployment: _Optional[_Union[Deployment, _Mapping]] = ...) -> None: ...

class KeepAliveDeploymentRequest(_message.Message):
    __slots__ = ("owner_id", "deployment_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    DEPLOYMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    deployment_id: str
    def __init__(self, owner_id: _Optional[str] = ..., deployment_id: _Optional[str] = ...) -> None: ...

class KeepAliveDeploymentResponse(_message.Message):
    __slots__ = ()
    def __init__(self) -> None: ...

class DownloadDeploymentRequest(_message.Message):
    __slots__ = ("owner_id", "deployment_id")
    OWNER_ID_FIELD_NUMBER: _ClassVar[int]
    DEPLOYMENT_ID_FIELD_NUMBER: _ClassVar[int]
    owner_id: str
    deployment_id: str
    def __init__(self, owner_id: _Optional[str] = ..., deployment_id: _Optional[str] = ...) -> None: ...

class DownloadDeploymentResponse(_message.Message):
    __slots__ = ("chunk", "sha256")
    CHUNK_FIELD_NUMBER: _ClassVar[int]
    SHA256_FIELD_NUMBER: _ClassVar[int]
    chunk: bytes
    sha256: str
    def __init__(self, chunk: _Optional[bytes] = ..., sha256: _Optional[str] = ...) -> None: ...
