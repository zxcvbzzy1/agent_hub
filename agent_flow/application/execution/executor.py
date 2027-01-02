"""执行一个智能体的一轮任务：召回技能、加载图片、推理、记录对话。"""
from __future__ import annotations

import logging
from collections.abc import Sequence

from application.execution.images import load_agent_images, with_image_references
from application.ports.agents import AgentRunner, ImageRuntime
from domain.agent.agent import Agent
from domain.agent.images import ImageReference
from domain.skill.retriever import BaseSkillRetriever

log = logging.getLogger(__name__)
SKILL_RECALL_COUNT = 3


class AgentExecutionService:
    def __init__(self, runner: AgentRunner, images: ImageRuntime, skills: BaseSkillRetriever):
        self._runner, self._images, self._skills = runner, images, skills

    async def execute(self, agent: Agent, prompt: str, *, images: Sequence[ImageReference] = (),
                      keep_history: bool = True) -> str:
        """返回最终结果，失败时抛出异常。"""
        prompt = with_image_references(prompt, images)
        agent.begin(prompt, keep_history=keep_history)
        if agent.skill_recall_enabled:
            self._recall_skills(agent, prompt)
        if images and agent.visual:
            await self.load_images(agent, images)
        await self._runner.run(agent)
        agent.remember_dialogue(prompt, agent.ctx.task.final)
        return agent.ctx.task.final

    async def load_images(self, agent: Agent, images: Sequence[ImageReference]) -> list[str]:
        return await load_agent_images(self._images, agent, images)

    def _recall_skills(self, agent: Agent, prompt: str) -> None:
        try:
            agent.merge_recalled_skills(self._skills.retrieve(prompt, k=SKILL_RECALL_COUNT, threshold=0.0))
        except Exception:
            log.exception("Skill recall failed agent=%s", agent.id)
