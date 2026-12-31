import assert from 'node:assert/strict'
import test from 'node:test'
import { removeLegacyEventCache } from './legacyEventCache.js'

test('只删除旧的事件缓存，保留登录信息和界面设置', () => {
  const storage = { 'agent-im-stream-v3:a': '1', 'agent-im-auth': 'x', removeItem(key) { delete this[key] } }
  const deleted = []
  removeLegacyEventCache({ database: { deleteDatabase: name => deleted.push(name) }, storage })
  assert.deepEqual(deleted, ['agent-im-events-v3'])
  assert.deepEqual(Object.keys(storage), ['agent-im-auth', 'removeItem'])
})

test('浏览器禁用存储时不影响启动', () => {
  removeLegacyEventCache({ database: { deleteDatabase() { throw new Error('denied') } }, storage: {} })
})
