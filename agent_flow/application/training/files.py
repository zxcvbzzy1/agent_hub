"""训练数据里引用的图片和文件。数据里写相对路径，文件放在 ZIP 的 files 目录。"""
from __future__ import annotations

import re
from dataclasses import dataclass
from pathlib import Path

from application.ports.training import Record, TrainingImages
from application.training.trajectory import MaskText, Unusable
from application.workspaces.inputs import INPUT_DIRECTORY, InputFileService

DIRECTORY = "files"
_FILE_ID = re.compile(re.escape(INPUT_DIRECTORY) + r"/([\w.-]+)/")


@dataclass(frozen=True)
class ExportFile:
    source: Path
    name: str
    mime_type: str
    sha256: str
    size: int

    @property
    def path(self) -> str:
        """相同的文件只放一份。"""
        return f"{DIRECTORY}/{self.sha256[:16]}/{self.name}"

    def describe(self) -> Record:
        return {"path": self.path, "mime_type": self.mime_type, "sha256": self.sha256, "size": self.size}


class SegmentFiles:
    """一段执行用到的文件。text 和 image 把内容改成引用相对路径，并记下用到了哪些文件。"""

    def __init__(self, run: Record, mask: MaskText, inputs: InputFileService, images: TrainingImages):
        self._run, self._mask, self._inputs, self._images = run, mask, inputs, images
        self._uploads: dict[str, ExportFile | None] = {}
        self.used: dict[str, ExportFile] = {}

    def text(self, value: str) -> str:
        """遮盖密钥，并把附件在工作目录里的位置换成相对路径。已经删除的附件保留原来的位置。"""
        value = self._mask(value)
        for file_id in dict.fromkeys(_FILE_ID.findall(value)):
            if file := self._upload(file_id):
                root = re.escape(self._run["workspace_path"].rstrip("/"))
                location = re.escape(f"{INPUT_DIRECTORY}/{file_id}/{file.name}")
                pattern = rf"(?:{root}/|(?<![\w/.])(?:\./)?){location}(?!\.?[A-Za-z0-9_])"
                value, count = re.subn(pattern, lambda _, path=file.path: path, value)
                if count:
                    self._use(file)
        return value

    def image(self, file_id: str) -> str:
        source = self._images.find(self._run["run_id"], file_id)
        if source is None:
            raise Unusable("没有保存图片内容")
        # 用户上传的图片沿用原来的名称。
        uploads = (self._upload(item) for item in self._run.get("input_file_ids") or [])
        sha256, suffix = source.stem, source.suffix
        file = next((item for item in uploads if item and item.sha256 == sha256), None) or ExportFile(
            source, f"image{suffix}", "image/" + suffix[1:].replace("jpg", "jpeg"), sha256, source.stat().st_size)
        return self._use(file).path

    def _use(self, file: ExportFile) -> ExportFile:
        self.used[file.path] = file
        return file

    def _upload(self, file_id: str) -> ExportFile | None:
        if file_id not in self._uploads:
            item = self._inputs.locate(self._run["owner_id"], file_id)
            self._uploads[file_id] = item and ExportFile(
                item["path"], item["name"], item["mime_type"], item["sha256"], item["path"].stat().st_size)
        return self._uploads[file_id]
