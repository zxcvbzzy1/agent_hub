"""裁剪图片里的一块并放大，让模型看清细节。"""
from __future__ import annotations

import io

from PIL import Image

from domain.agent.images import Region

# 较小的区域放大到长边接近这个大小，再大对模型没有帮助。
TARGET_SIDE = 1536
MAX_SCALE = 8
_PNG_MODES = frozenset({"L", "LA", "RGB", "RGBA"})


def image_size(raw: bytes) -> tuple[int, int]:
    with Image.open(io.BytesIO(raw)) as image:
        return image.size


def fit_region(region: Region, size: tuple[int, int]) -> Region | None:
    """超出图片的部分去掉。包含整张图时返回 None，直接使用原图。"""
    width, height = size
    left, top, right, bottom = max(region[0], 0), max(region[1], 0), min(region[2], width), min(region[3], height)
    if left >= right or top >= bottom:
        raise ValueError(f"region {list(region)} 不在图片里，原图大小是 {width}×{height} 像素")
    return None if (left, top, right, bottom) == (0, 0, width, height) else (left, top, right, bottom)


def crop(raw: bytes, region: Region) -> tuple[bytes, float]:
    """返回 PNG 内容和放大的倍数。"""
    try:
        with Image.open(io.BytesIO(raw)) as image:
            part = image.crop(region)
    except (OSError, Image.DecompressionBombError) as exc:
        raise ValueError("无法读取有效图片") from exc
    if part.mode not in _PNG_MODES:
        part = part.convert("RGBA" if "transparency" in part.info else "RGB")
    scale = min(MAX_SCALE, max(1.0, TARGET_SIDE / max(part.size)))
    if scale > 1:
        part = part.resize((round(part.width * scale), round(part.height * scale)), Image.Resampling.LANCZOS)
    output = io.BytesIO()
    part.save(output, "PNG")
    return output.getvalue(), scale
