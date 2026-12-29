"""用户回答智能体的提问，可以附带文件。"""
from __future__ import annotations

import asyncio
from typing import Any

from application.events import HumanConfirmationService
from application.ports.repositories import RunRepository
from application.workspaces.inputs import InputFileService


class QuestionAnswerService:
    def __init__(self, runs: RunRepository, inputs: InputFileService, confirmations: HumanConfirmationService):
        self._runs, self._inputs, self._confirmations = runs, inputs, confirmations

    async def answer(self, run_id: str, confirmation_id: str, *, answers: list[dict[str, Any]],
                     file_ids: list[str]) -> dict[str, Any]:
        attachments = await asyncio.to_thread(self._attachments, run_id, file_ids) if file_ids else []
        return await self._confirmations.answer(run_id, confirmation_id, answers=answers, attachments=attachments)

    def _attachments(self, run_id: str, file_ids: list[str]) -> list[dict[str, Any]]:
        """文件放进这次运行的工作目录，智能体从回答里得到位置。"""
        run = self._runs.get(run_id)
        if run is None:
            raise KeyError("运行不存在")
        return [self._inputs.expose(run["owner_id"], run["workspace_path"], file_id) for file_id in file_ids]
