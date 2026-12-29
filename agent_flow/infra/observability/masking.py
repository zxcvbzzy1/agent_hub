"""上报前遮盖密钥；只报元数据时去掉全部正文。"""
from __future__ import annotations

import re
from collections.abc import Iterable
from typing import Any

from langfuse.types import MaskOtelSpansParams, MaskOtelSpansResult, OtelSpanPatch

MASK = "[已遮盖]"
_PATTERNS = (
    re.compile(r"(?i)(bearer\s+)[a-z0-9._~+/=-]{8,}"),
    re.compile(r"(?i)((?:api[_-]?key|secret|token|password|passwd|authorization)[\"']?\s*[:=]\s*[\"']?)[^\s\"',;}]{4,}"),
    re.compile(r"()\b(?:sk|pk|ghp|gho|github_pat|xox[abp])[-_][A-Za-z0-9_-]{12,}"),
    re.compile(r"(://[^/\s:@]+:)[^/\s@]+(?=@)"),
)
# 只报元数据时保留的属性：名称、类型、模型、耗时、用量和归属。
_METADATA = re.compile(
    r"^(langfuse\.(environment|release|version|trace\.name|internal\..*|observation\.(type|level|model\.name|"
    r"usage_details|cost_details|completion_start_time|metadata\..*))|user\.id|session\.id|openinference\.span\.kind|"
    r"llm\.(model_name|system|provider|token_count\..*)|tool\.name|agent\.name|graph\.node\..*)$")


class SpanMask:
    def __init__(self, *, metadata_only: bool, secrets: Iterable[str] = ()):
        self._metadata_only = metadata_only
        self._secrets = sorted({item for item in secrets if len(item) >= 6}, key=len, reverse=True)

    def text(self, value: str) -> str:
        for secret in self._secrets:
            value = value.replace(secret, MASK)
        for pattern in _PATTERNS:
            value = pattern.sub(lambda match: match.group(1) + MASK, value)
        return value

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
