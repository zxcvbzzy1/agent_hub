"""工作目录、输入文件和技能文件。"""
from __future__ import annotations

from collections.abc import Iterator
from pathlib import Path
from typing import Any, Protocol

from domain.skill import Skill


class FileConflict(Exception):
    """文件在读取之后已经被修改。"""

    def __init__(self, message: str, current_sha256: str = ""):
        super().__init__(message)
        self.current_sha256 = current_sha256


class WorkspaceStorage(Protocol):
    """智能体工作目录所在的磁盘。relative 都是相对路径，越界和符号链接逃逸会被拒绝。"""

    def create_managed(self, workspace_id: str) -> str: ...

    def managed_path(self, workspace_id: str) -> str: ...

    def register_existing(self, path: str) -> str: ...

    def remove_managed(self, workspace_id: str) -> None: ...

    def list(self, root: str, relative: str, *, recursive: bool, limit: int) -> list[dict[str, Any]]: ...

    def read(self, root: str, relative: str) -> Iterator[bytes]: ...

    def stat(self, root: str, relative: str) -> dict[str, Any]: ...

    def write(self, root: str, relative: str, source: Path, *, base_sha256: str | None) -> str: ...

    def read_text(self, path: Path) -> str: ...

    def write_text(self, path: Path, content: str) -> None: ...

    def resolve(self, root: str, relative: str) -> Path:
        """返回目录内的绝对路径，越界时抛 ValueError。"""
        ...

    def relative(self, root: str, path: Path) -> str: ...

    def temporary(self) -> Path: ...


class FileStore(Protocol):
    """按内容摘要保存文件，相同内容只存一份。"""

    def has(self, sha256: str) -> bool: ...

    def path(self, sha256: str) -> Path: ...

    def put(self, sha256: str, source: Path) -> Path: ...

    def exposed_name(self, sha256: str, name: str) -> str:
        """放进目录时使用的文件名。"""
        ...

    def expose(self, sha256: str, directory: Path, name: str) -> Path:
        """把文件放进指定目录供智能体读取，返回实际路径。"""
        ...

    def delete(self, sha256: str) -> None: ...

    def temporary(self) -> Path: ...


class SkillFiles(Protocol):
    def list(self) -> list[Skill]: ...

    def get(self, skill_id: str) -> Skill | None: ...

    def save(self, skill: Skill) -> Skill: ...

    def delete(self, skill_id: str) -> None: ...
