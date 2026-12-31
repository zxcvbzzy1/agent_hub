"""工作目录的磁盘实现。所有路径都限制在目录内，符号链接也不能指到外面。"""
from __future__ import annotations

import hashlib
import os
import shutil
import tempfile
from collections.abc import Iterator
from pathlib import Path
from typing import Any

from application.ports.files import FileConflict

CHUNK_BYTES = 256 * 1024
HIDDEN = frozenset({".git", ".agent_inputs"})


def file_sha256(path: Path) -> str:
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def temporary_file(directory: Path) -> Path:
    directory.mkdir(parents=True, exist_ok=True)
    handle, name = tempfile.mkstemp(dir=directory, prefix=".tmp-")
    os.close(handle)
    return Path(name)


class LocalWorkspaceStorage:
    def __init__(self, root: Path, allowed_roots: list[Path] = ()):
        """allowed_roots 是允许登记的本机已有目录；为空时不允许登记。"""
        self._root = root.expanduser().resolve()
        self._allowed = [item.expanduser().resolve() for item in allowed_roots]
        self._temporary = self._root / ".tmp"

    # ── 目录 ─────────────────────────────────────────────────────

    def managed_path(self, workspace_id: str) -> str:
        return str(self._root / workspace_id)

    def create_managed(self, workspace_id: str) -> str:
        path = self.managed_path(workspace_id)
        Path(path).mkdir(parents=True, exist_ok=False)
        return path

    def register_existing(self, path: str) -> str:
        target = Path(path).expanduser().resolve()
        if not any(target.is_relative_to(root) for root in self._allowed):
            raise ValueError("这个目录不在 workspace.allowed_roots 允许的范围内")
        if not target.is_dir():
            raise ValueError("目录不存在")
        return str(target)

    def remove_managed(self, workspace_id: str) -> None:
        target = (self._root / workspace_id).resolve()
        if target.parent != self._root:
            raise ValueError("工作目录编号无效")
        shutil.rmtree(target, ignore_errors=True)

    # ── 路径 ─────────────────────────────────────────────────────

    def resolve(self, root: str, relative: str) -> Path:
        if "\x00" in relative:
            raise ValueError("路径无效")
        base = Path(root).resolve()
        target = (base / Path(relative).expanduser()).resolve()
        if not target.is_relative_to(base):
            raise ValueError(f"路径越界: {relative}")
        return target

    def relative(self, root: str, path: Path) -> str:
        return path.relative_to(Path(root).resolve()).as_posix()

    def _file(self, root: str, relative: str) -> Path:
        path = self.resolve(root, relative)
        if not path.is_file():
            raise FileNotFoundError(f"文件不存在: {relative}")
        return path

    # ── 读取 ─────────────────────────────────────────────────────

    def list(self, root: str, relative: str, *, recursive: bool, limit: int) -> list[dict[str, Any]]:
        base = self.resolve(root, relative)
        if not base.is_dir():
            raise FileNotFoundError(f"目录不存在: {relative}")
        items: list[dict[str, Any]] = []
        for directory, folders, files in os.walk(base):
            folders[:] = sorted(name for name in folders if name not in HIDDEN)
            for name, is_directory in [*((name, True) for name in folders), *((name, False) for name in sorted(files))]:
                if len(items) >= limit:
                    return items
                path = Path(directory) / name
                stat = path.lstat()
                items.append({"path": path.relative_to(Path(root).resolve()).as_posix(), "is_dir": is_directory,
                              "size": 0 if is_directory else stat.st_size, "modified_at": stat.st_mtime})
            if not recursive:
                break
        return items

    def stat(self, root: str, relative: str) -> dict[str, Any]:
        path = self._file(root, relative)
        stat = path.stat()
        return {"path": self.relative(root, path), "is_dir": False, "size": stat.st_size,
                "modified_at": stat.st_mtime, "sha256": file_sha256(path)}

    def read(self, root: str, relative: str) -> Iterator[bytes]:
        path = self._file(root, relative)

        def chunks() -> Iterator[bytes]:
            with path.open("rb") as stream:
                while chunk := stream.read(CHUNK_BYTES):
                    yield chunk
        return chunks()

    def read_text(self, path: Path) -> str:
        return path.read_text(encoding="utf-8", errors="replace") if path.is_file() else ""

    # ── 写入 ─────────────────────────────────────────────────────

    def write(self, root: str, relative: str, source: Path, *, base_sha256: str | None) -> str:
        target = self.resolve(root, relative)
        if target.is_dir() or target == Path(root).resolve():
            raise ValueError("目标是目录")
        if base_sha256 is not None:
            current = file_sha256(target) if target.is_file() else ""
            if current != base_sha256:
                raise FileConflict(f"文件已经被修改: {relative}", current)
        digest = file_sha256(source)
        target.parent.mkdir(parents=True, exist_ok=True)
        # 先复制到同一目录再替换，读取方不会看到写了一半的文件。
        staged = temporary_file(target.parent)
        try:
            shutil.copyfile(source, staged)
            staged.chmod(target.stat().st_mode if target.is_file() else 0o644)
            staged.replace(target)
        finally:
            staged.unlink(missing_ok=True)
        return digest

    def write_text(self, path: Path, content: str) -> None:
        path.parent.mkdir(parents=True, exist_ok=True)
        staged = temporary_file(path.parent)
        try:
            staged.write_text(content, encoding="utf-8", newline="")
            staged.chmod(path.stat().st_mode if path.is_file() else 0o644)
            staged.replace(path)
        finally:
            staged.unlink(missing_ok=True)

    def temporary(self) -> Path:
        return temporary_file(self._temporary)
