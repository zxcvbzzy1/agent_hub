"""file 工具的文件操作，在本机执行。"""
from __future__ import annotations

from collections.abc import Callable
from pathlib import Path
from typing import Any

from infra.files import operations

_OPERATIONS: dict[str, Callable[[dict[str, Any], Path], str]] = {
    "read": lambda p, root: operations.read_file(p["path"], root, p.get("start_line"), p.get("end_line")),
    "write": lambda p, root: operations.write_file(p["path"], p["content"], root),
    "append": lambda p, root: operations.append_file(p["path"], p["content"], root),
    "edit": lambda p, root: operations.edit_file(
        p["path"], p["old_string"], p["new_string"], root, bool(p.get("replace_all", False))),
    "apply_patch": lambda p, root: "已应用补丁，改动文件:\n" + "\n".join(operations.apply_patch(p["patch"], root)),
    "list_dir": lambda p, root: operations.list_dir(p.get("path", "."), root, bool(p.get("recursive"))),
    "glob": lambda p, root: operations.match_files(p["pattern"], root, p.get("path")),
    "search_text": lambda p, root: operations.search_text(
        p["pattern"], root, p.get("path"), bool(p.get("regex")), p.get("glob"), p.get("max_results")),
}


class LocalWorkFiles:
    def execute(self, operation: str, params: dict[str, Any], root: Path) -> str:
        return _OPERATIONS[operation](params, root)

    def outside_targets(self, operation: str, params: dict[str, Any], root: Path) -> list[str]:
        return operations.outside_targets(operation, params, root)
