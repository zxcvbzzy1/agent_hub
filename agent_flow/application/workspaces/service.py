"""智能体的工作目录。其他人的目录按不存在处理。"""
from __future__ import annotations

import uuid
from collections.abc import Iterator
from pathlib import Path
from typing import Any

from application.ports.files import WorkspaceStorage
from application.ports.repositories import WorkspaceRepository

LIST_LIMIT = 2000


class WorkspaceService:
    def __init__(self, workspaces: WorkspaceRepository, storage: WorkspaceStorage):
        self._workspaces, self._storage = workspaces, storage

    def create(self, owner_id: str, *, path: str = "") -> dict[str, Any]:
        """不给路径时新建一个受管目录；给出路径时登记本机已有的目录。"""
        if not owner_id:
            raise ValueError("缺少所有者")
        if path:
            path = self._storage.register_existing(path)
            existing = self._workspaces.find_by_path(owner_id, path)
            if existing:
                return existing
        workspace_id = uuid.uuid4().hex
        return self._workspaces.create({
            "workspace_id": workspace_id, "owner_id": owner_id, "managed": not path,
            "path": path or self._storage.create_managed(workspace_id)})

    def get(self, workspace_id: str, owner_id: str) -> dict[str, Any]:
        record = self._workspaces.get(workspace_id)
        if record is None or record["owner_id"] != owner_id:
            raise KeyError("工作目录不存在")
        return record

    def path_for(self, workspace_id: str, owner_id: str) -> str:
        """受管目录按当前配置的位置计算，更换 workspace.root 并移动目录后不用修改记录。"""
        record = self.get(workspace_id, owner_id)
        return self._storage.managed_path(workspace_id) if record["managed"] else record["path"]

    def delete(self, workspace_id: str, owner_id: str) -> None:
        """只删除受管目录里的文件，用户自己的目录只取消登记。"""
        record = self.get(workspace_id, owner_id)
        if record["managed"]:
            self._storage.remove_managed(workspace_id)
        self._workspaces.delete(workspace_id)

    def list_files(self, workspace_id: str, owner_id: str, path: str = "", *, recursive: bool = False) -> list[dict[str, Any]]:
        return self._storage.list(self.path_for(workspace_id, owner_id), path, recursive=recursive, limit=LIST_LIMIT)

    def open_file(self, workspace_id: str, owner_id: str, path: str) -> tuple[dict[str, Any], Iterator[bytes]]:
        root = self.path_for(workspace_id, owner_id)
        return self._storage.stat(root, path), self._storage.read(root, path)

    def write_file(self, workspace_id: str, owner_id: str, path: str, source: Path, *,
                   base_sha256: str | None = None) -> str:
        """base_sha256 不为 None 时，文件已被改过就拒绝写入。空字符串表示文件必须还不存在。"""
        return self._storage.write(self.path_for(workspace_id, owner_id), path, source, base_sha256=base_sha256)

    def temporary(self) -> Path:
        return self._storage.temporary()
