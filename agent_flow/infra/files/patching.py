"""统一格式补丁（git diff 风格）的解析和应用。只处理文字，不读写文件。"""
from __future__ import annotations


class PatchError(Exception):
    """补丁解析或应用失败。"""


def strip_diff_prefix(path: str) -> str:
    path = path.strip()
    # 去掉时间戳（"\t" 后内容）
    if "\t" in path:
        path = path.split("\t", 1)[0]
    if path in ("/dev/null",):
        return path
    if path.startswith("a/") or path.startswith("b/"):
        return path[2:]
    return path


def parse_patch(patch_text: str) -> list[dict]:
    """把 unified diff 解析成按文件分组的 section 列表。

    每个 section: {old_path, new_path, is_new, is_delete, hunks}
    每个 hunk:    {old_start, old_count, new_start, new_count, lines}
    line 形如 (' '|'-'|'+', content)。
    """
    lines = patch_text.splitlines()
    sections: list[dict] = []
    i = 0
    n = len(lines)
    current: dict | None = None
    current_hunk: dict | None = None

    while i < n:
        line = lines[i]

        if line.startswith("--- "):
            # 新文件 section 开始
            old_path = strip_diff_prefix(line[4:])
            if i + 1 >= n or not lines[i + 1].startswith("+++ "):
                raise PatchError(f"'--- ' 行后缺少 '+++ ' 行 (第 {i + 1} 行)")
            new_path = strip_diff_prefix(lines[i + 1][4:])
            current = {
                "old_path": old_path,
                "new_path": new_path,
                "is_new": old_path == "/dev/null",
                "is_delete": new_path == "/dev/null",
                "hunks": [],
            }
            current_hunk = None
            sections.append(current)
            i += 2
            continue

        if line.startswith("@@"):
            if current is None:
                raise PatchError(f"@@ hunk 出现在任何文件头之前 (第 {i + 1} 行)")
            current_hunk = _parse_hunk_header(line, i + 1)
            current["hunks"].append(current_hunk)
            i += 1
            continue

        if current_hunk is not None and (
            line.startswith(" ")
            or line.startswith("+")
            or line.startswith("-")
            or line == ""
        ):
            # 空行视为上下文空行（内容为空）
            tag = line[0] if line else " "
            content = line[1:] if line else ""
            if tag in (" ", "+", "-"):
                current_hunk["lines"].append((tag, content))
            i += 1
            continue

        if line == r"\ No newline at end of file":
            i += 1
            continue

        # 其它行（diff --git、index、mode、二进制提示等）直接忽略
        i += 1

    return sections


def _parse_hunk_header(header: str, lineno: int) -> dict:
    # 形如 @@ -l,s +l,s @@ optional
    try:
        body = header[2:]
        at_idx = body.index("@@")
        spec = body[:at_idx].strip()
        old_spec, new_spec = spec.split(" ")
        old_start, old_count = _parse_range(old_spec, expect_minus=True)
        new_start, new_count = _parse_range(new_spec, expect_minus=False)
    except Exception as exc:  # noqa: BLE001
        raise PatchError(f"无法解析 hunk 头 '{header}' (第 {lineno} 行): {exc}") from exc
    return {
        "old_start": old_start,
        "old_count": old_count,
        "new_start": new_start,
        "new_count": new_count,
        "lines": [],
    }


def _parse_range(spec: str, expect_minus: bool) -> tuple[int, int]:
    sign = "-" if expect_minus else "+"
    if spec.startswith(sign):
        spec = spec[1:]
    if "," in spec:
        start_s, count_s = spec.split(",", 1)
        return int(start_s), int(count_s)
    return int(spec), 1


def apply_hunks(original: list[str], hunks: list[dict], file_label: str) -> list[str]:
    """把一组 hunk 应用到原文件行列表，返回新的行列表。

    采用基于上下文/删除行匹配的方式：以 hunk 头给出的 old_start 为提示，但允许在附近
    搜索匹配，提高对行号轻微漂移的鲁棒性。任一 hunk 匹配失败抛 PatchError。
    """
    result: list[str] = []
    src_index = 0  # 已消费到原文件的位置（0 起始）

    for h_num, hunk in enumerate(hunks, start=1):
        # hunk 期望匹配的"旧侧"行（上下文 + 删除）
        old_lines = [content for tag, content in hunk["lines"] if tag in (" ", "-")]
        hint = max(hunk["old_start"] - 1, 0)  # 转 0 起始
        match_at = _find_hunk_position(original, old_lines, hint, src_index)
        if match_at is None:
            raise PatchError(
                f"文件 {file_label} 的第 {h_num} 个 hunk（@@ -{hunk['old_start']} 处）"
                f"无法匹配上下文，补丁未应用"
            )

        # 把匹配点之前未处理的原始行原样拷贝
        result.extend(original[src_index:match_at])
        cursor = match_at
        for tag, content in hunk["lines"]:
            if tag == " ":
                cursor += 1
                result.append(content)
            elif tag == "-":
                cursor += 1  # 跳过被删除的原始行
            elif tag == "+":
                result.append(content)
        src_index = cursor

    # 拷贝剩余尾部
    result.extend(original[src_index:])
    return result


def _find_hunk_position(
    original: list[str],
    old_lines: list[str],
    hint: int,
    min_index: int,
) -> int | None:
    """在 original 中找到与 old_lines 完全相等的连续片段起点。

    先试 hint 位置，再以 hint 为中心向外扩展搜索，最后全量扫描。返回 0 起始下标或 None。
    纯上下文（无 old_lines）的 hunk 直接用 hint（但不早于 min_index）。
    """
    if not old_lines:
        return max(hint, min_index)

    n = len(original)
    m = len(old_lines)

    def matches(at: int) -> bool:
        if at < 0 or at + m > n:
            return False
        return original[at:at + m] == old_lines

    # 1) hint 精确命中
    if hint >= min_index and matches(hint):
        return hint

    # 2) 以 hint 为中心向外搜索
    max_offset = n
    for offset in range(1, max_offset + 1):
        for cand in (hint - offset, hint + offset):
            if cand >= min_index and matches(cand):
                return cand
        if hint - offset < min_index and hint + offset > n:
            break

    # 3) 兜底全量扫描（从 min_index 开始）
    for at in range(min_index, n - m + 1):
        if matches(at):
            return at
    return None
