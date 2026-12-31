"""用户发来的文件。内容按摘要保存，运行开始时放进工作目录。"""
from __future__ import annotations

from pathlib import Path
from typing import Any

from application.ports.files import FileStore
from application.ports.repositories import InputFileRepository
from domain.agent.images import ImageReference

INPUT_DIRECTORY = ".agent_inputs"
IMAGE_TYPES = frozenset({"image/jpeg", "image/png", "image/gif", "image/webp"})


class InputFileService:
    def __init__(self, files: InputFileRepository, store: FileStore):
        self._files, self._store = files, store

    def missing(self, owner_id: str, items: list[dict[str, Any]]) -> list[str]:
        """返回还需要上传内容的 file_id；内容相同的文件只需要登记。"""
        missing = []
        for item in items:
            record = self._files.get(item["file_id"])
            if record and record["owner_id"] == owner_id and self._store.has(record["sha256"]):
                continue
            missing.append(item["file_id"])
        return missing

    def save(self, *, owner_id: str, file_id: str, name: str, mime_type: str, sha256: str, source: Path) -> dict[str, Any]:
        existing = self._files.get(file_id)
        if existing and (existing["owner_id"] != owner_id or existing["sha256"] != sha256):
            raise ValueError("file_id 已被使用")
        self._store.put(sha256, source)
        return self._files.save({"file_id": file_id, "owner_id": owner_id, "name": name or file_id,
                                 "mime_type": mime_type, "sha256": sha256})

    def delete(self, file_id: str, owner_id: str) -> None:
        record = self._files.get(file_id)
        if record is None or record["owner_id"] != owner_id:
            return
        self._files.delete(file_id)
        if not self._files.sha_in_use(record["sha256"]):
            self._store.delete(record["sha256"])

    @staticmethod
    def exposed_path(work_path: str, file_id: str) -> Path:
        """图片引用的 upload 类型用它找到文件。只认已经放进这个工作目录的文件，不会读到别人的。"""
        directory = Path(work_path) / INPUT_DIRECTORY
        folder = directory / file_id
        if file_id in {"", ".", ".."} or folder.parent != directory or not folder.is_dir():
            raise ValueError(f"文件不存在: {file_id}")
        return next((path for path in folder.iterdir() if path.is_file()), folder)

    def temporary(self) -> Path:
        return self._store.temporary()

    def prepare(self, record: dict[str, Any]) -> tuple[str, list[ImageReference]]:
        """把文件放进工作目录，并在提示词里写明位置。"""
        prompt, lines, images = record["prompt"], [], []
        for file_id in record["input_file_ids"]:
            item = self.expose(record["owner_id"], record["workspace_path"], file_id)
            lines.append(f"- {item['name']}（{item['mime_type'] or '未知类型'}）：{item['path']}")
            if item["mime_type"] in IMAGE_TYPES:
                images.append(ImageReference("upload", file_id))
        if lines:
            prompt = f"{prompt}\n\n用户上传的文件，已放在工作目录里：\n" + "\n".join(lines)
        return prompt, images

    def locate(self, owner_id: str, file_id: str) -> dict[str, Any] | None:
        """文件的原始内容，name 是它在工作目录里的名称。已经删除或不属于这个用户时返回 None。"""
        item = self._files.get(file_id)
        if item is None or item["owner_id"] != owner_id or not self._store.has(item["sha256"]):
            return None
        return {"name": self._store.exposed_name(item["sha256"], item["name"]), "mime_type": item["mime_type"],
                "sha256": item["sha256"], "path": self._store.path(item["sha256"])}

    def expose(self, owner_id: str, work_path: str, file_id: str) -> dict[str, Any]:
        item = self._files.get(file_id)
        if item is None or item["owner_id"] != owner_id:
            raise ValueError(f"文件还没有上传: {file_id}")
        path = self._store.expose(item["sha256"], Path(work_path) / INPUT_DIRECTORY / file_id, item["name"])
        return {"file_id": file_id, "name": item["name"], "mime_type": item["mime_type"], "path": str(path)}
