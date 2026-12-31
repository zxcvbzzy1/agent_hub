"""file 工具：一组参数清晰的文件操作，避免把大段内容塞进一条 shell 命令。"""
from __future__ import annotations

import asyncio
from collections.abc import Callable
from pathlib import Path
from typing import Any

from application.ports.agents import ToolBinding
from domain.agent.agent import Agent
from domain.permission import Permission
from domain.tool import ReviewDecision, Tool, ToolContext, ToolError
from infra.tools import file_operations as operations

FILE = Tool(
    name="file",
    description=(
        "统一文件操作工具，通过 operation 字段选择操作类型，支持 read / write / append / "
        "edit / apply_patch / list_dir / glob / search_text 等操作。\n"
        "为什么使用此工具而非 bash：避免把大段内容塞进单个 shell 参数造成 JSON 解析失败，"
        "参数清晰隔离。\n"
        "路径处理：绝对路径直接使用；相对路径相对于 agent 工作目录解析；"
        "永远不会因为路径在工作目录之外而拒绝。"
    ),
    field="system",
    input_schema={
        "type": "object",
        "required": ["operation"],
        "properties": {
            "operation": {
                "type": "string",
                "enum": [
                    "read",
                    "write",
                    "append",
                    "edit",
                    "apply_patch",
                    "list_dir",
                    "glob",
                    "search_text",
                ],
                "description": "要执行的文件操作",
            },
            "read": {
                "type": "object",
                "description": "读取文本文件内容的参数。可选 start_line / end_line（1 起始、闭区间）只读取某一行范围。超大输出会截断。路径可为绝对路径或相对于工作目录的相对路径。",
                "properties": {
                    "path": {"type": "string", "description": "文件路径（绝对或相对工作目录）"},
                    "start_line": {"type": "integer", "description": "起始行，1 起始、闭区间（可选）"},
                    "end_line": {"type": "integer", "description": "结束行，1 起始、闭区间（可选）"},
                },
            },
            "write": {
                "type": "object",
                "description": "写入文本文件（utf-8）的参数，会自动创建父目录并覆盖原内容。路径可为绝对路径或相对于工作目录的相对路径。必填：path、content。",
                "properties": {
                    "path": {"type": "string", "description": "文件路径（绝对或相对工作目录）"},
                    "content": {"type": "string", "description": "要写入的完整内容"},
                },
            },
            "append": {
                "type": "object",
                "description": "向文本文件追加内容（utf-8）的参数，文件不存在时会创建（含父目录）。路径可为绝对路径或相对于工作目录的相对路径。必填：path、content。",
                "properties": {
                    "path": {"type": "string", "description": "文件路径（绝对或相对工作目录）"},
                    "content": {"type": "string", "description": "要追加的内容"},
                },
            },
            "edit": {
                "type": "object",
                "description": "在文件中把 old_string 替换为 new_string 的参数。默认只替换一处，若 old_string 出现多次且未设置 replace_all 会报错并要求更唯一的字符串或开启 replace_all。路径可为绝对路径或相对于工作目录的相对路径。必填：path、old_string、new_string。",
                "properties": {
                    "path": {"type": "string", "description": "文件路径（绝对或相对工作目录）"},
                    "old_string": {"type": "string", "description": "要被替换的原文本"},
                    "new_string": {"type": "string", "description": "替换后的新文本"},
                    "replace_all": {
                        "type": "boolean",
                        "description": "是否替换全部匹配，默认 false",
                    },
                },
            },
            "apply_patch": {
                "type": "object",
                "description": "应用一个统一格式（unified diff，git 风格）补丁的参数，可一次包含多个文件。纯 Python 实现，按文件原子应用。支持修改已有文件和创建新文件（源为 /dev/null）。必填：patch。",
                "properties": {
                    "patch": {
                        "type": "string",
                        "description": "统一格式 diff 文本，含 --- a/path、+++ b/path 头和 @@ hunk",
                    },
                },
            },
            "list_dir": {
                "type": "object",
                "description": "列出目录下的条目的参数，包含名称、类型（file/dir）和文件大小。可选 recursive 递归列出。路径可为绝对路径或相对于工作目录的相对路径，默认 '.'。",
                "properties": {
                    "path": {"type": "string", "description": "目录路径，默认 '.'（相对工作目录）"},
                    "recursive": {"type": "boolean", "description": "是否递归，默认 false"},
                },
            },
            "glob": {
                "type": "object",
                "description": "按 glob 模式匹配文件的参数（支持 ** 递归）。可选 path 作为基准目录，默认工作目录。返回匹配到的路径列表。必填：pattern。",
                "properties": {
                    "pattern": {"type": "string", "description": "glob 模式，如 '**/*.py'"},
                    "path": {"type": "string", "description": "基准目录，默认工作目录"},
                },
            },
            "search_text": {
                "type": "object",
                "description": "在文件中按行搜索文本的参数（regex=true 时为正则，否则为字面子串）。可选 glob 过滤文件（如 '**/*.py'），max_results 限制结果数。返回 'relpath:lineno: line' 列表。必填：pattern。",
                "properties": {
                    "pattern": {"type": "string", "description": "搜索模式"},
                    "path": {"type": "string", "description": "基准目录，默认工作目录"},
                    "regex": {"type": "boolean", "description": "是否按正则匹配，默认 false"},
                    "glob": {"type": "string", "description": "文件过滤 glob，如 '**/*.py'（可选）"},
                    "max_results": {"type": "integer", "description": "结果上限，默认 200"},
                },
            },
        },
    },
)

_OPERATIONS: dict[str, tuple[str, Callable[[dict[str, Any], Path], str]]] = {
    "read": ("读取失败", lambda p, root: operations.read_file(p["path"], root, p.get("start_line"), p.get("end_line"))),
    "write": ("写入失败", lambda p, root: operations.write_file(p["path"], p["content"], root)),
    "append": ("追加失败", lambda p, root: operations.append_file(p["path"], p["content"], root)),
    "edit": ("编辑失败", lambda p, root: operations.edit_file(
        p["path"], p["old_string"], p["new_string"], root, bool(p.get("replace_all", False)))),
    "apply_patch": ("应用补丁失败", lambda p, root: "已应用补丁，改动文件:\n" + "\n".join(
        operations.apply_patch(p["patch"], root))),
    "list_dir": ("列目录失败", lambda p, root: operations.list_dir(p.get("path", "."), root, bool(p.get("recursive")))),
    "glob": ("glob 失败", lambda p, root: operations.match_files(p["pattern"], root, p.get("path"))),
    "search_text": ("搜索失败", lambda p, root: operations.search_text(
        p["pattern"], root, p.get("path"), bool(p.get("regex")), p.get("glob"), p.get("max_results"))),
}


async def _handle(context: ToolContext, arguments: dict[str, Any]) -> str:
    operation = str(arguments.get("operation") or "").strip().lower()
    if operation not in _OPERATIONS:
        raise ToolError(f"不支持的 operation: {operation}")
    message, execute = _OPERATIONS[operation]
    params = arguments.get(operation)
    if not isinstance(params, dict):
        if operation != "list_dir":
            raise ToolError(f"操作 {operation} 需要提供 `{operation}` 参数对象")
        params = {}
    try:
        return await asyncio.to_thread(execute, params, Path(context.agent.work_path))
    except KeyError as exc:
        raise ToolError(f"{message}: 缺少参数 {exc}") from exc
    except Exception as exc:
        raise ToolError(f"{message}: {exc}") from exc


def review_file(agent: Agent, arguments: dict[str, Any]) -> ReviewDecision:
    """按设置检查修改的文件是不是都在工作目录里。参数有误时放行，由执行时报告具体原因。"""
    if (agent.definition.tool_settings.get("file") or {}).get("outside", "allow") != "ask":
        return ReviewDecision("allow")
    operation = str(arguments.get("operation") or "").strip().lower()
    params = arguments.get(operation)
    if not isinstance(params, dict):
        return ReviewDecision("allow")
    outside = operations.outside_targets(operation, params, Path(agent.work_path))
    if not outside:
        return ReviewDecision("allow")
    return ReviewDecision("ask", f"要修改工作目录以外的文件：{'、'.join(outside)}",
                          tuple(dict.fromkeys(map(_permission, outside))))


def _permission(path: str) -> Permission:
    """记住文件所在的目录。直接放在根目录或用户主目录时范围太大，只记住这个文件。"""
    parent = Path(path).parent
    if parent == Path(parent.anchor) or Path.home().is_relative_to(parent):
        return Permission("file", path)
    return Permission("directory", str(parent))


def file_tool() -> ToolBinding:
    return ToolBinding(FILE, _handle, review_file)
