"""inline_artifact 工具，以及各种产物卡片的内容格式。"""
from __future__ import annotations

import uuid
from pathlib import Path
from typing import Any

from application.tooling.binding import ToolBinding, ToolContext
from domain.agent.artifacts import CreatedArtifact
from domain.tool import Tool, ToolError

INLINE_ARTIFACT = Tool(
    name="inline_artifact",
    description=(
        "创建可以放进回答的产物卡片，支持图片、diff、可编辑文档和网页预览。用户要求有产物时使用。"
        "结果里的 reference 是这个产物的引用，写进最终回答的位置就是卡片显示的位置。"
    ),
    field="system",
    input_schema={
        "type": "object",
        "properties": {
            "artifact_type": {
                "type": "string",
                "enum": ["image", "diff", "document", "web"],
                "description": "产物类型",
            },
            "image": {
                "type": "object",
                "description": "图片消息产物参数",
                "properties": {
                    "title": {"type": "string", "description": "图片标题"},
                    "url": {"type": "string", "description": "图片 URL"},
                    "alt": {"type": "string", "description": "图片替代文本"},
                    "mime_type": {"type": "string", "description": "图片 MIME 类型"},
                    "metadata": {"type": "object", "description": "前端渲染附加信息"},
                },
            },
            "diff": {
                "type": "object",
                "description": "diff 卡片产物参数",
                "properties": {
                    "title": {"type": "string", "description": "diff 标题"},
                    "before": {"type": "string", "description": "修改前内容"},
                    "after": {"type": "string", "description": "修改后内容"},
                    "file_path": {"type": "string", "description": "对应文件路径"},
                    "language": {"type": "string", "description": "代码语言"},
                    "metadata": {"type": "object", "description": "前端渲染附加信息"},
                },
            },
            "document": {
                "type": "object",
                "description": "文档预览产物参数",
                "properties": {
                    "title": {"type": "string", "description": "文档标题"},
                    "content": {"type": "string", "description": "文档内容"},
                    "format": {
                        "type": "string",
                        "description": "文档格式，如 md、py、js、txt、json",
                    },
                    "language": {
                        "type": "string",
                        "description": "代码或文档语言，用于高亮",
                    },
                    "mime_type": {"type": "string", "description": "内容 MIME 类型"},
                    "editable": {"type": "boolean", "description": "是否支持编辑"},
                    "metadata": {"type": "object", "description": "前端渲染附加信息"},
                },
            },
            "web": {
                "type": "object",
                "description": "网页预览产物参数",
                "properties": {
                    "title": {"type": "string", "description": "网页产物标题"},
                    "url": {"type": "string", "description": "网页 URL"},
                    "html": {"type": "string", "description": "网页预览 HTML 内容"},
                    "preview_title": {"type": "string", "description": "网页预览标题"},
                    "metadata": {"type": "object", "description": "前端渲染附加信息"},
                },
            },
        },
        "required": ["artifact_type"],
    },
)

_FORMATS = {
    "md": ("markdown", "text/markdown"), "markdown": ("markdown", "text/markdown"),
    "py": ("python", "text/x-python"), "js": ("javascript", "text/javascript"),
    "ts": ("typescript", "text/typescript"), "tsx": ("tsx", "text/tsx"), "jsx": ("jsx", "text/jsx"),
    "json": ("json", "application/json"), "html": ("html", "text/html"), "css": ("css", "text/css"),
    "txt": ("text", "text/plain")}
_TEXT_FIELDS = {"image": ("title", "url", "alt"), "diff": ("title", "before", "after", "file_path", "language"),
                "document": ("title", "content"), "web": ("title", "url", "html", "preview_title")}


def file_format(path: str) -> str:
    return Path(path).suffix.lstrip(".").lower() or "txt"


def file_language(path: str) -> str:
    extension = file_format(path)
    return _FORMATS.get(extension, (extension, ""))[0]


def build_artifact(kind: str, params: dict[str, Any]) -> dict[str, Any]:
    if kind not in _TEXT_FIELDS:
        raise ValueError(f"不支持的 artifact_type: {kind}")
    artifact = {"type": kind, **{key: params.get(key) or "" for key in _TEXT_FIELDS[kind]},
                "metadata": params.get("metadata") or {}, "editable": False}
    if kind == "image":
        artifact["mime_type"] = params.get("mime_type") or "image/*"
    elif kind == "web":
        artifact["mime_type"] = "text/html"
    elif kind == "document":
        name = str(params.get("format") or "md").strip().lower()
        language, mime_type = _FORMATS.get(name, (name, "text/plain"))
        artifact.update(format=name, language=params.get("language") or language,
                        mime_type=params.get("mime_type") or mime_type, editable=bool(params.get("editable", True)))
    return artifact


async def publish_artifact(context: ToolContext, kind: str, artifact: dict[str, Any]) -> str:
    """返回产物的引用，工具要把它写进结果，智能体才能放进回答。"""
    created = CreatedArtifact(uuid.uuid4().hex[:6], kind, str(artifact.get("title") or ""))
    await context.publish(f"artifacts.{kind}", {"artifact_type": kind, "ref": created.ref, "artifact": artifact})
    context.agent.artifacts.append(created)
    return created.reference


async def _handle(context: ToolContext, arguments: dict[str, Any]) -> dict[str, Any]:
    kind = str(arguments.get("artifact_type") or "").strip().lower()
    section = arguments.get(kind)
    if not isinstance(section, dict):
        raise ToolError(f"{kind} 产物必须提供 `{kind}` 对象参数")
    try:
        artifact = build_artifact(kind, section)
    except ValueError as exc:
        raise ToolError(f"内联产物创建失败: {exc}") from exc
    reference = await publish_artifact(context, kind, artifact)
    # 内容模型自己写过，不需要再返回一遍。
    return {"artifact_type": kind, "title": artifact["title"], "reference": reference, "status": "已创建"}


def inline_artifact_tool() -> ToolBinding:
    return ToolBinding(INLINE_ARTIFACT, _handle)
