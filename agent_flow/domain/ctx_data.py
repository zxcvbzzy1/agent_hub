"""Ctx 里各组数据的结构。都不能修改，更新时整组替换。"""
from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any


@dataclass(frozen=True)
class KnowledgeSource:
    """这次运行可以查的一个知识库。"""

    base_id: str
    name: str
    description: str = ""


@dataclass(frozen=True)
class MemoryDocumentSnapshot:
    """运行开始时读取的长期记忆文件，同一次运行里不再变化。"""

    revision: int = 0
    content: str = ""
    file_path: str = ""
    block_ids: tuple[str, ...] = field(default_factory=tuple)


@dataclass(frozen=True)
class RunScope:
    """同一次运行里所有智能体共用的信息。"""

    run_id: str
    work_path: str
    pinned_context: tuple[str, ...] = ()
    memory: MemoryDocumentSnapshot = field(default_factory=MemoryDocumentSnapshot)
    memory_enabled: bool = False
    owner_id: str = ""
    workspace_id: str = ""
    # 这次可以查的知识库，为空时不提供查资料的工具。
    knowledge: tuple[KnowledgeSource, ...] = ()
    # 所属的会话，用来查找会话里已经允许的操作。
    conversation_id: str = ""

    def __post_init__(self):
        if not self.run_id or not self.work_path:
            raise ValueError("必须指定运行编号和工作目录")


@dataclass(frozen=True)
class Delegate:
    """主智能体可以请来协助的智能体。required 表示用户点名，必须参与。"""

    agent_id: str
    name: str
    description: str = ""
    required: bool = False


@dataclass(frozen=True)
class PeerConversation:
    """同一组里的另一个会话。来源会话和它派发的子会话是一组，lead 表示它是派发当前会话的来源会话。"""

    conversation_id: str
    title: str
    running: bool = False
    lead: bool = False


@dataclass(frozen=True)
class MaterialData:
    """组装智能体时准备好的材料。临时智能体没有这些内容。"""

    pinned: tuple[str, ...] = ()
    # 长期记忆文件的正文。
    memory: str = ""
    delegates: tuple[Delegate, ...] = ()
    peers: tuple[PeerConversation, ...] = ()


@dataclass(frozen=True)
class TaskData:
    """智能体当前这一轮任务的进展。"""

    prompt: str = ""
    final: str = ""
    is_finished: bool = False
    finish_reason: str = ""
    tool_history: tuple[str, ...] = ()
    last_tool_ok: bool = True
    # 连续失败的工具调用次数。
    retry: int = 0


@dataclass(frozen=True)
class PlanData:
    """计划模式的进展，只有编排者有内容。"""

    plan: dict[str, Any] = field(default_factory=dict)
    # 执行者编号 -> 名称、说明和执行情况。
    executors: dict[str, dict[str, Any]] = field(default_factory=dict)
    # 正在执行的步骤。并行的步骤各用一份 Ctx 副本。
    current_step: dict[str, Any] | None = None
