"""从各种格式的文件里取出文字，按标题和页码分段。

文件来自用户，可能损坏，也可能让解析库占用大量时间和内存，所以在单独的进程里运行：
python -m infra.knowledge.extract <文件> <扩展名>。结果以 JSON 写到标准输出。
"""
from __future__ import annotations

import csv
import io
import json
import re
import sys
import zipfile
from collections.abc import Callable, Iterable, Iterator
from html.parser import HTMLParser
from pathlib import Path

from domain.knowledge.models import Section

MAX_CHARS = 2_000_000
# DOCX 是压缩包，解压后的大小可能是文件本身的很多倍。
MAX_UNPACKED_BYTES = 300 * 1024 * 1024
MAX_MEMORY_BYTES = 2 * 1024 * 1024 * 1024
SEPARATOR = " / "


class Unreadable(Exception):
    """文字会作为失败原因展示给用户。"""


class Headings:
    """根据标题级别记录当前位置，例如“报销制度 / 差旅 / 住宿标准”。"""

    def __init__(self) -> None:
        self._stack: list[tuple[int, str]] = []

    def enter(self, level: int, title: str) -> None:
        self._stack = [item for item in self._stack if item[0] < level]
        if title:
            self._stack.append((level, title))

    def __str__(self) -> str:
        return SEPARATOR.join(title for _, title in self._stack)


class Builder:
    """收集一行行文字，遇到标题时开始新的一段。标题也保留在正文里。"""

    def __init__(self) -> None:
        self._headings, self._lines = Headings(), []
        self.sections: list[Section] = []

    def heading(self, level: int, title: str) -> None:
        self.flush()
        title = " ".join(title.split())
        self._headings.enter(level, title)
        self.line(title)

    def line(self, text: str) -> None:
        self._lines.append(text)

    def flush(self) -> None:
        if any(line.strip() for line in self._lines):
            self.sections.append(Section("\n".join(self._lines), str(self._headings)))
        self._lines = []

    def finish(self) -> list[Section]:
        self.flush()
        return self.sections


# ── 文本格式 ─────────────────────────────────────────────────────


def read_text(path: Path) -> str:
    data = path.read_bytes()
    if data.startswith((b"\xff\xfe", b"\xfe\xff")):
        encodings = ["utf-16"]
    elif b"\x00" in data[:4096]:
        raise Unreadable("这不是文本文件，请检查文件的格式")
    else:
        encodings = ["utf-8-sig", "gb18030"]
    for encoding in encodings:
        try:
            return data.decode(encoding)
        except UnicodeDecodeError:
            continue
    raise Unreadable("无法识别文字编码，请转换成 UTF-8 后重新上传")


def read_plain(path: Path) -> list[Section]:
    return [Section(read_text(path))]


_ATX = re.compile(r"^ {0,3}(#{1,6})(?:\s+(.*?))?(?:\s+#+)?\s*$")
_FENCE = re.compile(r"^ {0,3}(`{3,}|~{3,})")


def read_markdown(path: Path) -> list[Section]:
    builder, fence = Builder(), ""
    for line in read_text(path).splitlines():
        mark = _FENCE.match(line)
        if fence:
            # 结束标记的符号相同，长度不短于开始的标记。
            if mark and mark[1].startswith(fence) and not line.strip().strip(fence[0]):
                fence = ""
        elif mark:
            fence = mark[1]
        elif title := _ATX.match(line):
            builder.heading(len(title[1]), title[2] or "")
            continue
        builder.line(line)
    return builder.finish()


def read_csv(path: Path) -> list[Section]:
    """每行写成“列名: 值”，单独看一行也能明白每个值的含义。"""
    text = read_text(path)
    csv.field_size_limit(MAX_CHARS)
    try:
        dialect: type[csv.Dialect] | csv.Dialect = csv.Sniffer().sniff(text[:8192], delimiters=",;\t|")
    except csv.Error:
        dialect = csv.excel
    try:
        rows = [[" ".join(cell.split()) for cell in row] for row in csv.reader(io.StringIO(text), dialect)]
    except csv.Error as exc:
        raise Unreadable("CSV 的格式有误，无法读取") from exc
    rows = [row for row in rows if any(row)]
    if len(rows) < 2:
        return [Section(text)]
    names, lines = rows[0], []
    for row in rows[1:]:
        cells = [f"{names[index]}: {cell}" if index < len(names) and names[index] else cell
                 for index, cell in enumerate(row) if cell]
        lines.append("；".join(cells))
    return [Section("\n".join(lines))]


class _HtmlReader(HTMLParser):
    HIDDEN = frozenset({"script", "style", "noscript", "template", "svg", "title"})
    BLOCKS = frozenset({
        "address", "article", "aside", "blockquote", "br", "dd", "div", "dl", "dt", "figcaption", "figure", "footer",
        "form", "header", "hr", "li", "main", "nav", "ol", "p", "pre", "section", "table", "tr", "ul"})

    def __init__(self) -> None:
        super().__init__(convert_charrefs=True)
        self.builder, self._text = Builder(), ""
        self._hidden: list[str] = []
        self._level = 0

    def _end_line(self) -> None:
        text = " ".join(self._text.split()).strip("| ")
        self._text = ""
        if self._level:
            self.builder.heading(self._level, text)
        elif text:
            self.builder.line(text)

    def handle_starttag(self, tag: str, attrs: list[tuple[str, str | None]]) -> None:
        if self._hidden:
            if tag == self._hidden[-1]:
                self._hidden.append(tag)
        elif tag in self.HIDDEN:
            self._hidden.append(tag)
        elif re.fullmatch(r"h[1-6]", tag):
            self._end_line()
            self._level = int(tag[1])
        elif tag in {"td", "th"}:
            self._text += " | "
        elif tag in self.BLOCKS and not self._level:
            self._end_line()

    def handle_endtag(self, tag: str) -> None:
        if self._hidden:
            if tag == self._hidden[-1]:
                self._hidden.pop()
        elif re.fullmatch(r"h[1-6]", tag):
            self._end_line()
            self._level = 0
        elif tag in self.BLOCKS and not self._level:
            self._end_line()

    def handle_data(self, data: str) -> None:
        if not self._hidden:
            self._text += data

    def result(self) -> list[Section]:
        self._end_line()
        return self.builder.finish()


def read_html(path: Path) -> list[Section]:
    reader = _HtmlReader()
    reader.feed(read_text(path))
    reader.close()
    return reader.result()


# ── PDF 和 DOCX ──────────────────────────────────────────────────


def read_pdf(path: Path) -> Iterator[Section]:
    from pypdf import PdfReader
    from pypdf.errors import DependencyError, PyPdfError
    try:
        reader = PdfReader(path)
        if reader.is_encrypted and not reader.decrypt(""):
            raise Unreadable("PDF 设置了密码，请去掉密码后重新上传")
        for number, page in enumerate(reader.pages, start=1):
            yield Section(page.extract_text() or "", page=number)
    except DependencyError as exc:
        raise Unreadable("PDF 使用了不支持的加密方式，请去掉保护后重新上传") from exc
    except PyPdfError as exc:
        raise Unreadable("PDF 已损坏，无法读取") from exc


_STYLE_LEVEL = re.compile(r"(?:heading|标题)\s*([1-9])", re.IGNORECASE)


def _heading_level(paragraph) -> int | None:
    """文档标题算作第 0 级，在所有标题之上。不是标题时返回 None。"""
    name = (paragraph.style.name if paragraph.style is not None else "") or ""
    if name.lower() in {"title", "标题"}:
        return 0
    match = _STYLE_LEVEL.match(name)
    return int(match[1]) if match else None


def _table_lines(table) -> Iterator[str]:
    for row in table.rows:
        cells, previous = [], None
        for cell in row.cells:
            # 合并的单元格会重复出现。
            if cell._tc is not previous:
                cells.append(" ".join(cell.text.split()))
            previous = cell._tc
        yield " | ".join(cells)


def read_docx(path: Path) -> list[Section]:
    from docx import Document
    from docx.table import Table
    try:
        with zipfile.ZipFile(path) as archive:
            if sum(item.file_size for item in archive.infolist()) > MAX_UNPACKED_BYTES:
                raise Unreadable("文件解压后太大，无法读取")
        document = Document(str(path))
    except (zipfile.BadZipFile, KeyError, ValueError) as exc:
        raise Unreadable("DOCX 已损坏，或者实际上不是 DOCX 文件") from exc
    builder = Builder()
    for item in document.iter_inner_content():
        if isinstance(item, Table):
            for line in _table_lines(item):
                builder.line(line)
        elif (level := _heading_level(item)) is not None:
            builder.heading(level, item.text)
        else:
            builder.line(item.text)
    return builder.finish()


READERS: dict[str, Callable[[Path], Iterable[Section]]] = {
    ".pdf": read_pdf, ".docx": read_docx, ".md": read_markdown, ".markdown": read_markdown, ".txt": read_plain,
    ".html": read_html, ".htm": read_html, ".csv": read_csv}


def _clean(text: str) -> str:
    """去掉数据库不能保存的字符。"""
    return text.replace("\x00", "").encode("utf-8", "ignore").decode("utf-8")


def extract(path: Path, suffix: str) -> list[Section]:
    sections, total = [], 0
    for item in READERS[suffix](path):
        text = _clean(item.text)
        total += len(text)
        if total > MAX_CHARS:
            raise Unreadable(f"文字太多，一份资料最多 {MAX_CHARS // 10_000} 万字，请拆分后上传")
        if text.strip():
            sections.append(Section(text, _clean(item.heading), item.page))
    if not sections:
        raise Unreadable("没有读到文字。扫描版的 PDF 需要先做文字识别" if suffix == ".pdf" else "没有读到文字")
    return sections


def _limit_memory() -> None:
    try:
        import resource
        resource.setrlimit(resource.RLIMIT_AS, (MAX_MEMORY_BYTES, MAX_MEMORY_BYTES))
    except (ImportError, ValueError, OSError):
        pass  # macOS 不支持这项限制，仍然有时间限制


def main() -> None:
    _limit_memory()
    try:
        sections = extract(Path(sys.argv[1]), sys.argv[2])
        result = {"sections": [[item.text, item.heading, item.page] for item in sections]}
    except Unreadable as exc:
        result = {"error": str(exc)}
    except MemoryError:
        result = {"error": "解析时占用的内存太多，请拆分后上传"}
    sys.stdout.buffer.write(json.dumps(result, ensure_ascii=False).encode())


if __name__ == "__main__":
    main()
