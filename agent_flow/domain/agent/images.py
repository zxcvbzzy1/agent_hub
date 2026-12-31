"""图片引用。只记录来源，不保存图片内容。"""
from __future__ import annotations

from dataclasses import dataclass
from typing import Literal

IMAGE_KINDS = ("upload", "path", "url")


@dataclass(frozen=True)
class ImageReference:
    kind: Literal["upload", "path", "url"]
    value: str

    def __post_init__(self):
        if self.kind not in IMAGE_KINDS or not isinstance(self.value, str) or not self.value.strip():
            raise ValueError("图片引用必须包含 kind(upload/path/url) 和非空 value")
        if self.value.strip().lower().startswith("data:"):
            raise ValueError("不接受内联图片数据，请使用文件引用")

    @classmethod
    def parse(cls, value) -> ImageReference:
        if isinstance(value, cls):
            return value
        if not isinstance(value, dict) or set(value) != {"kind", "value"}:
            raise ValueError("图片引用格式为 {kind: upload/path/url, value: 文件ID/路径/公网URL}")
        return cls(kind=value["kind"], value=value["value"])

    def to_dict(self) -> dict[str, str]:
        return {"kind": self.kind, "value": self.value}


IMAGE_SCHEMA = {
    "type": "array", "minItems": 1,
    "items": {"type": "object", "additionalProperties": False,
              "properties": {"kind": {"type": "string", "enum": list(IMAGE_KINDS)},
                             "value": {"type": "string", "minLength": 1}},
              "required": ["kind", "value"]},
}
