import test from 'node:test'
import assert from 'node:assert/strict'
import { EventStream } from './eventStream.js'

class FakeSource {
  static items = []
  constructor(url, options) {
    Object.assign(this, { url, options, listeners: {}, readyState: 1, closed: false })
    FakeSource.items.push(this)
  }
  addEventListener(name, handler) { this.listeners[name] = handler }
  send(name, data, lastEventId = '') { this.listeners[name]({ data: JSON.stringify(data), lastEventId }) }
  fail(code) { this.readyState = 2; this.onerror({ code }) }
  close() { this.closed = true }
}

function open(t) {
  FakeSource.items = []
  t.mock.timers.enable({ apis: ['setTimeout'] })
  const log = []
  const requests = []
  const stream = new EventStream('/events', {
    onReset: () => log.push('reset'), onReady: () => log.push('ready'),
    onEvent: event => log.push(event.event_id), onStatus: (status, code) => log.push(code ? `${status}:${code}` : status),
  }, { token: () => 'secret', Source: FakeSource, request: async (url, init) => { requests.push(init.headers) } })
  t.after(() => stream.close())
  return { stream, log, requests, source: () => FakeSource.items.at(-1) }
}

test('请求带 Bearer，重连从最后收到的位置继续', async t => {
  const { log, requests, source } = open(t)
  await source().options.fetch('/events', { headers: { Accept: 'text/event-stream' } })
  assert.deepEqual(requests[0], { Accept: 'text/event-stream', Authorization: 'Bearer secret' })
  source().onopen()
  source().send('stream.reset', {})
  source().send('message.created', { event_id: 'a' }, 'g/1')
  source().send('stream.ready', {}, 'g/2')
  source().fail(503)
  assert.deepEqual(log, ['connecting', 'connected', 'reset', 'a', 'ready', 'reconnecting'])
  t.mock.timers.tick(1000)
  assert.equal(FakeSource.items.length, 2)
  await source().options.fetch('/events', { headers: {} })
  assert.equal(requests[1]['Last-Event-ID'], 'g/2')
})

test('连续失败时逐步延长间隔，连接成功后恢复', t => {
  const { source } = open(t)
  source().fail(503)
  t.mock.timers.tick(1000)
  source().fail(503)
  t.mock.timers.tick(1000)
  assert.equal(FakeSource.items.length, 2)
  t.mock.timers.tick(1000)
  assert.equal(FakeSource.items.length, 3)
  source().onopen()
  source().fail(503)
  t.mock.timers.tick(1000)
  assert.equal(FakeSource.items.length, 4)
})

test('没有权限时停止重连', t => {
  const { log, source } = open(t)
  source().fail(401)
  t.mock.timers.tick(60000)
  assert.equal(FakeSource.items.length, 1)
  assert.equal(log.at(-1), 'failed:401')
})

test('普通断线由库自己重连，不另外创建连接', t => {
  const { log, source } = open(t)
  source().readyState = 0
  source().onerror({})
  t.mock.timers.tick(60000)
  assert.equal(FakeSource.items.length, 1)
  assert.equal(log.at(-1), 'reconnecting')
})

test('重置后不再使用旧的位置，关闭后不再重连', async t => {
  const { stream, requests, source } = open(t)
  source().send('message.created', { event_id: 'a' }, 'g/1')
  source().send('stream.reset', {})
  await source().options.fetch('/events', { headers: {} })
  assert.equal(requests[0]['Last-Event-ID'], undefined)
  source().fail(500)
  stream.close()
  t.mock.timers.tick(60000)
  assert.equal(FakeSource.items.length, 1)
})
