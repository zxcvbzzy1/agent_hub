"""技能的管理。内置技能只读，可以复制成自己的再修改。"""
from __future__ import annotations

import re
import unicodedata
from dataclasses import replace
from typing import Any

from application.ports.files import SkillFiles
from domain.skill import Skill, SkillRegistry


def slugify(name: str) -> str:
    text = unicodedata.normalize("NFKC", name).strip().lower()
    text = re.sub(r"[\s\-_/\\.,;:!?@#$%^&*()+=\[\]{}<>|`~\"']+", "-", text).strip("-")
    return text or "skill"


class SkillService:
    def __init__(self, files: SkillFiles, registry: SkillRegistry):
        self._files, self._registry = files, registry

    def load(self) -> None:
        self._registry.clear()
        self._registry.add_many(self._files.list())

    def list(self) -> list[dict[str, Any]]:
        return [skill.to_dict() for skill in self._files.list()]

    def get(self, skill_id: str) -> dict[str, Any]:
        return self._find(skill_id).to_dict()

    def create(self, *, user_id: str, name: str, content: str, description: str = "",
               tags: list[str] | None = None, skill_id: str = "") -> dict[str, Any]:
        self._require_text(name, content)
        skill_id = skill_id.strip() or slugify(name)
        if self._files.get(skill_id) is not None:
            raise ValueError(f"技能已经存在: {skill_id}")
        return self._save(Skill(id=skill_id, name=name.strip(), description=description.strip(),
                                content=content.strip(), tags=list(tags or []), owner_id=user_id))

    def update(self, skill_id: str, *, user_id: str, name: str, content: str, description: str = "",
               tags: list[str] | None = None) -> dict[str, Any]:
        self._require_text(name, content)
        skill = self._editable(skill_id, user_id)
        return self._save(replace(skill, name=name.strip(), description=description.strip(),
                                  content=content.strip(), tags=list(tags or [])))

    def copy(self, skill_id: str, *, user_id: str) -> dict[str, Any]:
        source = self._find(skill_id)
        number, target = 1, f"{skill_id}-copy"
        while self._files.get(target) is not None:
            number += 1
            target = f"{skill_id}-copy-{number}"
        return self._save(replace(source, id=target, name=f"{source.name}（副本）", owner_id=user_id, builtin=False))

    def delete(self, skill_id: str, *, user_id: str) -> None:
        self._editable(skill_id, user_id)
        self._files.delete(skill_id)
        self._registry.remove(skill_id)

    def _save(self, skill: Skill) -> dict[str, Any]:
        saved = self._files.save(skill)
        self._registry.add(saved)
        return saved.to_dict()

    def _find(self, skill_id: str) -> Skill:
        skill = self._files.get(skill_id)
        if skill is None:
            raise KeyError(f"技能不存在: {skill_id}")
        return skill

    def _editable(self, skill_id: str, user_id: str) -> Skill:
        skill = self._find(skill_id)
        if skill.builtin:
            raise ValueError("内置技能不能修改，请先复制一份")
        if not user_id or skill.owner_id != user_id:
            raise ValueError("只能修改自己创建的技能")
        return skill

    @staticmethod
    def _require_text(name: str, content: str) -> None:
        if not name.strip() or not content.strip():
            raise ValueError("技能名称和内容不能为空")
