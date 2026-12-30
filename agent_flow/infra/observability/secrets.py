"""遮盖文字里的密钥，用在上报监控数据和导出训练数据之前。"""
from __future__ import annotations

import re
from collections.abc import Iterable

MASK = "[已遮盖]"
_PATTERNS = (
    re.compile(r"(?i)(bearer\s+)[a-z0-9._~+/=-]{8,}"),
    re.compile(r"(?i)((?:api[_-]?key|secret|token|password|passwd|authorization)[\"']?\s*[:=]\s*[\"']?)[^\s\"',;}]{4,}"),
    re.compile(r"()\b(?:sk|pk|ghp|gho|github_pat|xox[abp])[-_][A-Za-z0-9_-]{12,}"),
    re.compile(r"(://[^/\s:@]+:)[^/\s@]+(?=@)"),
)


class SecretMask:
    def __init__(self, secrets: Iterable[str] = ()):
        self._secrets = sorted({item for item in secrets if len(item) >= 6}, key=len, reverse=True)

    def __call__(self, value: str) -> str:
        for secret in self._secrets:
            value = value.replace(secret, MASK)
        for pattern in _PATTERNS:
            value = pattern.sub(lambda match: match.group(1) + MASK, value)
        return value
