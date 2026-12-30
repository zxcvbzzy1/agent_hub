"""文件的分块接收和发送。先写到临时文件，摘要一致后才交给业务。"""
from __future__ import annotations

import asyncio
import hashlib
from collections.abc import AsyncIterator, Callable, Iterator
from contextlib import asynccontextmanager
from pathlib import Path
from typing import Any

IDLE_TIMEOUT = 30
MAX_FILE_BYTES = 200 * 1024 * 1024
CHUNK_BYTES = 256 * 1024


async def _next(requests: AsyncIterator[Any]) -> Any:
    try:
        return await asyncio.wait_for(anext(requests), IDLE_TIMEOUT)
    except StopAsyncIteration:
        raise ValueError("文件没有传完") from None


async def receive_header(requests: AsyncIterator[Any]) -> Any:
    first = await _next(requests)
    if first.WhichOneof("item") != "header":
        raise ValueError("第一条消息必须是 header")
    return first.header


@asynccontextmanager
async def receive_file(requests: AsyncIterator[Any], temporary: Callable[[], Path],
                       limit: int = MAX_FILE_BYTES):
    """接收到结尾的摘要为止，返回临时文件和摘要。退出时删除没有被移走的临时文件。"""
    path = await asyncio.to_thread(temporary)
    try:
        digest, size = hashlib.sha256(), 0
        with path.open("wb") as stream:
            while (item := await _next(requests)).WhichOneof("item") == "chunk":
                size += len(item.chunk)
                if size > limit:
                    raise ValueError("文件超过大小上限")
                digest.update(item.chunk)
                await asyncio.to_thread(stream.write, item.chunk)
        if item.WhichOneof("item") != "sha256" or item.sha256 != digest.hexdigest():
            raise ValueError("文件内容与 sha256 不一致")
        yield path, item.sha256
    finally:
        await asyncio.to_thread(path.unlink, missing_ok=True)


def _read(path: Path) -> Iterator[bytes]:
    with path.open("rb") as stream:
        while chunk := stream.read(CHUNK_BYTES):
            yield chunk


async def send_file(path: Path) -> AsyncIterator[dict[str, Any]]:
    """依次返回文件的每一块，最后是摘要。"""
    digest = hashlib.sha256()
    async for chunk in send_chunks(_read(path)):
        digest.update(chunk)
        yield {"chunk": chunk}
    yield {"sha256": digest.hexdigest()}


async def send_chunks(chunks: Iterator[bytes]) -> AsyncIterator[bytes]:
    while (chunk := await asyncio.to_thread(next, chunks, b"")):
        yield chunk
