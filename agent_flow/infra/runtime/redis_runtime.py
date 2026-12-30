"""运行控制、事件传输和归档的 Redis 实现。任务只在本进程执行，事件和控制状态跨进程共享。"""
from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid
from contextlib import suppress

from redis.asyncio import Redis

from application.ports.runtime import FINAL_EVENTS, StreamItem
from domain.execution import WORKER_SHUTDOWN, current_execution_guard
from infra.runtime.control import REDIS_FAILURES, RedisExecutionControl
from infra.runtime.event_journal import START, EventJournal, ordered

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
        lease = current_execution_guard.get()
        if lease is not None:
            return await self.retry(lambda: self.journal.append(RUN, run_id, event, durable=True, lease=lease))
        for attempt in range(3):
            try:
                return await asyncio.wait_for(self.journal.append(RUN, run_id, event, durable=True), 5)
            except REDIS_FAILURES:
                if attempt == 2:
                    raise
                await asyncio.sleep((0.05, 0.15)[attempt])

    async def _append_transient(self, run_id, event):
        """丢失一段流式文字不影响结果，不能因此中断或重启模型调用。调用方在后台发送，可以多等一会儿。"""
        if not self.redis_available:
            return None
        try:
            return await asyncio.wait_for(self.journal.append(RUN, run_id, event), 2)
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
        seen = set()
        while True:
            generation, position_id = await self._resume_position(run_id, cursor) if cursor else ("", None)
            if position_id is None:
                yield StreamItem('reset', reason='cursor_expired' if cursor else 'initial')
                events, generation, position_id = await self._bootstrap(run_id)
                for event in events:
                    if event['event_id'] not in seen:
                        seen.add(event['event_id'])
                        yield StreamItem('event', event=event)
            yield StreamItem('ready', cursor=f'{generation}/{position_id}')
            while True:
                entries, continuous = await self._next_entries(run_id, generation, position_id)
                if not continuous:
                    cursor = f'{generation}/{position_id}'
                    seen.clear()
                    break
                if not entries:
                    seen.clear()
                    yield StreamItem('heartbeat')
                for position_id, fields in entries:
                    event = json.loads(fields['event'])
                    checkpoint = f'{generation}/{position_id}'
                    if event['event_id'] in seen:
                        yield StreamItem('checkpoint', cursor=checkpoint)
                    else:
                        yield StreamItem('event', cursor=checkpoint, event=event)

    async def _next_entries(self, run_id, generation, position_id):
        """等待新事件。第二个返回值为 False 表示事件被删除，或者中间有一段已经过期，要重新定位。"""
        key, meta, *_ = self.journal.keys(RUN, run_id)
        async with self.redis.pipeline(transaction=False) as pipe:
            pipe.xread({key: position_id}, count=200, block=HEARTBEAT_MS)
            pipe.hget(meta, 'generation')
            pipe.xrange(key, count=1)
            # 等待审批可能超过保留期，有人在看时代次不能过期。
            pipe.expire(meta, self.journal.double_retention)
            batches, current, first, _ = await pipe.execute()
        entries = [entry for _, batch in batches for entry in batch]
        missed = entries and first and position_id != START and position(position_id) < position(first[0][0])
        return entries, current == generation and not missed

    async def _resume_position(self, run_id, cursor):
        """返回当前代次，以及游标对应的位置。游标已经失效时位置是 None。"""
        key, meta, *_ = self.journal.keys(RUN, run_id)
        oldest = f"{max(0, int((time.time() - self.retention) * 1000))}-0"
        async with self.redis.pipeline(transaction=True) as pipe:
            pipe.xtrim(key, minid=oldest, approximate=False)
            pipe.xrange(key, count=1)
            pipe.hmget(meta, 'generation', 'watermark')
            _, first, (generation, watermark) = await pipe.execute()
        watermark = watermark or START
        try:
            prior, value = cursor.split('/', 1)
            current = position(value)
            if prior != generation or len(current) != 2 or min(current) < 0 or current > position(watermark):
                return generation, None
        except ValueError:
            return generation, None
        if value == watermark == START or (first and position(first[0][0]) <= current):
            return generation, value
        return generation, None

    async def _bootstrap(self, run_id):
        """已保存的事件是完整的。运行还没有结束时，再补上正在输出的文字。"""
        events, generation, position_id = await self.journal.snapshot(RUN, run_id)
        if not any(event['name'] in FINAL_EVENTS for event in events):
            completed = {event['payload'].get('call_id') for event in events if event['name'] == 'llm.completed'}
            events += [event async for event in self._deltas(run_id, position_id)
                       if event['payload'].get('call_id') not in completed]
        return ordered(events), generation, position_id

    async def _deltas(self, run_id, position_id):
        key, start = self.journal.keys(RUN, run_id)[0], '-'
        while position_id != START:
            batch = await self.redis.xrange(key, min=start, max=position_id, count=500)
            if not batch:
                break
            for _, fields in batch:
                event = json.loads(fields['event'])
                if event['name'] == 'llm.delta':
                    yield event
            start = '(' + batch[-1][0]

    async def delete_runtime(self, run_id):
        for item in await self.confirmations(run_id):
            await self.redis.delete(self.key(f"confirmation:{item['confirmation_id']}"))
        await self.journal.delete(RUN, run_id)
        await self.redis.delete(self.key(f"control:v3:{run_id}"), self.key(f"confirmations:{run_id}"))
        await self.redis.srem(self.key("control:v3:active"), run_id)
