"""运行、审批和提问。"""
from __future__ import annotations

from collections.abc import AsyncIterator
from typing import Any

import grpc

from application.events import HumanConfirmationService
from application.execution.guidance import GuidanceService
from application.runs.answers import QuestionAnswerService
from application.runs.request import RunRequest
from application.runs.service import RunService
from gen.agentflow.v1 import run_pb2, run_pb2_grpc
from rpc.convert import MODE_NAMES, event_message, plain, run_message, struct

Context = grpc.aio.ServicerContext


RATING_NAMES = {run_pb2.RUN_RATING_UNSPECIFIED: "", run_pb2.RUN_RATING_GOOD: "good", run_pb2.RUN_RATING_BAD: "bad"}


def _message_status(status: str) -> run_pb2.RunMessageStatus:
    return run_pb2.RunMessageStatus.Value(f"RUN_MESSAGE_STATUS_{status.upper()}")


def _knowledge_scope(options: run_pb2.RunOptions) -> dict[str, Any] | None:
    if not options.HasField("knowledge"):
        return None
    return {"all": options.knowledge.all, "base_ids": list(dict.fromkeys(options.knowledge.base_ids))}


class RunServicer(run_pb2_grpc.RunServiceServicer):
    def __init__(self, runs: RunService, confirmations: HumanConfirmationService, answers: QuestionAnswerService,
                 guidance: GuidanceService):
        self._runs, self._confirmations, self._answers, self._guidance = runs, confirmations, answers, guidance

    async def StartRun(self, request: run_pb2.StartRunRequest, context: Context) -> run_pb2.StartRunResponse:
        if request.mode not in MODE_NAMES:
            raise ValueError("缺少 mode")
        scope = {"user_id": request.memory_scope.user_id, "conversation_id": request.memory_scope.conversation_id}
        record = await self._runs.start(RunRequest(
            run_id=request.run_id, prompt=request.prompt, lead_agent_id=request.lead_agent_id,
            workspace_id=request.options.workspace_id, owner_id=request.options.owner_id, mode=MODE_NAMES[request.mode],
            user_question=request.user_question, available_agent_ids=tuple(request.available_agent_ids),
            required_agent_ids=tuple(request.required_agent_ids),
            history=tuple({"role": item.role, "content": item.content} for item in request.history),
            pinned_context=tuple(request.pinned_context),
            input_file_ids=tuple(item.file_id for item in request.input_files),
            memory_scope=scope, memory_write_enabled=request.options.memory_write,
            knowledge_scope=_knowledge_scope(request.options), allow_dispatch=request.options.allow_dispatch,
            peer_conversations=tuple({"conversation_id": item.conversation_id, "title": item.title, "running": item.running,
                                      "lead": item.lead} for item in request.peer_conversations)))
        return run_pb2.StartRunResponse(run=run_message(record))

    async def WatchRun(self, request: run_pb2.WatchRunRequest,
                       context: Context) -> AsyncIterator[run_pb2.WatchRunResponse]:
        async for item in self._runs.watch(request.run_id, request.cursor, request.agent_id):
            fields: dict[str, Any] = {}
            if item.kind == "event":
                fields["event"] = event_message(item.event)
            elif item.kind == "reset":
                fields["reset"] = run_pb2.StreamReset(reason=item.reason)
            elif item.kind == "ready":
                fields["ready"] = run_pb2.StreamReady()
            yield run_pb2.WatchRunResponse(cursor=item.cursor, **fields)

    async def GetRun(self, request: run_pb2.GetRunRequest, context: Context) -> run_pb2.GetRunResponse:
        return run_pb2.GetRunResponse(run=run_message(await self._runs.get(request.run_id)))

    async def CancelRun(self, request: run_pb2.CancelRunRequest, context: Context) -> run_pb2.CancelRunResponse:
        return run_pb2.CancelRunResponse(run=run_message(await self._runs.cancel(request.run_id)))

    async def DeleteRun(self, request: run_pb2.DeleteRunRequest, context: Context) -> run_pb2.DeleteRunResponse:
        await self._runs.delete(request.run_id)
        return run_pb2.DeleteRunResponse()

    async def ListRunEvents(self, request: run_pb2.ListRunEventsRequest,
                            context: Context) -> run_pb2.ListRunEventsResponse:
        events = await self._runs.events(request.run_id)
        return run_pb2.ListRunEventsResponse(events=map(event_message, events))

    async def GetContextUsage(self, request: run_pb2.GetContextUsageRequest,
                              context: Context) -> run_pb2.GetContextUsageResponse:
        return run_pb2.GetContextUsageResponse(items=map(struct, await self._runs.context_usage(request.run_id)))

    async def GetContextSnapshot(self, request: run_pb2.GetContextSnapshotRequest,
                                 context: Context) -> run_pb2.GetContextSnapshotResponse:
        item = await self._runs.context_snapshot(request.run_id, request.agent_id)
        return run_pb2.GetContextSnapshotResponse(item=struct(item))

    async def SendRunMessage(self, request: run_pb2.SendRunMessageRequest,
                             context: Context) -> run_pb2.SendRunMessageResponse:
        status = await self._guidance.send(
            request.run_id, message_id=request.message_id, text=request.text,
            file_ids=[item.file_id for item in request.input_files], source=request.source)
        return run_pb2.SendRunMessageResponse(status=_message_status(status))

    async def WithdrawRunMessage(self, request: run_pb2.WithdrawRunMessageRequest,
                                 context: Context) -> run_pb2.WithdrawRunMessageResponse:
        status = await self._guidance.withdraw(request.run_id, request.message_id)
        return run_pb2.WithdrawRunMessageResponse(status=_message_status(status))

    async def RateRun(self, request: run_pb2.RateRunRequest, context: Context) -> run_pb2.RateRunResponse:
        if request.rating not in RATING_NAMES:
            raise ValueError("不支持的评价")
        await self._runs.rate(request.run_id, request.owner_id, RATING_NAMES[request.rating])
        return run_pb2.RateRunResponse()

    async def ListConfirmations(self, request: run_pb2.ListConfirmationsRequest,
                                context: Context) -> run_pb2.ListConfirmationsResponse:
        return run_pb2.ListConfirmationsResponse(
            items=map(struct, await self._confirmations.list_pending(request.run_id)))

    async def ResolveConfirmation(self, request: run_pb2.ResolveConfirmationRequest,
                                  context: Context) -> run_pb2.ResolveConfirmationResponse:
        return run_pb2.ResolveConfirmationResponse(item=struct(await self._confirmations.resolve(
            request.run_id, request.confirmation_id, approved=request.approved, reason=request.reason,
            result=plain(request.result) if request.HasField("result") else None)))

    async def AnswerQuestion(self, request: run_pb2.AnswerQuestionRequest,
                             context: Context) -> run_pb2.AnswerQuestionResponse:
        answers = [{"question_id": item.question_id, "selected_option_ids": list(item.selected_option_ids),
                    "text": item.text} for item in request.answers]
        return run_pb2.AnswerQuestionResponse(item=struct(await self._answers.answer(
            request.run_id, request.confirmation_id, answers=answers,
            file_ids=[item.file_id for item in request.attachments])))
