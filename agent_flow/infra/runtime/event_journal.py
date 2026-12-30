"""运行事件的保存和归档：先写 Redis，再由后台写入 MongoDB。

live 是实时流，pending 保存还没有归档的正文，archive 是归档队列，只有写入数据库的条目才会确认。
"""
from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid

from redis.exceptions import ResponseError

from domain.execution import USER_CANCELLED, ExecutionRevoked

log = logging.getLogger(__name__)
START = '0-0'


def encode(value):
    return json.dumps(value, ensure_ascii=False, default=str)


def ordered(events):
    return sorted(events, key=lambda e: (e.get('created_at', 0), e['event_id']))


# 执行权限、删除标记和写入在同一个脚本里完成：中间不会插入撤销或删除，也只要一次往返。
# KEYS: live, meta, pending, deleted, dedup, archive, control
# ARGV: 编号, 正文, 新代次, 保留秒数, 最大条数, 最早位置, category, scope, 是否保存, owner, token, 是否收尾
_APPEND = """
if ARGV[10] ~= '' then
    local lease = redis.call('HMGET', KEYS[7], 'owner_worker', 'execution_token', 'revoked', 'status', 'cancel_requested')
    if lease[1] ~= ARGV[10] or lease[2] ~= ARGV[11] then return {'revoked'} end
    if ARGV[12] == '' then
        if lease[3] == 'true' or (lease[4] ~= '"pending"' and lease[4] ~= '"running"') then return {'revoked'} end
        if lease[5] == 'true' then return {'cancelled'} end
    end
end
if redis.call('SISMEMBER', KEYS[4], '*') == 1 then return {'deleted'} end
local durable = ARGV[9] == '1'
if durable then
    local previous = redis.call('HGET', KEYS[5], ARGV[1])
    if previous then return {'ok', previous, 0} end
end
local id = redis.call('XADD', KEYS[1], '*', 'event', ARGV[2])
redis.call('XTRIM', KEYS[1], 'MAXLEN', '~', ARGV[5])
redis.call('XTRIM', KEYS[1], 'MINID', '~', ARGV[6])
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('HSETNX', KEYS[2], 'generation', ARGV[3])
redis.call('HSET', KEYS[2], 'watermark', id)
redis.call('EXPIRE', KEYS[2], ARGV[4] * 2)
if not durable then return {'ok', id, 0} end
redis.call('HSET', KEYS[3], ARGV[1], ARGV[2])
redis.call('HSET', KEYS[5], ARGV[1], id)
redis.call('EXPIRE', KEYS[5], ARGV[4])
redis.call('XADD', KEYS[6], '*', 'category', ARGV[7], 'scope', ARGV[8], 'event_id', ARGV[1])
return {'ok', id, redis.call('XLEN', KEYS[6])}
"""

# KEYS: archive, pending, metrics
_ACK = """
for i=2,#ARGV,2 do
    redis.call('XACK', KEYS[1], ARGV[1], ARGV[i])
    redis.call('XDEL', KEYS[1], ARGV[i])
    redis.call('HDEL', KEYS[2], ARGV[i+1])
end
redis.call('HINCRBY', KEYS[3], 'archived', (#ARGV - 1) / 2)
"""

# 先留下删除标记再删数据库。中途退出时，队列里的删除操作会补做。
# KEYS: live, meta, pending, deleted, dedup, archive
_DELETE = """
local waiting = redis.call('HLEN', KEYS[3])
redis.call('SADD', KEYS[4], '*')
redis.call('PERSIST', KEYS[4])
redis.call('DEL', KEYS[1], KEYS[3], KEYS[5])
redis.call('HSET', KEYS[2], 'generation', ARGV[1])
redis.call('EXPIRE', KEYS[2], ARGV[2])
redis.call('XADD', KEYS[6], '*', 'operation', 'delete', 'category', ARGV[3], 'scope', ARGV[4])
return waiting
"""


class EventJournal:
    group = 'archive-v1'
    collection = 'events'

    def __init__(self, runtime, store):
        self.runtime, self.redis = runtime, runtime.redis
        self.store, self.namespace = store, store.event_namespace
        self.append_script = self.redis.register_script(_APPEND)
        self.ack_script = self.redis.register_script(_ACK)
        self.delete_script = self.redis.register_script(_DELETE)
        self.aof_enabled = None
        self.task = None
        self._start_lock = asyncio.Lock()
        # 只有一个进程，归档和删除在进程内排队就够了。重启时短暂重叠也安全：
        # 消费组不会重复分配，写库不覆盖已有事件，写完还会再查一次删除标记。
        self._archiving = asyncio.Lock()
        self.stop = asyncio.Event()
        self.wakeup = asyncio.Event()
        self.batch_size = 500
        self.claim_idle_ms = 30000
        self.claim_cursor = START

    def key(self, suffix):
        return self.runtime.key(f'events:v3:{self.namespace}:{suffix}')

    def keys(self, category, scope):
        base = self.key(f'{category}:{scope}')
        return [base + suffix for suffix in (':live', ':meta', ':pending', ':deleted', ':dedup')]

    @property
    def queue(self):
        return self.key('archive')

    @property
    def double_retention(self):
        """代次和删除标记要比实时流活得久。"""
        return self.runtime.retention * 2

    async def start(self):
        async with self._start_lock:
            if self.task:
                return
            await asyncio.to_thread(self._ensure_indexes)
            await self.ensure_group()
            self.stop.clear()
            self.task = asyncio.create_task(self._work(), name='event-archive')

    def _ensure_indexes(self):
        self.store.ensure_index(self.collection, [('event_id', 1)], unique=True)
        self.store.ensure_index(self.collection, [('run_id', 1), ('created_at', 1), ('event_id', 1)])

    async def ensure_group(self):
        try:
            await self.redis.xgroup_create(self.queue, self.group, id='0-0', mkstream=True)
        except ResponseError as exc:
            if 'BUSYGROUP' not in str(exc):
                raise

    async def close(self):
        if self.task:
            self.stop.set()
            self.wakeup.set()
            # 不能取消正在写库的操作，否则不知道该不该确认。
            await self.task
            self.task = None

    # ── 写入 ─────────────────────────────────────────────────────

    async def append(self, category, scope, event, *, durable=False, lease=None):
        """写入一条事件并返回位置。lease 是执行凭证，失效时不写入。重复提交返回原来的位置。"""
        control, owner, token, finalizing = lease.credentials() if lease else (self.key('no-lease'), '', '', '')
        oldest = max(0, int((time.time() - self.runtime.retention) * 1000))
        status, *result = await self.append_script(
            keys=[*self.keys(category, scope), self.queue, control],
            args=[event['event_id'], encode(event), uuid.uuid4().hex, self.runtime.retention, self.runtime.maxlen,
                  f'{oldest}-0', category, scope, '1' if durable else '', owner, token, finalizing])
        if status == 'revoked':
            raise ExecutionRevoked(f'Execution permission revoked: {scope}')
        if status == 'cancelled':
            raise asyncio.CancelledError(USER_CANCELLED)
        if status == 'deleted':
            raise ValueError('Cannot publish a deleted event or stream')
        cursor, queued = result
        if queued >= self.batch_size:
            self.wakeup.set()
        return cursor

    async def delete(self, category, scope):
        """删除全部事件。删除标记会挡住迟到的写入和归档。"""
        async with self._archiving:
            waiting = await self.delete_script(
                keys=[*self.keys(category, scope), self.queue],
                args=[uuid.uuid4().hex, self.double_retention, category, scope])
            return waiting + await asyncio.to_thread(self.store.delete_many, self.collection, {'run_id': scope})

    # ── 读取 ─────────────────────────────────────────────────────

    async def snapshot(self, category, scope):
        """返回全部已保存的事件、代次和对应的位置，这个位置之后的事件从实时流读取。

        必须先读待归档再读数据库，顺序反了会漏掉中间刚归档的事件。
        """
        _, meta, pending, deleted, _ = self.keys(category, scope)
        async with self.redis.pipeline(transaction=True) as pipe:
            pipe.hsetnx(meta, 'generation', uuid.uuid4().hex)
            pipe.expire(meta, self.double_retention)
            pipe.hmget(meta, 'generation', 'watermark')
            pipe.hvals(pending)
            pipe.sismember(deleted, '*')
            _, _, (generation, watermark), waiting, removed = await pipe.execute()
        if removed:
            return [], generation, watermark or START
        archived = await asyncio.to_thread(self.store.find_many, self.collection, {'run_id': scope},
                                           sort=[('created_at', 1), ('event_id', 1)])
        events = {event['event_id']: event for event in archived}
        events.update((event['event_id'], event) for event in map(json.loads, waiting))
        return ordered(events.values()), generation, watermark or START

    async def events(self, category, scope):
        return (await self.snapshot(category, scope))[0]

    # ── 归档 ─────────────────────────────────────────────────────

    async def flush_once(self):
        """归档一批，返回确认的条数。没有成功的留在消费组里，以后重试。"""
        async with self._archiving:
            grouped = {}
            for rid, fields in await self._next_batch():
                grouped.setdefault((fields['category'], fields['scope']), []).append((rid, fields))
            return sum([await self._archive(*flow, batch) for flow, batch in grouped.items()])

    async def _next_batch(self):
        async with self.redis.pipeline(transaction=False) as pipe:
            pipe.xautoclaim(self.queue, self.group, self.runtime.worker_id, min_idle_time=self.claim_idle_ms,
                            start_id=self.claim_cursor, count=self.batch_size)
            pipe.xreadgroup(self.group, self.runtime.worker_id, {self.queue: '>'}, count=self.batch_size)
            claimed, fresh = await pipe.execute()
        self.claim_cursor = claimed[0]
        return [*claimed[1], *(row for _, entries in fresh for row in entries)]

    async def _archive(self, category, scope, batch):
        deletions = [(rid, fields) for rid, fields in batch if fields.get('operation') == 'delete']
        done = await self._archive_deletions(category, scope, deletions) if deletions else []
        if len(deletions) < len(batch):
            done += await self._archive_events(category, scope, [
                (rid, fields) for rid, fields in batch if fields.get('operation') != 'delete'])
        if done:
            await self.ack_script(keys=[self.queue, self.keys(category, scope)[2], self.key('metrics')],
                                  args=[self.group, *(value for pair in done for value in pair)])
        return len(done)

    async def _archive_deletions(self, category, scope, rows):
        try:
            for _, fields in rows:
                # 旧版本的队列里可能有只删除部分事件的条目。
                ids = json.loads(fields.get('ids', '["*"]'))
                query = {'run_id': scope} if ids == ['*'] else {'event_id': {'$in': ids}}
                await asyncio.to_thread(self.store.delete_many, self.collection, query)
        except Exception as exc:
            await self._failed(len(rows), exc)
            return []
        # 数据库已经删完，标记只需要再挡住迟到的写入。
        await self.redis.expire(self.keys(category, scope)[3], self.double_retention)
        return [(rid, '') for rid, _ in rows]

    async def _archive_events(self, category, scope, rows):
        deleted_key = self.keys(category, scope)[3]
        bodies, deleted = await self._bodies(category, scope, rows)
        events = {rid: json.loads(body) for rid, body in bodies.items() if body}
        inserts = [event for event in events.values() if not deleted & {'*', event['event_id']}]
        saved = set()
        if inserts:
            try:
                saved = await asyncio.to_thread(self.store.upsert_events, self.collection, inserts)
                # 写库期间可能被删除，以删除标记为准。
                deleted = await self.redis.smembers(deleted_key)
                removed = [event['event_id'] for event in inserts if deleted & {'*', event['event_id']}]
                if removed:
                    await asyncio.to_thread(self.store.delete_many, self.collection, {'event_id': {'$in': removed}})
            except Exception as exc:
                await self._failed(len(inserts), exc)
                saved = set()
            else:
                if len(saved) < len(inserts):
                    await self._failed(len(inserts) - len(saved))
        unsaved = {event['event_id'] for event in inserts} - saved
        # 没有正文说明已经归档或删除，直接确认。
        return [(rid, events[rid]['event_id'] if rid in events else fields.get('event_id', ''))
                for rid, fields in rows if rid not in events or events[rid]['event_id'] not in unsaved]

    async def _bodies(self, category, scope, rows):
        """队列只有编号，正文在 pending 里。旧版本写入的条目自带正文。"""
        _, _, pending, deleted, _ = self.keys(category, scope)
        bodies = {rid: fields.get('event') for rid, fields in rows}
        missing = [(rid, fields['event_id']) for rid, fields in rows if not bodies[rid]]
        async with self.redis.pipeline(transaction=False) as pipe:
            pipe.smembers(deleted)
            if missing:
                pipe.hmget(pending, [event_id for _, event_id in missing])
            tombstones, *found = await pipe.execute()
        if missing:
            bodies.update(zip((rid for rid, _ in missing), found[0], strict=True))
        return bodies, tombstones

    async def _failed(self, count, error=None):
        log.error('Event archive left %s entries for retry', count, exc_info=error)
        await self.redis.hincrby(self.key('metrics'), 'archive_failures', count)

    async def stats(self):
        async with self.redis.pipeline(transaction=False) as pipe:
            pipe.xrange(self.queue, count=1)
            pipe.xlen(self.queue)
            pipe.xpending(self.queue, self.group)
            pipe.hgetall(self.key('metrics'))
            oldest, queued, pending, metrics = await pipe.execute()
        return {'aof_enabled': self.aof_enabled, 'queued': queued, 'pending': pending['pending'],
                'oldest_age_seconds': max(0, time.time() - int(oldest[0][0].split('-')[0]) / 1000) if oldest else 0,
                **{name: int(metrics.get(name, 0)) for name in ('archived', 'archive_failures')}}

    async def _work(self):
        last_report = 0
        while not self.stop.is_set():
            try:
                await asyncio.wait_for(self.wakeup.wait(), 1)
            except TimeoutError:
                pass
            self.wakeup.clear()
            try:
                count = await self.flush_once()
                if count >= self.batch_size:
                    self.wakeup.set()
                if time.monotonic() - last_report >= 60:
                    last_report = time.monotonic()
                    stats = await self.stats()
                    if stats['oldest_age_seconds'] > 60:
                        log.warning('Event archive backlog: %s', stats)
            except ResponseError as exc:
                if 'NOGROUP' in str(exc):
                    try:
                        await self.ensure_group()
                    except Exception:
                        log.exception('Event archive group recovery failed; will retry')
                else:
                    log.exception('Event archive worker failed; will retry')
            except Exception:
                log.exception('Event archive worker failed; will retry')
