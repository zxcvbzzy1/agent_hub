"""根据配置启用监控。地址留空时不启用，也关闭 SDK 默认的上报。"""
from __future__ import annotations

import logging

from application.ports.agents import Observer
from bootstrap.settings import Settings
from infra.observability.null import NullObserver

log = logging.getLogger(__name__)


def build_observer(settings: Settings, *, automatic: bool) -> Observer:
    config = settings.langfuse
    if not config.base_url:
        log.info("没有配置 langfuse.base_url，不上报运行监控数据")
        return NullObserver()
    from infra.observability.langfuse_observer import LangfuseObserver
    return LangfuseObserver(base_url=config.base_url, public_key=config.public_key, secret_key=config.secret_key,
                            environment=settings.env, metadata_only=config.content == "metadata",
                            automatic=automatic, secrets=settings.secrets())
