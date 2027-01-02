"""运行中收到的消息。编号按顺序放在列表里，内容和状态放在哈希里，每个操作都由脚本一次完成。"""
from __future__ import annotations

import json

from infra.runtime.control import RedisExecutionControl, encode, lua_is_active

# 运行还没有占用时返回空；已经结束、失去权限或正在取消时不再接收。
_ACCEPTING = """
local control = redis.call('HMGET', KEYS[3], 'status', 'cancel_requested', 'revoked')
if not control[1] then return '' end
local open = STATUS_IS_ACTIVE
  and control[2] ~= 'true' and control[3] ~= 'true'
local status = redis.call('HGET', KEYS[2], 's:' .. ARGV[1])
""".replace("STATUS_IS_ACTIVE", lua_is_active("control[1]"))
_SEND = _ACCEPTING + """
if status then return status end
if not open then return 'closed' end
redis.call('HSET', KEYS[2], 's:' .. ARGV[1], 'queued', 'm:' .. ARGV[1], ARGV[2])
redis.call('RPUSH', KEYS[1], ARGV[1])
return 'queued'
"""
_WITHDRAW = _ACCEPTING + """
if status and status ~= 'queued' then return status end
if not status and not open then return 'closed' end
redis.call('LREM', KEYS[1], 0, ARGV[1])
redis.call('HDEL', KEYS[2], 'm:' .. ARGV[1])
redis.call('HSET', KEYS[2], 's:' .. ARGV[1], 'withdrawn')
return 'withdrawn'
"""
_TAKE = """
local saved = redis.call('HGET', KEYS[2], 'batch')
if saved then
  local batch = cjson.decode(saved)
  if batch.id == ARGV[1] then return batch.items end
end
local ids = redis.call('LRANGE', KEYS[1], 0, -1)
if #ids == 0 then return {} end
local items = {}
for index, id in ipairs(ids) do
  items[index] = redis.call('HGET', KEYS[2], 'm:' .. id)
  redis.call('HSET', KEYS[2], 's:' .. id, 'delivered')
  redis.call('HDEL', KEYS[2], 'm:' .. id)
end
redis.call('DEL', KEYS[1])
redis.call('HSET', KEYS[2], 'batch', cjson.encode({id = ARGV[1], items = items}))
return items
"""


class MessageInbox(RedisExecutionControl):
    async def send_message(self, run_id, item):
        return await self._inbox(_SEND, run_id, item["message_id"], encode(item))

    async def withdraw_message(self, run_id, message_id):
        return await self._inbox(_WITHDRAW, run_id, message_id)

    async def has_messages(self, run_id):
        return bool(await self.redis.llen(self.inbox_keys(run_id)[0]))

    async def take_messages(self, run_id, batch):
        return [json.loads(raw) for raw in await self._inbox(_TAKE, run_id, batch)]

    async def _inbox(self, script, run_id, *args):
        keys = (*self.inbox_keys(run_id), self.key(f"control:v3:{run_id}"))
        return await self.redis.eval(script, len(keys), *keys, *args)
