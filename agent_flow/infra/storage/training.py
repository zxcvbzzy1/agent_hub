"""发给模型的图片，按任务分开保存，用来导出训练数据。"""
from __future__ import annotations

import hashlib
import shutil
from pathlib import Path


class LocalTrainingImages:
    """位置是 任务/文件编号的摘要/内容的摘要.扩展名。编号来自外部，不直接用作路径。"""

    def __init__(self, root: Path):
        self._root = root.expanduser().resolve()

    def save(self, run_id: str, file_id: str, suffix: str, content: bytes) -> None:
        directory = self._directory(run_id) / _digest(file_id)
        directory.mkdir(parents=True, exist_ok=True)
        # 先写临时文件，中断时不会留下不完整的图片。
        temporary = directory / ".tmp"
        temporary.write_bytes(content)
        temporary.replace(directory / f"{hashlib.sha256(content).hexdigest()}.{suffix}")

    def find(self, run_id: str, file_id: str) -> Path | None:
        return next((self._directory(run_id) / _digest(file_id)).glob("[0-9a-f]*.*"), None)

    def delete_run(self, run_id: str) -> None:
        shutil.rmtree(self._directory(run_id), ignore_errors=True)

    def _directory(self, run_id: str) -> Path:
        return self._root / _digest(run_id)


def _digest(value: str) -> str:
    return hashlib.sha256(value.encode()).hexdigest()
