"""会话里已经允许的操作。"""
from __future__ import annotations

import grpc

from application.permissions import PermissionService
from gen.agentflow.v1 import permission_pb2, permission_pb2_grpc
from rpc.convert import struct

Context = grpc.aio.ServicerContext


def _required(value: str, name: str) -> str:
    if not value:
        raise ValueError(f"缺少 {name}")
    return value


class PermissionServicer(permission_pb2_grpc.PermissionServiceServicer):
    def __init__(self, permissions: PermissionService):
        self._permissions = permissions

    async def ApproveForConversation(self, request: permission_pb2.ApproveForConversationRequest,
                                     context: Context) -> permission_pb2.ApproveForConversationResponse:
        item = await self._permissions.approve(request.run_id, request.confirmation_id)
        return permission_pb2.ApproveForConversationResponse(item=struct(item))

    async def ListPermissions(self, request: permission_pb2.ListPermissionsRequest,
                              context: Context) -> permission_pb2.ListPermissionsResponse:
        value = await self._permissions.get(_required(request.conversation_id, "conversation_id"))
        return permission_pb2.ListPermissionsResponse(
            items=map(struct, value["items"]), full_access=value["full_access"], tools=value["tools"])

    async def UpdatePermissions(self, request: permission_pb2.UpdatePermissionsRequest,
                                context: Context) -> permission_pb2.UpdatePermissionsResponse:
        await self._permissions.update(
            _required(request.conversation_id, "conversation_id"), run_id=request.run_id, tools=request.tools,
            full_access=request.full_access if request.HasField("full_access") else None)
        return permission_pb2.UpdatePermissionsResponse()

    async def RevokePermission(self, request: permission_pb2.RevokePermissionRequest,
                               context: Context) -> permission_pb2.RevokePermissionResponse:
        await self._permissions.revoke(_required(request.conversation_id, "conversation_id"), request.permission_id)
        return permission_pb2.RevokePermissionResponse()

    async def CopyPermissions(self, request: permission_pb2.CopyPermissionsRequest,
                              context: Context) -> permission_pb2.CopyPermissionsResponse:
        await self._permissions.copy(request.source_conversation_id, request.target_conversation_id)
        return permission_pb2.CopyPermissionsResponse()

    async def DeletePermissions(self, request: permission_pb2.DeletePermissionsRequest,
                                context: Context) -> permission_pb2.DeletePermissionsResponse:
        await self._permissions.delete(_required(request.conversation_id, "conversation_id"))
        return permission_pb2.DeletePermissionsResponse()
