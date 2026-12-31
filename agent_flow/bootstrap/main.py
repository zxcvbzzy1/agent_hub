"""启动 agent_flow 的 gRPC 服务：python -m bootstrap.main --config ../config/agent_flow.yaml"""
from __future__ import annotations

import argparse
import asyncio
import logging
import signal
import sys
from pathlib import Path

from openai import OpenAIError
from pymongo.errors import PyMongoError
from redis.exceptions import RedisError

from bootstrap.container import Container
from bootstrap.settings import GrpcSettings, Settings, SettingsError, load_settings
from rpc.server import RpcServer, Tls

log = logging.getLogger("agent_flow")
DEFAULT_CONFIG = Path(__file__).resolve().parents[2] / "config" / "agent_flow.yaml"


def _tls(settings: GrpcSettings) -> Tls | None:
    if not settings.tls_cert:
        return None
    try:
        return Tls(Path(settings.tls_cert).read_bytes(), Path(settings.tls_key).read_bytes())
    except OSError as exc:
        raise SettingsError(f"无法读取 grpc 的证书文件 {exc.filename}：{exc.strerror}") from exc


async def serve(settings: Settings) -> None:
    container = Container(settings)
    try:
        await container.start()
        server = RpcServer(container.services(), token=settings.grpc.token, listen=settings.grpc.listen,
                           tls=_tls(settings.grpc), unavailable=(RedisError, PyMongoError, OpenAIError))
        await server.start()
        log.info("agent_flow 已启动，监听 %s", settings.grpc.listen)
        stopped, loop = asyncio.Event(), asyncio.get_running_loop()
        for name in (signal.SIGINT, signal.SIGTERM):
            loop.add_signal_handler(name, stopped.set)
        await stopped.wait()
        log.info("正在停止")
        await server.stop()
    finally:
        await container.close()


def main() -> None:
    parser = argparse.ArgumentParser(description="AgentHub 智能体服务")
    parser.add_argument("--config", type=Path, default=DEFAULT_CONFIG, help="配置文件，默认 config/agent_flow.yaml")
    arguments = parser.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(levelname)s %(name)s %(message)s")
    # 第三方库的请求日志会带上完整地址。
    for name in ("httpx", "httpx2", "httpcore", "openai"):
        logging.getLogger(name).setLevel(logging.WARNING)
    try:
        asyncio.run(serve(load_settings(arguments.config)))
    except (SettingsError, RedisError, PyMongoError) as exc:
        sys.exit(f"启动失败：{exc}")


if __name__ == "__main__":
    main()
