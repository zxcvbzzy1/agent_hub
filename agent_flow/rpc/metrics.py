"""模型性能统计。"""
from __future__ import annotations

import grpc

from application.metrics.service import ModelPerformanceService
from gen.agentflow.v1 import metrics_pb2, metrics_pb2_grpc
from rpc.convert import struct


class MetricsServicer(metrics_pb2_grpc.MetricsServiceServicer):
    def __init__(self, performance: ModelPerformanceService):
        self._performance = performance

    async def GetModelPerformance(self, request: metrics_pb2.GetModelPerformanceRequest,
                                  context: grpc.aio.ServicerContext) -> metrics_pb2.GetModelPerformanceResponse:
        return metrics_pb2.GetModelPerformanceResponse(item=struct(await self._performance.report(
            request.user_id, request.range, request.utc_offset_minutes)))
