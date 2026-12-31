"""导出训练数据。"""
from __future__ import annotations

import tempfile
from collections.abc import AsyncIterator
from dataclasses import asdict
from pathlib import Path

import grpc

from application.training.service import TrainingExportService, TrainingQuery
from gen.agentflow.v1 import training_pb2 as pb
from gen.agentflow.v1 import training_pb2_grpc
from rpc.convert import struct
from rpc.transfer import send_file

Context = grpc.aio.ServicerContext


def _query(message: pb.TrainingQuery) -> TrainingQuery:
    if not message.owner_id:
        raise ValueError("缺少 owner_id")
    return TrainingQuery(
        format=message.format, owner_id=message.owner_id, run_ids=tuple(message.run_ids),
        since=message.since.ToMicroseconds() / 1e6 if message.HasField("since") else None,
        until=message.until.ToMicroseconds() / 1e6 if message.HasField("until") else None,
        include_failed=message.include_failed, include_reasoning=message.include_reasoning)


class TrainingServicer(training_pb2_grpc.TrainingServiceServicer):
    def __init__(self, training: TrainingExportService):
        self._training = training

    async def PreviewTrainingExport(self, request: pb.PreviewTrainingExportRequest,
                                    context: Context) -> pb.PreviewTrainingExportResponse:
        return pb.PreviewTrainingExportResponse(item=struct(asdict(await self._training.preview(_query(request.query)))))

    async def ExportTrainingData(self, request: pb.ExportTrainingDataRequest,
                                 context: Context) -> AsyncIterator[pb.ExportTrainingDataResponse]:
        # 全部写完才开始发送，中途失败时对方不会收到不完整的文件。
        with tempfile.TemporaryDirectory(prefix="training-export-") as directory:
            path = Path(directory) / "train.zip"
            with path.open("wb") as output:
                await self._training.export(_query(request.query), output)
            async for item in send_file(path):
                yield pb.ExportTrainingDataResponse(**item)
