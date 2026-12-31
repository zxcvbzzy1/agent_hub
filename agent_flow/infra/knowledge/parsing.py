"""在单独的进程里解析文件，超时就结束它，不影响正在运行的智能体。"""
from __future__ import annotations

import asyncio
import json
import logging
import os
import sys
from pathlib import Path

from application.ports.knowledge import ParseFailed
from domain.knowledge.models import Section
from infra.knowledge.extract import READERS

log = logging.getLogger(__name__)
ROOT = Path(__file__).resolve().parents[2]
TIMEOUT = 180
# 子进程只需要这些变量，不把服务自己的环境变量传给它。
_ENVIRONMENT = ("PATH", "LANG", "LC_ALL", "TMPDIR", "SYSTEMROOT", "VIRTUAL_ENV")


class SubprocessParser:
    def __init__(self, timeout: float = TIMEOUT):
        self._timeout = timeout

    def supports(self, name: str) -> bool:
        return Path(name).suffix.lower() in READERS

    async def parse(self, path: Path, name: str) -> list[Section]:
        if not path.is_file():
            raise ParseFailed("原文件不存在，请重新上传")
        process = await asyncio.create_subprocess_exec(
            sys.executable, "-m", "infra.knowledge.extract", str(path), Path(name).suffix.lower(), cwd=ROOT,
            env={key: os.environ[key] for key in _ENVIRONMENT if key in os.environ},
            stdin=asyncio.subprocess.DEVNULL, stdout=asyncio.subprocess.PIPE, stderr=asyncio.subprocess.PIPE)
        try:
            async with asyncio.timeout(self._timeout):
                output, errors = await process.communicate()
        except TimeoutError:
            raise ParseFailed("解析超时，请拆分后上传") from None
        finally:
            if process.returncode is None:
                process.kill()
                await process.wait()
        if process.returncode:
            log.warning("Knowledge parser exited with %s: %s", process.returncode, errors[-2000:].decode(errors="replace"))
            raise ParseFailed("文件已损坏，或者内容与格式不符")
        result = json.loads(output)
        if "error" in result:
            raise ParseFailed(result["error"])
        return [Section(*item) for item in result["sections"]]
