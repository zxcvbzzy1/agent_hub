"""执行一个智能体的一轮任务：召回技能、加载图片、推理、记录对话。"""
from __future__ import annotations

import logging
from collections.abc import Sequence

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
        if images:
            references = "\n".join(f"- {ref.kind}: {ref.value}" for ref in images)
            prompt = f"{prompt}\n\n图片引用：\n{references}"
        agent.begin(prompt, keep_history=keep_history)
        if agent.skill_recall_enabled:
            self._recall_skills(agent, prompt)
        if images and agent.visual:
            await self.load_images(agent, images)
        await self._runner.run(agent)
        agent.remember_dialogue(prompt, agent.states["final"])
        return agent.states["final"]

    async def load_images(self, agent: Agent, images: Sequence[ImageReference]) -> None:
        """加载后的图片从下一次推理开始可见。"""
        pending = [ref for ref in dict.fromkeys(images) if ref not in agent.image_files]
        file_ids = await self._images.load(pending, agent.work_path)
        agent.image_files.update(zip(pending, file_ids))

    def _recall_skills(self, agent: Agent, prompt: str) -> None:
        try:
            agent.merge_recalled_skills(self._skills.retrieve(prompt, k=SKILL_RECALL_COUNT, threshold=0.0))
        except Exception:
            log.exception("Skill recall failed agent=%s", agent.id)
