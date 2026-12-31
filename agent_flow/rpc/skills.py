"""技能的增删改查。"""
from __future__ import annotations

import asyncio
from typing import Any

import grpc

from application.catalog.skills import SkillService
from gen.agentflow.v1 import skill_pb2, skill_pb2_grpc
from rpc.convert import skill_message

Context = grpc.aio.ServicerContext


def _content(value: skill_pb2.SkillContent) -> dict[str, Any]:
    return {"name": value.name, "description": value.description, "content": value.content, "tags": list(value.tags)}


class SkillServicer(skill_pb2_grpc.SkillServiceServicer):
    def __init__(self, skills: SkillService):
        self._skills = skills

    async def ListSkills(self, request: skill_pb2.ListSkillsRequest, context: Context) -> skill_pb2.ListSkillsResponse:
        return skill_pb2.ListSkillsResponse(skills=map(skill_message, await asyncio.to_thread(self._skills.list)))

    async def GetSkill(self, request: skill_pb2.GetSkillRequest, context: Context) -> skill_pb2.GetSkillResponse:
        return skill_pb2.GetSkillResponse(skill=skill_message(
            await asyncio.to_thread(self._skills.get, request.skill_id)))

    async def CreateSkill(self, request: skill_pb2.CreateSkillRequest,
                          context: Context) -> skill_pb2.CreateSkillResponse:
        return skill_pb2.CreateSkillResponse(skill=skill_message(await asyncio.to_thread(
            self._skills.create, user_id=request.user_id, skill_id=request.skill_id, **_content(request.content))))

    async def UpdateSkill(self, request: skill_pb2.UpdateSkillRequest,
                          context: Context) -> skill_pb2.UpdateSkillResponse:
        return skill_pb2.UpdateSkillResponse(skill=skill_message(await asyncio.to_thread(
            self._skills.update, request.skill_id, user_id=request.user_id, **_content(request.content))))

    async def CopySkill(self, request: skill_pb2.CopySkillRequest, context: Context) -> skill_pb2.CopySkillResponse:
        return skill_pb2.CopySkillResponse(skill=skill_message(await asyncio.to_thread(
            self._skills.copy, request.skill_id, user_id=request.user_id)))

    async def DeleteSkill(self, request: skill_pb2.DeleteSkillRequest,
                          context: Context) -> skill_pb2.DeleteSkillResponse:
        await asyncio.to_thread(self._skills.delete, request.skill_id, user_id=request.user_id)
        return skill_pb2.DeleteSkillResponse()
