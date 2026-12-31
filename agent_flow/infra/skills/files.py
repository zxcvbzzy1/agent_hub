"""技能文件：每个技能一个 markdown 文件，开头是简单的元数据。

    ---
    name: 静态网页部署
    description: 把生成好的静态站点真正部署上线并预览
    tags: deploy, web, frontend
    ---
    正文（方法、步骤和要点）

没有元数据时，编号和名称取文件名，正文为整篇内容。
"""
from __future__ import annotations

import logging
import re
from dataclasses import replace
from pathlib import Path

from domain.skill import Skill

log = logging.getLogger(__name__)
_FRONTMATTER_RE = re.compile(r"^---\s*\n(.*?)\n---\s*\n?(.*)$", re.DOTALL)


def _parse_frontmatter(text: str) -> tuple[dict[str, str], str]:
    match = _FRONTMATTER_RE.match(text)
    if not match:
        return {}, text
    raw_meta, body = match.group(1), match.group(2)
    meta: dict[str, str] = {}
    for line in raw_meta.splitlines():
        line = line.strip()
        if not line or line.startswith("#") or ":" not in line:
            continue
        key, _, value = line.partition(":")
        meta[key.strip().lower()] = value.strip()
    return meta, body


def _parse_tags(value: str) -> list[str]:
    if not value:
        return []
    value = value.strip()
    if value.startswith("[") and value.endswith("]"):
        value = value[1:-1]
    parts = re.split(r"[,，]", value)
    return [p.strip().strip("'\"") for p in parts if p.strip()]


def _single_line(value: str) -> str:
    return " ".join(value.split())


def load_skill_file(path: Path, *, builtin: bool) -> Skill:
    meta, body = _parse_frontmatter(path.read_text(encoding="utf-8"))
    return Skill(id=path.stem, name=meta.get("name") or path.stem, description=meta.get("description", ""),
                 content=body.strip(), tags=_parse_tags(meta.get("tags", "")), source=path.name,
                 owner_id="" if builtin else meta.get("owner", ""), builtin=builtin)


class SkillFileStore:
    """内置技能随程序提供，只读；用户技能单独存放，记录创建者。"""

    def __init__(self, builtin: Path, user: Path):
        self._builtin, self._user = builtin, user

    def list(self) -> list[Skill]:
        skills: dict[str, Skill] = {}
        for directory, builtin in ((self._builtin, True), (self._user, False)):
            for path in sorted(directory.glob("*.md")) if directory.is_dir() else []:
                try:
                    skills.setdefault(path.stem, load_skill_file(path, builtin=builtin))
                except (OSError, UnicodeError):
                    log.exception("Cannot read skill file %s", path.name)
        return list(skills.values())

    def get(self, skill_id: str) -> Skill | None:
        name = self._name(skill_id)
        for directory, builtin in ((self._builtin, True), (self._user, False)):
            if (directory / name).is_file():
                return load_skill_file(directory / name, builtin=builtin)
        return None

    def save(self, skill: Skill) -> Skill:
        path = self._user / self._name(skill.id)
        path.parent.mkdir(parents=True, exist_ok=True)
        header = {"name": skill.name, "description": skill.description, "tags": ", ".join(skill.tags),
                  "owner": skill.owner_id}
        lines = "\n".join(f"{key}: {_single_line(value)}" for key, value in header.items())
        temporary = path.with_suffix(".tmp")
        temporary.write_text(f"---\n{lines}\n---\n{skill.content}\n", encoding="utf-8")
        temporary.replace(path)
        return replace(skill, source=path.name)

    def delete(self, skill_id: str) -> None:
        (self._user / self._name(skill_id)).unlink(missing_ok=True)

    @staticmethod
    def _name(skill_id: str) -> str:
        if not skill_id or skill_id.startswith(".") or re.search(r"[/\\\x00]", skill_id):
            raise ValueError(f"技能编号无效: {skill_id!r}")
        return f"{skill_id}.md"
