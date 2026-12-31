"""按内容摘要保存输入文件。"""
from __future__ import annotations

import os
import re
import shutil
from pathlib import Path

from infra.storage.workspaces import file_sha256, temporary_file

_DIGEST = re.compile(r"[0-9a-f]{64}")


class LocalFileStore:
    def __init__(self, root: Path):
        self._root = root.expanduser().resolve()

    def path(self, sha256: str) -> Path:
        if not _DIGEST.fullmatch(sha256):
            raise ValueError("sha256 格式无效")
        return self._root / sha256[:2] / sha256

    def has(self, sha256: str) -> bool:
        return self.path(sha256).is_file()

    def put(self, sha256: str, source: Path) -> Path:
        target = self.path(sha256)
        if file_sha256(source) != sha256:
            raise ValueError("文件内容与 sha256 不一致")
        target.parent.mkdir(parents=True, exist_ok=True)
        if not target.is_file():
            os.replace(source, target)
        return target

    def exposed_name(self, sha256: str, name: str) -> str:
        """名称来自用户，只取最后一段。"""
        safe = Path(name.replace("\\", "/")).name.replace("\x00", "")
        return safe if safe not in {"", ".", ".."} else sha256[:12]

    def expose(self, sha256: str, directory: Path, name: str) -> Path:
        """复制一份给智能体使用，它的修改不会影响原文件。"""
        source = self.path(sha256)
        if not source.is_file():
            raise ValueError(f"文件内容不存在: {name}")
        directory.mkdir(parents=True, exist_ok=True)
        target = directory / self.exposed_name(sha256, name)
        if not target.exists():
            shutil.copyfile(source, target)
        return target

    def delete(self, sha256: str) -> None:
        self.path(sha256).unlink(missing_ok=True)

    def temporary(self) -> Path:
        return temporary_file(self._root / ".tmp")
