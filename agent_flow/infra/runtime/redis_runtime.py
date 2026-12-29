"""运行控制、事件传输和归档的 Redis 实现。任务只在本进程执行，事件和控制状态跨进程共享。"""
from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid
from contextlib import suppress

from redis.asyncio import Redis

from application.ports.runtime import StreamItem
from domain.execution import WORKER_SHUTDOWN, current_execution_guard
from infra.runtime.control import REDIS_FAILURES, RedisExecutionControl
from infra.runtime.event_journal import EventJournal, ordered
from infra.runtime.state_cache import RunStateCache

RUN = 'run'
HEARTBEAT_MS = 15000


def position(cursor):
    return tuple(map(int, cursor.split('-')))


class RedisRuntime(RedisExecutionControl):
    def __init__(self, store, *, url, prefix, retention=86400, maxlen=100000,
                 heartbeat_interval=5, heartbeat_ttl=30, probe_delays=(5, 10, 20, 40, 80),
                 redis_retry_delays=(5, 10, 20, 40, 80)):
        if heartbeat_interval <= 0 or heartbeat_ttl <= heartbeat_interval:
            raise ValueError("心跳 TTL 必须大于正数心跳间隔")
        if len(probe_delays) != 5 or not redis_retry_delays or any(v <= 0 for v in (*probe_delays, *redis_retry_delays)):
            raise ValueError("需要五个正数探测间隔，重试间隔必须为非空正数序列")
        self.url, self.prefix = url, prefix
        self.retention, self.maxlen = retention, maxlen
        self.heartbeat_interval, self.heartbeat_ttl = heartbeat_interval, heartbeat_ttl
        self.probe_delays, self.retry_delays = tuple(probe_delays), tuple(redis_retry_delays)
        # XREAD 最多阻塞 15 秒，读超时要留出余量。
        self.redis = Redis.from_url(self.url, decode_responses=True, socket_connect_timeout=5, socket_timeout=30)
        self.worker_id = str(uuid.uuid4())
        self._tasks, self._claims, self._finalizing = {}, {}, set()
        self._stop_reasons = {}
        self.on_health = self.on_orphan = None
        self.redis_available = True
        self.closing = False
        self._maintenance = None
        self.cache = RunStateCache(self.redis, self.key)
        self.journal = EventJournal(self, store)

    def key(self, suffix):
        return f"{self.prefix}:{suffix}"

    async def start(self):
        if self._maintenance is not None:
            return
        self.closing = False
        try:
            await self.redis.ping()
            version = (await self.redis.info("server"))["redis_version"]
            if tuple(int(v) for v in version.split(".")[:2]) < (6, 2):
                raise RuntimeError("事件归档需要 Redis 6.2 以上")
            self.journal.aof_enabled = bool((await self.redis.info('persistence')).get('aof_enabled'))
            if not self.journal.aof_enabled:
                logging.getLogger(__name__).warning('Redis 没有开启 AOF：重启会丢失还没有归档的事件')
            await self._heartbeat()
            await self.journal.start()
        except Exception:
            await self.redis.aclose()
            raise
        self._maintenance = asyncio.create_task(self._maintain(), name="redis-runtime-controls")

    async def close(self):
        self.closing = True
        tasks = list(self._tasks.values())
        for run_id, task in list(self._tasks.items()):
            self.stop(run_id, task, WORKER_SHUTDOWN)
        await asyncio.gather(*tasks, return_exceptions=True)
        if self._maintenance:
            self._maintenance.cancel()
            with suppress(asyncio.CancelledError):
                await self._maintenance
            self._maintenance = None
        await self.journal.close()
        try:
            await self.redis.delete(self.key(f"worker:{self.worker_id}"))
        finally:
            await self.redis.aclose()

    async def ping(self):
        await self.redis.ping()

    # ── 事件 ─────────────────────────────────────────────────────

    async def append(self, run_id, event, *, durable):
        if not durable:
            return await self._append_transient(run_id, event)
        guard = current_execution_guard.get()
        if guard is not None:
            async def operation():
                await guard(publication=True)
                return await self.journal.append(RUN, run_id, event, durable=True)
            return await self.retry(operation)
        for attempt in range(3):
            try:
                return await asyncio.wait_for(self.journal.append(RUN, run_id, event, durable=True), 5)
            except REDIS_FAILURES:
                if attempt == 2:
                    raise
                await asyncio.sleep((0.05, 0.15)[attempt])

    async def _append_transient(self, run_id, event):
        """丢失一段流式文字不影响结果，不能因此中断或重启模型调用。"""
        if not self.redis_available:
            return None
        try:
            return await asyncio.wait_for(self.journal.append(RUN, run_id, event), 0.5)
        except REDIS_FAILURES:
            self.redis_failed()
            return None

    async def events(self, run_id):
        if current_execution_guard.get() is not None:
            return await self.retry(lambda: self.journal.events(RUN, run_id), revalidate=True)
        return await self.journal.events(RUN, run_id)

    async def delete_events(self, run_id):
        return await self.journal.delete(RUN, run_id)

    async def watch(self, run_id, cursor=""):
        """先补历史，再接实时事件。游标由流的代次和位置组成，对调用方不透明。"""
        keys = self.journal.keys(RUN, run_id)
        key, meta = keys[:2]
        await self.redis.hsetnx(meta, 'generation', uuid.uuid4().hex)
        generation = await self.redis.hget(meta, 'generation')
        seen = set()
        while True:
            position_id = await self._resume_position(key, meta, generation, cursor)
            if position_id is None:
                yield StreamItem('reset', reason='cursor_expired' if cursor else 'initial')
                events, position_id, generation = await self._bootstrap(run_id, key, keys[4])
                for event in events:
                    if event['event_id'] not in seen:
                        seen.add(event['event_id'])
                        yield StreamItem('event', event=event)
            await self.journal.touch(RUN, run_id, 'service')
            yield StreamItem('ready', cursor=f'{generation}/{position_id}')
            while True:
                batches = await self.redis.xread({key: position_id}, count=200, block=HEARTBEAT_MS)
                current = await self.redis.hget(meta, 'generation')
                if current != generation or (batches and await self._fell_behind(key, position_id)):
                    cursor, generation = f'{generation}/{position_id}', current
                    seen.clear()
                    break
                if not batches:
                    seen.clear()
                    await self.journal.touch(RUN, run_id, 'service')
                    yield StreamItem('heartbeat')
                for _, entries in batches:
                    for position_id, fields in entries:
                        event = json.loads(fields['event'])
                        checkpoint = f'{generation}/{position_id}'
                        if event['event_id'] in seen:
                            yield StreamItem('checkpoint', cursor=checkpoint)
                        else:
                            yield StreamItem('event', cursor=checkpoint, event=event)

    async def _resume_position(self, key, meta, generation, cursor):
        """游标仍然有效时返回可以继续读取的位置，否则返回 None。"""
        oldest = f"{max(0, int((time.time() - self.retention) * 1000))}-0"
        await self.redis.xtrim(key, minid=oldest, approximate=False)
        if not cursor:
            return None
        first = await self.redis.xrange(key, count=1)
        watermark = self.journal.latest_stream_id(*(await self.redis.hmget(meta, 'watermark', 'high')))
        try:
            prior, value = cursor.split('/', 1)
            current = position(value)
            if prior != generation or len(current) != 2 or min(current) < 0 or current > position(watermark):
                return None
        except (ValueError, AttributeError):
            return None
        if value == watermark == '0-0' or (first and position(first[0][0]) <= current):
            return value
        return None

    async def _bootstrap(self, run_id, key, tombstones):
        archived, position_id, generation = await self.journal.snapshot(
            RUN, run_id, lambda: self.journal.history(RUN, run_id))
        # 归档历史是完整的，这里只补保存在实时流里的临时事件。
        buffered, start = [], '-'
        while position_id != '0-0':
            batch = await self.redis.xrange(key, min=start, max=position_id, count=500)
            if not batch:
                break
            buffered.extend(json.loads(fields['event']) for _, fields in batch)
            start = '(' + batch[-1][0]
        deleted = await self.redis.smembers(tombstones)
        events = [event for event in ordered([*archived, *buffered])
                  if '*' not in deleted and event['event_id'] not in deleted]
        return events, position_id, generation

    async def _fell_behind(self, key, position_id):
        first = await self.redis.xrange(key, count=1)
        return bool(position_id != '0-0' and first and position(position_id) < position(first[0][0]))

    async def delete_runtime(self, run_id):
        for item in await self.confirmations(run_id):
            await self.redis.delete(self.key(f"confirmation:{item['confirmation_id']}"))
        await self.cache.invalidate(run_id)
        await self.journal.delete(RUN, run_id)
        await self.redis.delete(self.journal.keys(RUN, run_id)[0], self.key(f"control:v3:{run_id}"),
                                self.key(f"confirmations:{run_id}"))
        await self.redis.srem(self.key("control:v3:active"), run_id)
