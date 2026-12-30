"""用计数桶估算分位数。桶可以直接相加，合并多个时间段时不需要读取原始数据。

桶的上限按固定比例递增，所以误差是相对的：估算值和真实值相差不超过 ERROR。
"""
from __future__ import annotations

import math
from collections.abc import Mapping

ERROR = 0.02
_GROWTH = (1 + ERROR) / (1 - ERROR)


def bucket(value: float) -> str:
    """第 n 个桶存放 (_GROWTH^(n-1), _GROWTH^n] 之间的值，小于 1 的都放进第 0 个。"""
    return str(max(0, math.ceil(math.log(value, _GROWTH)))) if value > 0 else "0"


def quantile(counts: Mapping[str, int], fraction: float) -> float | None:
    """fraction 是 0.95 时，95% 的值不超过返回的结果。没有数据时返回 None。"""
    rank = math.ceil(sum(counts.values()) * fraction)
    seen = 0
    for index in sorted(map(int, counts)):
        seen += counts[str(index)]
        if seen >= rank:
            # 取这个值时，到桶的上限和下限的相对误差相同。
            return 2 * _GROWTH ** index / (_GROWTH + 1)
    return None
