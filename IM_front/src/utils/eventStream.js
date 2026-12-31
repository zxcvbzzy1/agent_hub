import { EventSource } from 'eventsource'
import { streamEventNames } from './runtimeEvents.js'

const FIRST_RETRY = 1000
const LONGEST_RETRY = 30000
const CLOSED = 2
// 重新连接也不会成功的状态码。
const FATAL = new Set([400, 401, 403, 404, 410])

/**
 * 用带 Bearer 的请求读取事件流。普通断线由 eventsource 库重连；服务端返回错误时，
 * 库会停止重连，由这里从最后收到的位置继续。
 *
 * handlers：
 * - onReset()：之前收到的内容作废，随后会重发历史
 * - onReady()：历史已经发完，之后是实时事件
 * - onEvent(event)：一条业务事件
 * - onStatus(status, code)：connecting、connected、reconnecting、failed
 */
export class EventStream {
  constructor(url, handlers, { token = () => '', Source = EventSource, request = (...args) => fetch(...args) } = {}) {
    Object.assign(this, { url, handlers, token, Source, request })
    this.closed = false
    this.lastId = ''
    this.delay = FIRST_RETRY
    this.connect('connecting')
  }

  connect(status) {
    this.handlers.onStatus?.(status)
    const source = new this.Source(this.url, { fetch: (input, init) => this.fetch(input, init) })
    this.source = source
    source.onopen = () => {
      if (this.source !== source) return
      this.delay = FIRST_RETRY
      this.handlers.onStatus?.('connected')
    }
    source.onerror = error => { if (this.source === source) this.recover(source, error.code) }
    for (const name of ['stream.reset', 'stream.ready', 'stream.checkpoint', ...streamEventNames]) {
      source.addEventListener(name, frame => { if (this.source === source) this.receive(name, frame) })
    }
  }

  fetch(input, init) {
    const headers = { ...init.headers, Authorization: `Bearer ${this.token()}` }
    if (this.lastId) headers['Last-Event-ID'] = this.lastId
    return this.request(input, { ...init, headers })
  }

  receive(name, frame) {
    if (name === 'stream.reset') {
      this.lastId = ''
      this.handlers.onReset?.()
      return
    }
    if (name !== 'stream.ready' && name !== 'stream.checkpoint') this.handlers.onEvent?.(JSON.parse(frame.data))
    // 处理完才更新位置，处理出错时重连会再收到这一条。
    if (frame.lastEventId) this.lastId = frame.lastEventId
    if (name === 'stream.ready') this.handlers.onReady?.()
  }

  recover(source, code) {
    if (source.readyState !== CLOSED) {
      this.handlers.onStatus?.('reconnecting')
      return
    }
    source.close()
    if (FATAL.has(code)) {
      this.close()
      this.handlers.onStatus?.('failed', code)
      return
    }
    this.handlers.onStatus?.('reconnecting')
    this.timer = setTimeout(() => this.connect('reconnecting'), this.delay)
    this.delay = Math.min(this.delay * 2, LONGEST_RETRY)
  }

  close() {
    this.closed = true
    clearTimeout(this.timer)
    this.source?.close()
    this.source = null
  }
}
