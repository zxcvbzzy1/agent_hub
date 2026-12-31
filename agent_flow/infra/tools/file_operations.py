"""文件工具的具体操作。相对路径以工作目录为基准；绝对路径按原样使用，与 bash 工具的权限一致。"""
from __future__ import annotations

import glob as glob_module
import os
import re
from pathlib import Path

from infra.tools.patching import PatchError, apply_hunks, parse_patch

MAX_OUTPUT_CHARS = 50000
GLOB_RESULT_CAP = 1000
SEARCH_DEFAULT_MAX = 200
SEARCH_MAX_FILE_BYTES = 5 * 1024 * 1024
# 递归列目录和搜索时跳过，里面是 git 的内部文件。
GIT_DIRECTORY = ".git"


def _resolve(value: str, root: Path) -> Path:
    path = Path(value).expanduser()
    return path if path.is_absolute() else root / path


def _rel_display(p: Path, base: Path) -> str:
    """尽量给出相对 base 的可读路径，失败则用绝对路径。"""
    try:
        return str(p.relative_to(base))
    except ValueError:
        return str(p)


def _patch_target(section: dict) -> str:
    """补丁里的一个文件最终要修改的路径。"""
    target = section["old_path"] if section["is_delete"] and not section["is_new"] else section["new_path"]
    return section["old_path"] if target == "/dev/null" else target


def outside_targets(operation: str, params: dict, root: Path) -> list[str]:
    """返回这次操作要修改的、位于工作目录以外的文件。只读操作和无效的参数返回空。"""
    if operation in {"write", "append", "edit"}:
        targets = [params.get("path")]
    elif operation == "apply_patch":
        try:
            targets = [_patch_target(section) for section in parse_patch(str(params.get("patch") or ""))]
        except PatchError:
            return []
    else:
        return []
    base = root.resolve()
    paths = [_resolve(target, root).resolve() for target in targets if isinstance(target, str) and target]
    return [str(path) for path in paths if not path.is_relative_to(base)]


def _looks_binary(sample: bytes) -> bool:
    if b"\x00" in sample:
        return True
    return False


def apply_patch(patch_text: str, root: Path) -> list[str]:
    """应用补丁，返回被改动文件的展示路径列表。按文件原子写入。"""
    sections = parse_patch(patch_text)
    if not sections:
        raise PatchError("补丁中未找到任何文件区块（缺少 '--- '/'+++ ' 头）")

    base = root
    # 先全部在内存中计算，全部成功后再统一写盘，保证多文件也不会半途留下脏数据
    pending: list[tuple[Path, str | None, str]] = []  # (target, new_content or None=delete, label)

    for sec in sections:
        is_new = sec["is_new"]
        is_delete = sec["is_delete"]
        target = _resolve(_patch_target(sec), root)
        label = _rel_display(target, base)

        if is_delete:
            pending.append((target, None, label))
            continue

        if is_new:
            original_lines: list[str] = []
        else:
            if not target.exists():
                # 源不是 /dev/null 但文件不存在：当作空文件起步以增强鲁棒性
                original_lines = []
            else:
                text = target.read_text(encoding="utf-8")
                original_lines = text.splitlines()

        new_lines = apply_hunks(original_lines, sec["hunks"], label)
        new_content = "\n".join(new_lines)
        # 若原文件以换行结尾或为新文件且有内容，补一个结尾换行（贴近常见行为）
        if new_lines:
            new_content += "\n"
        pending.append((target, new_content, label))

    changed: list[str] = []
    for target, content, label in pending:
        if content is None:
            if target.exists():
                target.unlink()
            changed.append(f"{label} (deleted)")
        else:
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(content, encoding="utf-8")
            changed.append(label)
    return changed


def read_file(path: str, root: Path, start_line=None, end_line=None) -> str:
    target = _resolve(path, root)
    if not target.exists():
        raise FileNotFoundError(f"文件不存在: {target}")
    if target.is_dir():
        raise IsADirectoryError(f"路径是目录而非文件: {target}")
    text = target.read_text(encoding="utf-8", errors="replace")

    if start_line is not None or end_line is not None:
        lines = text.splitlines()
        s = (int(start_line) - 1) if start_line is not None else 0
        e = int(end_line) if end_line is not None else len(lines)
        s = max(s, 0)
        e = min(e, len(lines))
        text = "\n".join(lines[s:e])

    if len(text) > MAX_OUTPUT_CHARS:
        text = text[:MAX_OUTPUT_CHARS] + "\n...[truncated]"
    return text


def write_file(path: str, content: str, root: Path) -> str:
    target = _resolve(path, root)
    target.parent.mkdir(parents=True, exist_ok=True)
    data = content if isinstance(content, str) else str(content)
    target.write_text(data, encoding="utf-8")
    n = len(data.encode("utf-8"))
    return f"已写入 {target} ({n} bytes)"


def append_file(path: str, content: str, root: Path) -> str:
    target = _resolve(path, root)
    target.parent.mkdir(parents=True, exist_ok=True)
    data = content if isinstance(content, str) else str(content)
    with target.open("a", encoding="utf-8") as fh:
        fh.write(data)
    n = len(data.encode("utf-8"))
    return f"已追加到 {target} ({n} bytes)"


def edit_file(path: str, old_string: str, new_string: str, root: Path, replace_all=False) -> str:
    target = _resolve(path, root)
    if not target.exists():
        raise FileNotFoundError(f"文件不存在: {target}")
    text = target.read_text(encoding="utf-8")
    count = text.count(old_string)
    if count == 0:
        raise ValueError(f"在 {target} 中未找到 old_string")
    if count > 1 and not replace_all:
        raise ValueError(
            f"old_string 在 {target} 中出现 {count} 次。请提供更唯一的 old_string，"
            f"或设置 replace_all=true 替换全部。"
        )
    if replace_all:
        new_text = text.replace(old_string, new_string)
        replaced = count
    else:
        new_text = text.replace(old_string, new_string, 1)
        replaced = 1
    target.write_text(new_text, encoding="utf-8")
    return f"已在 {target} 中替换 {replaced} 处"


def list_dir(path: str, root: Path, recursive=False) -> str:
    base = _resolve(path or ".", root)
    if not base.exists():
        raise FileNotFoundError(f"目录不存在: {base}")
    if not base.is_dir():
        raise NotADirectoryError(f"路径不是目录: {base}")

    entries: list[str] = []
    if recursive:
        for root, dirs, files in os.walk(base):
            dirs[:] = sorted(name for name in dirs if name != GIT_DIRECTORY)
            root_path = Path(root)
            for d in dirs:
                dp = root_path / d
                entries.append(f"[dir]  {_rel_display(dp, base)}/")
            for f in sorted(files):
                fp = root_path / f
                try:
                    size = fp.stat().st_size
                except OSError:
                    size = -1
                entries.append(f"[file] {_rel_display(fp, base)} ({size} bytes)")
    else:
        for child in sorted(base.iterdir(), key=lambda p: (p.is_file(), p.name)):
            if child.is_dir():
                entries.append(f"[dir]  {child.name}/")
            else:
                try:
                    size = child.stat().st_size
                except OSError:
                    size = -1
                entries.append(f"[file] {child.name} ({size} bytes)")

    if not entries:
        return f"{base} 为空目录"
    header = f"{base} ({len(entries)} 项):"
    return header + "\n" + "\n".join(entries)


def match_files(pattern: str, root: Path, path=None) -> str:
    base = _resolve(path or ".", root)
    # 让相对模式相对 base 解析；绝对模式直接用
    if os.path.isabs(pattern):
        full_pattern = pattern
    else:
        full_pattern = str(base / pattern)
    matches = glob_module.glob(full_pattern, recursive=True)
    matches.sort()
    capped = False
    if len(matches) > GLOB_RESULT_CAP:
        matches = matches[:GLOB_RESULT_CAP]
        capped = True
    rel_matches = [_rel_display(Path(m), base) for m in matches]
    if not rel_matches:
        return f"未匹配到任何文件: {pattern}"
    out = f"匹配到 {len(rel_matches)} 项（基准目录 {base}）:\n" + "\n".join(rel_matches)
    if capped:
        out += f"\n...[已截断，最多显示 {GLOB_RESULT_CAP} 项]"
    return out


def search_text(
    pattern: str,
    root: Path,
    path=None,
    regex=False,
    glob=None,
    max_results=SEARCH_DEFAULT_MAX,
) -> str:
    base = _resolve(path or ".", root)
    if not base.exists():
        raise FileNotFoundError(f"搜索目录不存在: {base}")

    max_results = int(max_results) if max_results else SEARCH_DEFAULT_MAX

    # 收集候选文件
    if glob:
        if os.path.isabs(glob):
            glob_pattern = glob
        else:
            glob_pattern = str(base / glob)
        candidates = [Path(p) for p in glob_module.glob(glob_pattern, recursive=True)]
        candidates = [p for p in candidates if p.is_file()]
    elif base.is_file():
        candidates = [base]
    else:
        candidates = [p for p in base.rglob("*") if GIT_DIRECTORY not in p.relative_to(base).parts and p.is_file()]

    candidates.sort()

    matcher = None
    if regex:
        matcher = re.compile(pattern)

    results: list[str] = []
    capped = False
    for fp in candidates:
        if len(results) >= max_results:
            capped = True
            break
        try:
            if fp.stat().st_size > SEARCH_MAX_FILE_BYTES:
                continue
        except OSError:
            continue
        try:
            with fp.open("rb") as fh:
                sample = fh.read(4096)
            if _looks_binary(sample):
                continue
            text = fp.read_text(encoding="utf-8", errors="replace")
        except (OSError, UnicodeError):
            continue

        rel = _rel_display(fp, base)
        for lineno, line in enumerate(text.splitlines(), start=1):
            hit = bool(matcher.search(line)) if regex else (pattern in line)
            if hit:
                results.append(f"{rel}:{lineno}: {line}")
                if len(results) >= max_results:
                    capped = True
                    break

    if not results:
        return f"未找到匹配 '{pattern}'（基准目录 {base}）"
    out = f"找到 {len(results)} 处匹配:\n" + "\n".join(results)
    if capped:
        out += f"\n...[已截断，最多 {max_results} 条]"
    return out
