"""部署目录的准备和打包。"""
from __future__ import annotations

import tempfile
import zipfile
from pathlib import Path
from typing import Any


class LocalDeploymentFiles:
    def __init__(self, root: Path):
        """root 存放直接用文件内容创建的部署。"""
        self._root = root

    def prepare(self, deployment_id: str, base: Path, source: str, files: dict[str, Any]) -> Path:
        base = base.resolve()
        directory = _inside(base, source, "source_dir") if source else _referenced_directory(base, files)
        if directory is None:
            directory = self._root / deployment_id
            directory.mkdir(parents=True)
        elif not directory.is_dir():
            raise ValueError(f"source_dir 不存在或不是目录: {source or directory.name}")
        for name, content in files.items():
            # 没有内容表示只引用已经存在的文件。
            if not isinstance(name, str) or not name.strip() or content is None:
                continue
            target = _inside(directory, name.strip(), "文件路径")
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(content if isinstance(content, str) else str(content), encoding="utf-8")
        return directory

    def archive(self, directory: Path) -> Path:
        files = [path for path in sorted(directory.rglob("*")) if path.is_file() and not path.is_symlink()]
        if not files:
            raise KeyError("部署目录为空或已被清理")
        with tempfile.NamedTemporaryFile(prefix="deployment-", suffix=".zip", delete=False) as target:
            with zipfile.ZipFile(target, "w", zipfile.ZIP_DEFLATED) as bundle:
                for path in files:
                    bundle.write(path, path.relative_to(directory))
            return Path(target.name)


def _inside(base: Path, value: str, label: str) -> Path:
    path = (base / Path(value).expanduser()).resolve()
    if not path.is_relative_to(base):
        raise ValueError(f"{label} 必须位于工作目录内: {value}")
    return path


def _referenced_directory(base: Path, files: dict[str, Any]) -> Path | None:
    """files 引用了已经存在的文件时，用它们共同所在的目录。"""
    parents = set()
    for name, content in files.items():
        if isinstance(name, str) and name.strip() and (content is None or Path(name.strip()).is_absolute()):
            parents.add(_inside(base, name.strip(), "文件路径").parent)
    return parents.pop() if len(parents) == 1 else None
