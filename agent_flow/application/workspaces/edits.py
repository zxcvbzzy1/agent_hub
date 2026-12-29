"""人和智能体共同修改文件：先提出修改，用户确认后才写入，每次写入留一份快照。"""
from __future__ import annotations

import hashlib
import time
import uuid
from collections import OrderedDict
from dataclasses import dataclass
from typing import Any

from application.ports.files import EditHistory, FileConflict, WorkspaceStorage
from application.workspaces.service import WorkspaceService

MAX_PENDING = 1000


def text_digest(text: str) -> str:
    return hashlib.sha256(text.encode("utf-8", errors="replace")).hexdigest()


@dataclass(frozen=True)
class PendingEdit:
    edit_id: str
    root: str
    path: str
    after: str
    base_sha: str
    instruction: str


class FileEditService:
    """待确认的修改只保存在内存里，进程重启后失效，需要重新生成。"""

    def __init__(self, workspaces: WorkspaceService, storage: WorkspaceStorage, history: EditHistory):
        self._workspaces, self._storage, self._history = workspaces, storage, history
        self._pending: OrderedDict[str, PendingEdit] = OrderedDict()

    # ── 智能体使用 ───────────────────────────────────────────────

    def read(self, root: str, path: str) -> tuple[str, str]:
        """返回相对路径和当前内容，文件不存在时内容为空。"""
        target = self._storage.resolve(root, path)
        return self._storage.relative(root, target), self._storage.read_text(target)

    def exists(self, root: str, path: str) -> bool:
        return self._storage.resolve(root, path).is_file()

    def propose(self, root: str, path: str, after: str, instruction: str = "") -> tuple[PendingEdit, str] | None:
        """登记一处修改，返回它和修改前的内容；内容没有变化时返回 None。"""
        display, before = self.read(root, path)
        if before == after:
            return None
        edit = PendingEdit(uuid.uuid4().hex, root, display, after, text_digest(before), instruction)
        self._pending[edit.edit_id] = edit
        while len(self._pending) > MAX_PENDING:
            self._pending.popitem(last=False)
        return edit, before

    def history_in(self, root: str, path: str) -> dict[str, Any]:
        target = self._storage.resolve(root, path)
        return {"file_path": self._storage.relative(root, target), "versions": self._history.versions(root, target)}

    def revert_in(self, root: str, path: str, version: int) -> dict[str, Any]:
        content = self._history.snapshot(root, self._storage.resolve(root, path), version)
        if content is None:
            raise KeyError(f"版本 v{version} 不存在")
        result = self._write(root, path, content, note=f"回退到 v{version}")
        return {**result, "reverted_to": version, "content": content}

    # ── 用户使用 ─────────────────────────────────────────────────

    def apply(self, workspace_id: str, owner_id: str, edit_id: str) -> dict[str, Any]:
        """写入的内容和路径都取自登记的修改，调用方不能指定。"""
        root = self._workspaces.path_for(workspace_id, owner_id)
        edit = self._pending.get(edit_id)
        if edit is None or edit.root != root:
            raise KeyError("该修改提案已失效，请让 Agent 重新生成")
        result = self._write(root, edit.path, edit.after, base_sha=edit.base_sha, edit_id=edit_id, note=edit.instruction)
        self._pending.pop(edit_id, None)
        return result

    def save(self, workspace_id: str, owner_id: str, path: str, content: str, base_sha: str = "") -> dict[str, Any]:
        root = self._workspaces.path_for(workspace_id, owner_id)
        return self._write(root, path, content, base_sha=base_sha, note="文档编辑回写")

    def history(self, workspace_id: str, owner_id: str, path: str) -> dict[str, Any]:
        return self.history_in(self._workspaces.path_for(workspace_id, owner_id), path)

    def revert(self, workspace_id: str, owner_id: str, path: str, version: int) -> dict[str, Any]:
        return self.revert_in(self._workspaces.path_for(workspace_id, owner_id), path, version)

    def _write(self, root: str, path: str, content: str, *, base_sha: str = "", edit_id: str = "",
               note: str = "") -> dict[str, Any]:
        target = self._storage.resolve(root, path)
        display, current = self._storage.relative(root, target), self._storage.read_text(target)
        current_sha = text_digest(current)
        if base_sha and current_sha != base_sha:
            raise FileConflict(f"文件已经被修改，请基于最新内容重新操作：{display}", current_sha)
        self._storage.write_text(target, content)
        version = self._history.record(root, target, content, base_sha=current_sha,
                                       edit_id=edit_id or uuid.uuid4().hex, note=note)
        return {"status": "applied", "file_path": display, "version": version, "applied_sha": text_digest(content),
                "bytes": len(content.encode("utf-8")), "applied_at": time.time()}
