"""图片引用。只记录来源，不保存图片内容。"""
from __future__ import annotations

from dataclasses import dataclass
from typing import Any, Literal

IMAGE_KINDS = ("upload", "path", "url")
Region = tuple[int, int, int, int]  # 原图里的左、上、右、下，单位是像素


@dataclass(frozen=True)
class ImageReference:
    kind: Literal["upload", "path", "url"]
    value: str
    region: Region | None = None  # 只看其中一块时填写

    def __post_init__(self):
        if self.kind not in IMAGE_KINDS or not isinstance(self.value, str) or not self.value.strip():
            raise ValueError("图片引用必须包含 kind(upload/path/url) 和非空 value")
        if self.value.strip().lower().startswith("data:"):
            raise ValueError("不接受内联图片数据，请使用文件引用")

    @classmethod
    def parse(cls, value) -> ImageReference:
        if isinstance(value, cls):
            return value
        if not isinstance(value, dict) or not {"kind", "value"} <= set(value) <= {"kind", "value", "region"}:
            raise ValueError("图片引用格式为 {kind: upload/path/url, value: 文件ID/路径/公网URL, region: 可选的 [左, 上, 右, 下]}")
        return cls(kind=value["kind"], value=value["value"], region=_region(value.get("region")))

    def describe(self) -> str:
        return f"{self.kind}: {self.value}" + (f" 的区域 {list(self.region)}" if self.region else "")


def _region(value: Any) -> Region | None:
    if value is None:
        return None
    if not isinstance(value, (list, tuple)) or len(value) != 4 or any(
            isinstance(item, bool) or not isinstance(item, (int, float)) for item in value):
        raise ValueError("region 必须是 4 个数字：[左, 上, 右, 下]，单位是原图的像素")
    left, top, right, bottom = (round(item) for item in value)
    if left >= right or top >= bottom:
        raise ValueError("region 的右必须大于左，下必须大于上")
    return left, top, right, bottom


@dataclass(frozen=True)
class LoadedImage:
    """已经上传给模型服务的图片。"""

    reference: ImageReference
    file_id: str
    size: tuple[int, int]  # 原图的宽和高，region 按它填写
    scale: float = 1  # 区域放大的倍数

    def describe(self) -> str:
        text = f"{self.reference.describe()}，原图 {self.size[0]}×{self.size[1]} 像素"
        return f"{text}，放大 {self.scale:.3g} 倍" if self.scale > 1 else text


def image_label(number: int, image: LoadedImage) -> str:
    """写在图片前面，模型据此分清每一张。"""
    return f"图 {number}：{image.describe()}"


IMAGE_SCHEMA = {
    "type": "array", "minItems": 1,
    "items": {"type": "object", "additionalProperties": False,
              "properties": {"kind": {"type": "string", "enum": list(IMAGE_KINDS)},
                             "value": {"type": "string", "minLength": 1},
                             "region": {"type": "array", "items": {"type": "number"}, "minItems": 4, "maxItems": 4,
                                        "description": "只看其中一块时填写 [左, 上, 右, 下]，单位是原图的像素。系统会裁剪并放大"}},
              "required": ["kind", "value"]},
}
