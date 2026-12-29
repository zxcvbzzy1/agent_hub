"""工作目录、输入文件、文件修改和部署。"""
from __future__ import annotations

import asyncio
import hashlib
from collections.abc import AsyncIterator, Iterator
from pathlib import Path

import grpc

from application.ports.files import Deployments
from application.workspaces.edits import FileEditService
from application.workspaces.inputs import InputFileService
from application.workspaces.service import WorkspaceService
from gen.agentflow.v1 import workspace_pb2 as pb
from gen.agentflow.v1 import workspace_pb2_grpc
from rpc.convert import deployment_message, file_message, struct
from rpc.transfer import receive_file, receive_header, send_chunks

Context = grpc.aio.ServicerContext
CHUNK_BYTES = 256 * 1024


def _read(path: Path) -> Iterator[bytes]:
    with path.open("rb") as stream:
        while chunk := stream.read(CHUNK_BYTES):
            yield chunk


class WorkspaceServicer(workspace_pb2_grpc.WorkspaceServiceServicer):
    def __init__(self, workspaces: WorkspaceService, edits: FileEditService, inputs: InputFileService,
                 deployments: Deployments):
        self._workspaces, self._edits, self._inputs, self._deployments = workspaces, edits, inputs, deployments

    # ── 工作目录 ─────────────────────────────────────────────────

    async def CreateWorkspace(self, request: pb.CreateWorkspaceRequest, context: Context) -> pb.CreateWorkspaceResponse:
        record = await asyncio.to_thread(self._workspaces.create, request.owner_id, path=request.path)
        return pb.CreateWorkspaceResponse(workspace_id=record["workspace_id"], managed=record["managed"])

    async def DeleteWorkspace(self, request: pb.DeleteWorkspaceRequest, context: Context) -> pb.DeleteWorkspaceResponse:
        await asyncio.to_thread(self._workspaces.delete, request.workspace.workspace_id, request.workspace.owner_id)
        return pb.DeleteWorkspaceResponse()

    async def ListFiles(self, request: pb.ListFilesRequest, context: Context) -> pb.ListFilesResponse:
        items = await asyncio.to_thread(self._workspaces.list_files, request.workspace.workspace_id,
                                        request.workspace.owner_id, request.path, recursive=request.recursive)
        return pb.ListFilesResponse(files=map(file_message, items))

    async def ReadFile(self, request: pb.ReadFileRequest, context: Context) -> AsyncIterator[pb.ReadFileResponse]:
        info, chunks = await asyncio.to_thread(self._workspaces.open_file, request.workspace.workspace_id,
                                               request.workspace.owner_id, request.path)
        yield pb.ReadFileResponse(info=file_message(info))
        async for chunk in send_chunks(chunks):
            yield pb.ReadFileResponse(chunk=chunk)

    async def WriteFile(self, request_iterator: AsyncIterator[pb.WriteFileRequest],
                        context: Context) -> pb.WriteFileResponse:
        header = await receive_header(request_iterator)
        async with receive_file(request_iterator, self._workspaces.temporary) as (path, _):
            digest = await asyncio.to_thread(
                self._workspaces.write_file, header.workspace.workspace_id, header.workspace.owner_id, header.path, path,
                base_sha256=header.base_sha256 if header.HasField("base_sha256") else None)
        return pb.WriteFileResponse(sha256=digest)

    # ── 输入文件 ─────────────────────────────────────────────────

    async def ListMissingInputFiles(self, request: pb.ListMissingInputFilesRequest,
                                    context: Context) -> pb.ListMissingInputFilesResponse:
        items = [{"file_id": item.file_id, "sha256": item.sha256} for item in request.files]
        return pb.ListMissingInputFilesResponse(
            file_ids=await asyncio.to_thread(self._inputs.missing, request.owner_id, items))

    async def UploadInputFile(self, request_iterator: AsyncIterator[pb.UploadInputFileRequest],
                              context: Context) -> pb.UploadInputFileResponse:
        header = await receive_header(request_iterator)
        async with receive_file(request_iterator, self._inputs.temporary) as (path, digest):
            await asyncio.to_thread(self._inputs.save, owner_id=header.owner_id, file_id=header.file_id,
                                    name=header.name, mime_type=header.mime_type, sha256=digest, source=path)
        return pb.UploadInputFileResponse()

    async def DeleteInputFile(self, request: pb.DeleteInputFileRequest, context: Context) -> pb.DeleteInputFileResponse:
        await asyncio.to_thread(self._inputs.delete, request.file_id, request.owner_id)
        return pb.DeleteInputFileResponse()

    # ── 文件修改 ─────────────────────────────────────────────────

    async def ApplyEdit(self, request: pb.ApplyEditRequest, context: Context) -> pb.ApplyEditResponse:
        return pb.ApplyEditResponse(result=struct(await asyncio.to_thread(
            self._edits.apply, request.workspace.workspace_id, request.workspace.owner_id, request.edit_id)))

    async def SaveText(self, request: pb.SaveTextRequest, context: Context) -> pb.SaveTextResponse:
        return pb.SaveTextResponse(result=struct(await asyncio.to_thread(
            self._edits.save, request.workspace.workspace_id, request.workspace.owner_id, request.path, request.content,
            request.base_sha256)))

    async def GetFileHistory(self, request: pb.GetFileHistoryRequest, context: Context) -> pb.GetFileHistoryResponse:
        return pb.GetFileHistoryResponse(result=struct(await asyncio.to_thread(
            self._edits.history, request.workspace.workspace_id, request.workspace.owner_id, request.path)))

    async def RevertFile(self, request: pb.RevertFileRequest, context: Context) -> pb.RevertFileResponse:
        return pb.RevertFileResponse(result=struct(await asyncio.to_thread(
            self._edits.revert, request.workspace.workspace_id, request.workspace.owner_id, request.path,
            request.version)))

    # ── 部署 ─────────────────────────────────────────────────────

    async def ListDeployments(self, request: pb.ListDeploymentsRequest, context: Context) -> pb.ListDeploymentsResponse:
        return pb.ListDeploymentsResponse(deployments=map(deployment_message, self._deployments.list(request.owner_id)))

    async def StopDeployment(self, request: pb.StopDeploymentRequest, context: Context) -> pb.StopDeploymentResponse:
        return pb.StopDeploymentResponse(deployment=deployment_message(
            await self._deployments.stop(request.deployment_id, request.owner_id)))

    async def RestartDeployment(self, request: pb.RestartDeploymentRequest,
                                context: Context) -> pb.RestartDeploymentResponse:
        return pb.RestartDeploymentResponse(deployment=deployment_message(
            await self._deployments.restart(request.deployment_id, request.owner_id)))

    async def KeepAliveDeployment(self, request: pb.KeepAliveDeploymentRequest,
                                  context: Context) -> pb.KeepAliveDeploymentResponse:
        self._deployments.touch(request.deployment_id, request.owner_id)
        return pb.KeepAliveDeploymentResponse()

    async def DownloadDeployment(self, request: pb.DownloadDeploymentRequest,
                                 context: Context) -> AsyncIterator[pb.DownloadDeploymentResponse]:
        archive = await asyncio.to_thread(self._deployments.archive, request.deployment_id, request.owner_id)
        digest = hashlib.sha256()
        try:
            async for chunk in send_chunks(_read(archive)):
                digest.update(chunk)
                yield pb.DownloadDeploymentResponse(chunk=chunk)
            yield pb.DownloadDeploymentResponse(sha256=digest.hexdigest())
        finally:
            archive.unlink(missing_ok=True)
