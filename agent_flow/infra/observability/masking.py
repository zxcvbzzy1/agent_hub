"""上报前遮盖密钥；只报元数据时去掉全部正文。"""
from __future__ import annotations

import re
from collections.abc import Iterable
from typing import Any

from langfuse.types import MaskOtelSpansParams, MaskOtelSpansResult, OtelSpanPatch

from infra.observability.secrets import SecretMask

# 只报元数据时保留的属性：名称、类型、模型、耗时、用量和归属。
_METADATA = re.compile(
    r"^(langfuse\.(environment|release|version|trace\.name|internal\..*|observation\.(type|level|model\.name|"
    r"usage_details|cost_details|completion_start_time|metadata\..*))|user\.id|session\.id|openinference\.span\.kind|"
    r"llm\.(model_name|system|provider|token_count\..*)|tool\.name|agent\.name|graph\.node\..*)$")


class SpanMask:
    def __init__(self, *, metadata_only: bool, secrets: Iterable[str] = ()):
        self._metadata_only = metadata_only
        self.text = SecretMask(secrets)

    def __call__(self, *, params: MaskOtelSpansParams) -> MaskOtelSpansResult:
        """这里抛出异常时，langfuse 会丢弃整批数据，不会泄露。"""
        return MaskOtelSpansResult(span_patches={
            identifier: self._patch(dict(span.attributes)) for identifier, span in params.spans.items()})

    def _patch(self, attributes: dict[str, Any]) -> OtelSpanPatch:
        removed = [key for key in attributes if self._metadata_only and not _METADATA.match(key)]
        changed = {}
        for key, value in attributes.items():
            if key in removed:
                continue
            masked = self._value(value)
            if masked != value:
                changed[key] = masked
        return OtelSpanPatch(delete_attributes=tuple(removed), set_attributes=changed)

    def _value(self, value: Any) -> Any:
        if isinstance(value, str):
            return self.text(value)
        if isinstance(value, (list, tuple)) and any(isinstance(item, str) for item in value):
            return type(value)(self.text(item) if isinstance(item, str) else item for item in value)
        return value
