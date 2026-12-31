"""把用户提供的图片交给智能体。"""
from __future__ import annotations

from collections.abc import Sequence

from application.ports.agents import ImageRuntime
from domain.agent.agent import Agent
from domain.agent.images import ImageReference


def with_image_references(prompt: str, images: Sequence[ImageReference]) -> str:
    """写明图片引用，不能看图的智能体可以转交给能看图的。"""
    if not images:
        return prompt
    return f"{prompt}\n\n图片引用：\n" + "\n".join(f"- {ref.kind}: {ref.value}" for ref in images)


async def load_agent_images(runtime: ImageRuntime, agent: Agent, images: Sequence[ImageReference]) -> None:
    """加载后的图片从下一次推理开始可见。"""
    pending = [ref for ref in dict.fromkeys(images) if ref not in agent.image_files]
    file_ids = await runtime.load(pending, agent.work_path)
    agent.image_files.update(zip(pending, file_ids))
