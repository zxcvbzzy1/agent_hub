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
    return f"{prompt}\n\n图片引用：\n" + "\n".join(f"- {ref.describe()}" for ref in images)


async def load_agent_images(runtime: ImageRuntime, agent: Agent, images: Sequence[ImageReference]) -> list[str]:
    """返回每张图片的编号和来源。加载后的图片从下一次推理开始可见。"""
    return agent.add_images(await runtime.load(list(dict.fromkeys(images)), agent.work_path))
