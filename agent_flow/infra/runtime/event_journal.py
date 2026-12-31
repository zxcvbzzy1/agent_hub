"""运行事件的保存和落库：先写 Redis，再定时成批写入 MongoDB。

live 是实时流，pending 保存还没有落库的正文，waiting 登记有内容要处理的运行。写库成功后才删除正文。
"""
from __future__ import annotations

import asyncio
import json
import logging
import time
import uuid
from contextlib import suppress

from domain.execution import USER_CANCELLED, ExecutionRevoked
from infra.runtime.control import lua_is_active

log = logging.getLogger(__name__)
START = '0-0'


def encode(value):
    return json.dumps(value, ensure_ascii=False, default=str)


def ordered(events):
    return sorted(events, key=lambda e: (e.get('created_at', 0), e['event_id']))


# 执行权限、删除标记和写入在同一个脚本里完成：中间不会插入撤销或删除，也只要一次往返。
# KEYS: live, meta, pending, deleted, dedup, waiting, control
# ARGV: 编号, 正文, 新代次, 保留秒数, 最大条数, 最早位置, 运行编号, 是否保存, owner, token, 是否收尾
_APPEND = """
if ARGV[9] ~= '' then
    local lease = redis.call('HMGET', KEYS[7], 'owner_worker', 'execution_token', 'revoked', 'status', 'cancel_requested')
    if lease[1] ~= ARGV[9] or lease[2] ~= ARGV[10] then return {'revoked'} end
    if ARGV[11] == '' then
        if lease[3] == 'true' or not STATUS_IS_ACTIVE then return {'revoked'} end
        if lease[5] == 'true' then return {'cancelled'} end
    end
end
if redis.call('SISMEMBER', KEYS[4], '*') == 1 then return {'deleted'} end
local durable = ARGV[8] == '1'
if durable then
    local previous = redis.call('HGET', KEYS[5], ARGV[1])
    if previous then return {'ok', previous} end
end
local id = redis.call('XADD', KEYS[1], '*', 'event', ARGV[2])
redis.call('XTRIM', KEYS[1], 'MAXLEN', '~', ARGV[5])
redis.call('XTRIM', KEYS[1], 'MINID', '~', ARGV[6])
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('HSETNX', KEYS[2], 'generation', ARGV[3])
redis.call('HSET', KEYS[2], 'watermark', id)
redis.call('EXPIRE', KEYS[2], ARGV[4] * 2)
if durable then
    redis.call('HSET', KEYS[3], ARGV[1], ARGV[2])
    redis.call('HSET', KEYS[5], ARGV[1], id)
    redis.call('EXPIRE', KEYS[5], ARGV[4])
    redis.call('SADD', KEYS[6], ARGV[7])
end
return {'ok', id}
""".replace("STATUS_IS_ACTIVE", lua_is_active("lease[4]"))

# 删掉已经落库的正文。写库期间又有新事件时，运行要留在 waiting 里；已经被删除时返回 1，由调用方删库。
# KEYS: pending, deleted, waiting    ARGV: 运行编号, 已落库的编号...
_SETTLE = """
if redis.call('SISMEMBER', KEYS[2], '*') == 1 then return 1 end
for i=2,#ARGV do redis.call('HDEL', KEYS[1], ARGV[i]) end
if redis.call('EXISTS', KEYS[1]) == 0 then redis.call('SREM', KEYS[3], ARGV[1]) end
return 0
"""

# 先留下删除标记并登记，再删数据库。中途退出时，下次落库会补删。
# KEYS: live, meta, pending, deleted, dedup, waiting    ARGV: 新代次, 代次的过期秒数, 运行编号
_DELETE = """
local count = redis.call('HLEN', KEYS[3])
redis.call('SADD', KEYS[4], '*')
redis.call('PERSIST', KEYS[4])
redis.call('SADD', KEYS[6], ARGV[3])
redis.call('DEL', KEYS[1], KEYS[3], KEYS[5])
redis.call('HSET', KEYS[2], 'generation', ARGV[1])
redis.call('EXPIRE', KEYS[2], ARGV[2])
return count
"""


class EventJournal:
    collection = 'events'

    def __init__(self, runtime, store, *, interval):
        self.runtime, self.redis, self.interval = runtime, runtime.redis, interval
        self.store, self.namespace = store, store.event_namespace
        self._append = self.redis.register_script(_APPEND)
        self._settle = self.redis.register_script(_SETTLE)
        self._delete = self.redis.register_script(_DELETE)
        self.waiting = self.key('waiting')
        self.batch_size = 500
        self._unsaved = 0  # 上次落库以后新增的条数
        self._task = None
        # 只有一个进程，落库和删除在进程内排队就够了。重启时短暂重叠也安全：
        # 写库不覆盖已有事件，删除正文前会再查一次删除标记。
        self._archiving = asyncio.Lock()
        self._stopping, self._wakeup = asyncio.Event(), asyncio.Event()

    def key(self, suffix):
        return self.runtime.key(f'events:v3:{self.namespace}:{suffix}')

    def keys(self, run_id):
        base = self.key(f'run:{run_id}')
        return [base + suffix for suffix in (':live', ':meta', ':pending', ':deleted', ':dedup')]

    @property
    def double_retention(self):
        """代次和删除标记要比实时流活得久。"""
        return self.runtime.retention * 2

    async def start(self):
        await asyncio.to_thread(self.ensure_indexes)
        await self._upgrade_queue()
        self._task = asyncio.create_task(self._work(), name='event-archive')

    def ensure_indexes(self):
        self.store.ensure_index(self.collection, [('event_id', 1)], unique=True)
        self.store.ensure_index(self.collection, [('run_id', 1), ('created_at', 1), ('event_id', 1)])

    async def _upgrade_queue(self):
        """旧版本用 Stream 排队，正文和删除标记本来就另外保存，只要登记运行编号。所有环境都升级后可以删掉。"""
        queue = self.key('archive')
        while rows := await self.redis.xrange(queue, count=500):
            async with self.redis.pipeline(transaction=True) as pipe:
                pipe.sadd(self.waiting, *{fields['scope'] for _, fields in rows})
                pipe.xdel(queue, *(rid for rid, _ in rows))
                await pipe.execute()
        await self.redis.delete(queue)

    async def close(self):
        """落完剩余的事件再退出。不能取消正在写库的操作，否则不知道有没有写成功。"""
        if self._task:
            self._stopping.set()
            self._wakeup.set()
            await self._task
            self._task = None

    # ── 写入 ─────────────────────────────────────────────────────

    async def append(self, run_id, event, *, durable=False, lease=None):
        """写入一条事件并返回位置。lease 是执行凭证，失效时不写入。重复提交返回原来的位置。"""
        control, owner, token, finalizing = lease.credentials() if lease else (self.key('no-lease'), '', '', '')
        oldest = max(0, int((time.time() - self.runtime.retention) * 1000))
        status, *position = await self._append(
            keys=[*self.keys(run_id), self.waiting, control],
            args=[event['event_id'], encode(event), uuid.uuid4().hex, self.runtime.retention, self.runtime.maxlen,
                  f'{oldest}-0', run_id, '1' if durable else '', owner, token, finalizing])
        if status == 'revoked':
            raise ExecutionRevoked(f'Execution permission revoked: {run_id}')
        if status == 'cancelled':
            raise asyncio.CancelledError(USER_CANCELLED)
        if status == 'deleted':
            raise ValueError('Cannot publish a deleted event or stream')
        if durable:
            self._unsaved += 1
            if self._unsaved >= self.batch_size:
                self._wakeup.set()
        return position[0]

    async def delete(self, run_id):
        """删除全部事件。删除标记会挡住迟到的写入。"""
        async with self._archiving:
            count = await self._delete(keys=[*self.keys(run_id), self.waiting],
                                       args=[uuid.uuid4().hex, self.double_retention, run_id])
            return count + await self._finish_deletion(run_id)

    # ── 读取 ─────────────────────────────────────────────────────

    async def snapshot(self, run_id):
        """返回全部已保存的事件、代次和对应的位置，这个位置之后的事件从实时流读取。

        必须先读 pending 再读数据库，顺序反了会漏掉中间刚落库的事件。
        """
        _, meta, pending, deleted, _ = self.keys(run_id)
        async with self.redis.pipeline(transaction=True) as pipe:
            pipe.hsetnx(meta, 'generation', uuid.uuid4().hex)
            pipe.expire(meta, self.double_retention)
            pipe.hmget(meta, 'generation', 'watermark')
            pipe.hvals(pending)
            pipe.sismember(deleted, '*')
            _, _, (generation, watermark), waiting, removed = await pipe.execute()
        if removed:
            return [], generation, watermark or START
        archived = await asyncio.to_thread(self.store.find_many, self.collection, {'run_id': run_id},
                                           sort=[('created_at', 1), ('event_id', 1)])
        events = {event['event_id']: event for event in archived}
        events.update((event['event_id'], event) for event in map(json.loads, waiting))
        return ordered(events.values()), generation, watermark or START

    async def events(self, run_id):
        return (await self.snapshot(run_id))[0]

    # ── 落库 ─────────────────────────────────────────────────────

    async def flush(self):
        """把等待的事件写入 MongoDB，返回写成功的条数。没有写成功的留到下一次，一个运行失败不影响其他运行。"""
        async with self._archiving:
            self._unsaved = 0
            runs = list(await self.redis.smembers(self.waiting))
            if not runs:
                return 0
            async with self.redis.pipeline(transaction=False) as pipe:
                for run_id in runs:
                    _, _, pending, deleted, _ = self.keys(run_id)
                    pipe.sismember(deleted, '*')
                    pipe.hvals(pending)
                rows = await pipe.execute()
            saved = 0
            for run_id, removed, bodies in zip(runs, rows[::2], rows[1::2], strict=True):
                try:
                    if removed:
                        await self._finish_deletion(run_id)
                    else:
                        saved += await self._save(run_id, [json.loads(body) for body in bodies])
                except Exception:
                    log.exception('Event archive failed, will retry run=%s events=%s', run_id, len(bodies))
            return saved

    async def _save(self, run_id, events):
        _, _, pending, deleted, _ = self.keys(run_id)
        total = 0
        # 没有正文时也要走一遍，把运行移出 waiting。
        for start in range(0, len(events) or 1, self.batch_size):
            batch = events[start:start + self.batch_size]
            saved = await asyncio.to_thread(self.store.upsert_events, self.collection, batch)
            if await self._settle(keys=[pending, deleted, self.waiting], args=[run_id, *saved]):
                await self._finish_deletion(run_id)  # 写库期间被删除，以删除为准。
                return total
            if len(saved) < len(batch):
                log.error('Event archive left %s events for retry run=%s', len(batch) - len(saved), run_id)
            total += len(saved)
        return total

    async def _finish_deletion(self, run_id):
        """删完数据库后，标记只需要再挡住迟到的写入。"""
        count = await asyncio.to_thread(self.store.delete_many, self.collection, {'run_id': run_id})
        async with self.redis.pipeline(transaction=True) as pipe:
            pipe.expire(self.keys(run_id)[3], self.double_retention)
            pipe.srem(self.waiting, run_id)
            await pipe.execute()
        return count

    async def _work(self):
        """启动时先落一次，处理上次留下的。之后定时落库，攒够一批时提前，退出前再落一次。"""
        while True:
            stopping = self._stopping.is_set()
            self._wakeup.clear()
            try:
                await self.flush()
            except Exception:
                log.exception('Event archive failed, will retry')
            if stopping:
                return
            with suppress(TimeoutError):
                await asyncio.wait_for(self._wakeup.wait(), self.interval)
