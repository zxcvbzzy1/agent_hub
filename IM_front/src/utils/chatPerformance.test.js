import test from 'node:test'
import assert from 'node:assert/strict'
import { MarkdownRenderService } from '../services/markdownRenderService.js'
import { ChatPageState } from './chatPageState.js'
import { parseMarkdown } from './markdownRenderer.js'
import { captureTimelineAnchor, resolveTimelineAnchor } from './timelineSizing.js'

const tick = () => new Promise(resolve => setTimeout(resolve, 5))
function fixture(options = {}) {
  const workers = []
  const service = new MarkdownRenderService({
    createWorker() {
      const worker = { sent: [], terminated: false,
        postMessage(data) { this.sent.push(data) },
        terminate() { this.terminated = true },
        reply(html) { this.onmessage({ data: { id: this.sent.at(-1).id, html } }) },
      }
      workers.push(worker)
      return worker
    },
    sanitize: html => html.replace(/<script>.*?<\/script>/g, ''),
    ...options,
  })
  const subscribe = (text, priority = 0) => {
    const result = { html: null, error: null }
    const subscription = service.request(text, { priority,
      resolve: html => { result.html = html }, reject: error => { result.error = error } })
    return { ...subscription, result }
  }
  return { service, workers, subscribe }
}

test('identical content shares one Worker job and caches only sanitized output', async t => {
  const { service, workers, subscribe } = fixture()
  t.after(() => service.dispose())
  const first = subscribe('same'), second = subscribe('same')
  await tick()
  assert.equal(workers[0].sent.length, 1)
  first.cancel()
  workers[0].reply('<p>safe</p><script>bad()</script>')
  assert.equal(first.result.html, null)
  assert.equal(second.result.html, '<p>safe</p>')
  assert.equal(subscribe('same').result.html, '<p>safe</p>')
  assert.equal(workers[0].sent.length, 1)
})

test('visible content precedes overscan and priority can change while queued', async t => {
  const { service, workers, subscribe } = fixture()
  t.after(() => service.dispose())
  subscribe('background', 1)
  const next = subscribe('next', 1)
  subscribe('visible', 0)
  await tick()
  assert.equal(workers[0].sent[0].text, 'visible')
  next.setPriority(0)
  workers[0].reply('visible')
  await tick()
  assert.equal(workers[0].sent[1].text, 'next')
})

test('unmounting an old uncached result cannot cancel a later request for the same content', async t => {
  const { service, workers, subscribe } = fixture({ maxEntries: 0 })
  t.after(() => service.dispose())
  const old = subscribe('uncached')
  await tick()
  workers[0].reply('first')
  const next = subscribe('uncached')
  old.cancel()
  await tick()
  workers[0].reply('second')
  assert.equal(next.result.html, 'second')
})

test('canceling active content terminates work and stale Worker responses are ignored', async t => {
  const { service, workers, subscribe } = fixture()
  t.after(() => service.dispose())
  const old = subscribe('old')
  await tick()
  old.cancel()
  const latest = subscribe('new')
  await tick()
  assert.equal(workers[0].terminated, true)
  workers[0].reply('stale')
  assert.equal(latest.result.html, null)
  workers[1].reply('current')
  assert.equal(latest.result.html, 'current')
})

test('LRU bounds both entry count and UTF-16 text/output bytes; oversized results remain usable', async t => {
  const { service, workers, subscribe } = fixture({ maxEntries: 2, maxBytes: 20 })
  t.after(() => service.dispose())
  for (const text of ['a', 'b']) {
    subscribe(text); await tick(); workers[0].reply(text)
  }
  subscribe('a') // Touch a: b must be evicted first.
  subscribe('c'); await tick(); workers[0].reply('c')
  assert.deepEqual([...service.cache.keys()], ['a', 'c'])
  const large = subscribe('large')
  await tick(); workers[0].reply('x'.repeat(30))
  assert.equal(large.result.html.length, 30)
  assert.equal(service.cache.has('large'), false)
  assert.ok(service.bytes <= 20)
  service.maxBytes = 8
  subscribe('dd'); await tick(); workers[0].reply('dd')
  assert.deepEqual([...service.cache.keys()], ['dd'])
})

test('Worker startup, runtime and rendering failures retain retryability without synchronous rendering', async t => {
  const { service, workers, subscribe } = fixture()
  t.after(() => service.dispose())
  const failed = subscribe('bad'), queued = subscribe('queued')
  await tick()
  workers[0].onerror({ message: 'crashed' })
  assert.match(failed.result.error.message, /crashed/)
  assert.match(queued.result.error.message, /crashed/)
  const retry = subscribe('bad')
  await tick()
  workers[1].reply('recovered')
  assert.equal(retry.result.html, 'recovered')
  service.reset()
  const renderError = subscribe('invalid')
  await tick()
  workers[2].onmessage({ data: { id: workers[2].sent[0].id, error: 'parse failed' } })
  assert.match(renderError.result.error.message, /parse failed/)
  const unavailable = fixture({ createWorker() { throw new Error('unavailable') } })
  t.after(() => unavailable.service.dispose())
  const result = unavailable.subscribe('text')
  await tick()
  assert.match(result.result.error.message, /unavailable/)
})

test('conversation reset isolates pending results and disposal clears the cache', async () => {
  const { service, workers, subscribe } = fixture()
  const previous = subscribe('before')
  await tick()
  service.reset()
  assert.match(previous.result.error.message, /Conversation changed/)
  const current = subscribe('after')
  await tick()
  workers[0].reply('late')
  assert.equal(current.result.html, null)
  workers[1].reply('fresh')
  service.dispose()
  assert.equal(service.cache.size, 0)
  assert.equal(workers[1].terminated, true)
})

test('Worker timeout terminates expensive work and permits retry', async t => {
  const { service, workers, subscribe } = fixture({ timeoutMs: 10 })
  t.after(() => service.dispose())
  const result = subscribe('slow')
  await new Promise(resolve => setTimeout(resolve, 25))
  assert.match(result.result.error.message, /timed out/)
  assert.equal(workers[0].terminated, true)
})

test('recycled widgets restore drafts, files and expanded state without leaking between scopes', () => {
  const registry = new ChatPageState()
  const defaults = () => ({ text: '', files: [], opened: new Set() })
  const initial = registry.get('conversation-a', 'message', 'part:0', defaults)
  initial.text = 'unsaved'
  initial.files.push({ name: 'attachment' })
  initial.opened.add('event')
  assert.equal(registry.get('conversation-a', 'message', 'part:0', defaults), initial)
  assert.equal(registry.get('conversation-b', 'message', 'part:0', defaults).text, '')
  assert.equal(registry.get('conversation-a', 'message', 'part:1', defaults).text, '')
  registry.clear()
  assert.equal(registry.get('conversation-a', 'message', 'part:0', defaults).text, '')
})

test('keyed anchors preserve initial padding, partially visible rows and changed prefix heights', () => {
  const items = [{ key: 'a', start: 104, end: 500 }, { key: 'b', start: 500, end: 900 }]
  const atTop = captureTimelineAnchor(items, 0)
  assert.deepEqual(atTop, { key: 'a', within: -104 })
  assert.equal(resolveTimelineAnchor(atTop, [{ key: 'older', start: 104, end: 400 },
    { key: 'a', start: 400, end: 796 }]), 296)
  const partial = captureTimelineAnchor(items, 550)
  assert.deepEqual(partial, { key: 'b', within: 50 })
  assert.equal(resolveTimelineAnchor(partial, [{ key: 'b', start: 700, end: 1100 }]), 750)
  assert.equal(resolveTimelineAnchor(partial, []), null)
  assert.equal(captureTimelineAnchor([], 0), null)
})

test('DOM-free renderer preserves explicit/automatic highlighting, links and escaped raw HTML', () => {
  const html = parseMarkdown('## Heading\n\n[link](https://example.test)\n\n```python\ndef f():\n    return 1\n```\n\n```\nfunction f() { return 1; }\n```\n\n<script>alert(1)</script>')
  assert.match(html, /<h2>Heading<\/h2>/)
  assert.match(html, /target="_blank" rel="noopener noreferrer"/)
  assert.match(html, /hljs-keyword/)
  assert.equal((html.match(/<pre class="hljs">/g) || []).length, 2)
  assert.ok(!html.includes('<script>'))
  assert.match(html, /&lt;script&gt;/)
})
