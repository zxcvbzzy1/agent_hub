"""智能体、上下文、工具和创建助手。"""
from __future__ import annotations

import asyncio
from typing import Any

import grpc

from application.catalog.agents import AgentCatalogService
from application.catalog.builder import AgentBuilderService
from application.contexts.service import ContextService
from application.runs.service import RunService
from gen.agentflow.v1 import catalog_pb2, catalog_pb2_grpc
from rpc.convert import agent_message, plain, struct

Context = grpc.aio.ServicerContext


def _selection(request: Any) -> dict[str, list[str]]:
    if not request.HasField("tools"):
        return {}
    return {"tool_names": list(request.tools.names), "tool_fields": list(request.tools.fields)}


def _layout(value: dict[str, Any]) -> catalog_pb2.ContextLayout:
    return catalog_pb2.ContextLayout(items=[catalog_pb2.ContextSource(**item) for item in value["items"]],
                                     customized=value["customized"])


class CatalogServicer(catalog_pb2_grpc.CatalogServiceServicer):
    def __init__(self, agents: AgentCatalogService, contexts: ContextService, builder: AgentBuilderService,
                 runs: RunService):
        self._agents, self._contexts, self._builder, self._runs = agents, contexts, builder, runs

    async def ListAgents(self, request: catalog_pb2.ListAgentsRequest,
                         context: Context) -> catalog_pb2.ListAgentsResponse:
        records = await asyncio.to_thread(self._agents.list, request.user_id)
        return catalog_pb2.ListAgentsResponse(agents=map(agent_message, records))

    async def GetAgent(self, request: catalog_pb2.GetAgentRequest, context: Context) -> catalog_pb2.GetAgentResponse:
        record = await asyncio.to_thread(self._agents.get, request.agent_id, request.user_id)
        return catalog_pb2.GetAgentResponse(agent=agent_message(record))

    async def CreateAgent(self, request: catalog_pb2.CreateAgentRequest,
                          context: Context) -> catalog_pb2.CreateAgentResponse:
        record = await asyncio.to_thread(
            self._agents.create, user_id=request.user_id, name=request.name, agent_type=request.agent_type or "executor",
            role_prompt=request.role_prompt, metadata=plain(request.metadata), **_selection(request))
        return catalog_pb2.CreateAgentResponse(agent=agent_message(record))

    async def UpdateAgent(self, request: catalog_pb2.UpdateAgentRequest,
                          context: Context) -> catalog_pb2.UpdateAgentResponse:
        record = await asyncio.to_thread(
            self._agents.update, request.agent_id, user_id=request.user_id,
            name=request.name if request.HasField("name") else None,
            role_prompt=request.role_prompt if request.HasField("role_prompt") else None,
            metadata=plain(request.metadata) if request.HasField("metadata") else None, **_selection(request))
        return catalog_pb2.UpdateAgentResponse(agent=agent_message(record))

    async def DeleteAgent(self, request: catalog_pb2.DeleteAgentRequest,
                          context: Context) -> catalog_pb2.DeleteAgentResponse:
        await self._agents.delete(request.agent_id, user_id=request.user_id, delete_runs=self._runs.delete_by_agent)
        return catalog_pb2.DeleteAgentResponse()

    async def ListContexts(self, request: catalog_pb2.ListContextsRequest,
                           context: Context) -> catalog_pb2.ListContextsResponse:
        items = await asyncio.to_thread(self._contexts.list, request.user_id)
        return catalog_pb2.ListContextsResponse(items=map(struct, items))

    async def GetContextLayout(self, request: catalog_pb2.GetContextLayoutRequest,
                               context: Context) -> catalog_pb2.GetContextLayoutResponse:
        value = await asyncio.to_thread(self._agents.context_layout, request.agent_id, request.user_id)
        return catalog_pb2.GetContextLayoutResponse(layout=_layout(value))

    async def UpdateContextLayout(self, request: catalog_pb2.UpdateContextLayoutRequest,
                                  context: Context) -> catalog_pb2.UpdateContextLayoutResponse:
        items = [{"provider_id": item.provider_id, "enabled": item.enabled} for item in request.items]
        value = await asyncio.to_thread(self._agents.save_context_layout, request.agent_id, request.user_id, items)
        return catalog_pb2.UpdateContextLayoutResponse(layout=_layout(value))

    async def ResetContextLayout(self, request: catalog_pb2.ResetContextLayoutRequest,
                                 context: Context) -> catalog_pb2.ResetContextLayoutResponse:
        value = await asyncio.to_thread(self._agents.reset_context_layout, request.agent_id, request.user_id)
        return catalog_pb2.ResetContextLayoutResponse(layout=_layout(value))

    async def ListTools(self, request: catalog_pb2.ListToolsRequest, context: Context) -> catalog_pb2.ListToolsResponse:
        return catalog_pb2.ListToolsResponse(tools=[
            catalog_pb2.Tool(**{**item, "input_schema": struct(item["input_schema"])}) for item in self._agents.tools()])

    async def GetToolConfig(self, request: catalog_pb2.GetToolConfigRequest,
                            context: Context) -> catalog_pb2.GetToolConfigResponse:
        config = await asyncio.to_thread(self._agents.tool_settings, request.agent_id, request.user_id)
        return catalog_pb2.GetToolConfigResponse(config=struct(config))

    async def UpdateToolConfig(self, request: catalog_pb2.UpdateToolConfigRequest,
                               context: Context) -> catalog_pb2.UpdateToolConfigResponse:
        config = await asyncio.to_thread(self._agents.save_tool_settings, request.agent_id, request.user_id,
                                         plain(request.config))
        return catalog_pb2.UpdateToolConfigResponse(config=struct(config))

    async def BuildAgent(self, request: catalog_pb2.BuildAgentRequest,
                         context: Context) -> catalog_pb2.BuildAgentResponse:
        result = await self._builder.chat(
            [{"role": item.role, "content": item.content} for item in request.messages], plain(request.draft))
        return catalog_pb2.BuildAgentResponse(reply=result["reply"], draft=struct(result["draft"]), ready=result["ready"])
