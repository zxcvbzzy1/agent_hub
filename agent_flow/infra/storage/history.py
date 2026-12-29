"""文件修改的快照，保存在工作目录里，随目录一起移动。"""
from __future__ import annotations

import hashlib
import json
import logging
import time
from pathlib import Path
from typing import Any

from infra.storage.workspaces import HISTORY_DIRECTORY

log = logging.getLogger(__name__)


class LocalEditHistory:
    def record(self, root: str, path: Path, content: str, *, base_sha: str, edit_id: str, note: str) -> int:
        """返回新版本号。快照失败不影响已经完成的写入，返回 0。"""
        try:
            directory = self._directory(root, path)
            directory.mkdir(parents=True, exist_ok=True)
            versions = self.versions(root, path)
            version = max((item["version"] for item in versions), default=0) + 1
            data = content.encode("utf-8")
            (directory / f"v{version}.snapshot").write_bytes(data)
            versions.append({"version": version, "edit_id": edit_id, "created_at": time.time(), "base_sha": base_sha,
                             "result_sha": hashlib.sha256(data).hexdigest(), "note": note, "bytes": len(data)})
            index = {"file_path": path.name, "versions": versions}
            (directory / "index.json").write_text(json.dumps(index, ensure_ascii=False, indent=2), encoding="utf-8")
            return version
        except OSError:
            log.exception("Cannot record edit history")
            return 0

    def versions(self, root: str, path: Path) -> list[dict[str, Any]]:
        try:
            index = json.loads((self._directory(root, path) / "index.json").read_text(encoding="utf-8"))
        except (OSError, ValueError):
            return []
        return sorted(index.get("versions") or [], key=lambda item: item["version"])

    def snapshot(self, root: str, path: Path, version: int) -> str | None:
        target = self._directory(root, path) / f"v{int(version)}.snapshot"
        return target.read_bytes().decode("utf-8") if target.is_file() else None

    @staticmethod
    def _directory(root: str, path: Path) -> Path:
        base = Path(root).resolve()
        key = hashlib.sha256(path.relative_to(base).as_posix().encode()).hexdigest()[:16]
        return base / HISTORY_DIRECTORY / "files" / key
