// No Vue or DOM dependencies: the browser adapter supplies Worker and sanitizer.
export class MarkdownRenderService {
  constructor({ createWorker, sanitize, maxEntries = 128, maxBytes = 16 * 1024 * 1024,
    timeoutMs = 30000 }) {
    Object.assign(this, { createWorker, sanitize, maxEntries, maxBytes, timeoutMs })
    this.cache = new Map()
    this.pending = new Map()
    this.bytes = 0
    this.serial = 0
    this.worker = null
    this.active = null
    this.disposed = false
  }

  request(text, { priority = 0, resolve, reject }) {
    text = String(text ?? '')
    if (this.disposed) {
      reject(new Error('Renderer disposed'))
      return { cancel() {}, setPriority() {} }
    }
    const cached = this.cache.get(text)
    if (cached) {
      this.cache.delete(text)
      this.cache.set(text, cached)
      resolve(cached.html)
      return { cancel() {}, setPriority() {} }
    }
    let job = this.pending.get(text)
    if (!job) {
      job = { id: ++this.serial, text, subscribers: new Set() }
      this.pending.set(text, job)
    }
    const subscriber = { priority, resolve, reject }
    job.subscribers.add(subscriber)
    // Allow all subscriptions in the current Vue update to establish priority.
    queueMicrotask(() => this.pump())
    return {
      setPriority: value => { subscriber.priority = value },
      cancel: () => {
        job.subscribers.delete(subscriber)
        if (!job.subscribers.size && this.pending.get(text) === job) {
          this.pending.delete(text)
          if (this.active === job) {
            this.stopWorker()
            this.active = null
            queueMicrotask(() => this.pump())
          }
        }
      },
    }
  }

  pump() {
    if (this.disposed || this.active || !this.pending.size) return
    const priority = job => Math.min(...[...job.subscribers].map(item => item.priority))
    const job = [...this.pending.values()].sort((a, b) => priority(a) - priority(b) || a.id - b.id)[0]
    this.active = job
    try {
      if (!this.worker) {
        const worker = this.worker = this.createWorker()
        worker.onmessage = ({ data }) => {
          if (this.worker !== worker || data.id !== this.active?.id) return
          if (data.error) this.finish(null, new Error(data.error))
          else {
            try { this.finish(this.sanitize(data.html)) }
            catch (error) { this.finish(null, error) }
          }
        }
        worker.onerror = event => {
          event.preventDefault?.()
          if (this.worker !== worker) return
          this.stopWorker()
          this.failPending(new Error(event.message || 'Markdown Worker failed'))
        }
        worker.onmessageerror = () => {
          if (this.worker !== worker) return
          this.stopWorker()
          this.failPending(new Error('Invalid Markdown Worker response'))
        }
      }
      this.timer = setTimeout(() => {
        this.stopWorker()
        this.finish(null, new Error('Markdown rendering timed out'))
      }, this.timeoutMs)
      this.worker.postMessage({ id: job.id, text: job.text })
    } catch (error) {
      this.stopWorker()
      this.failPending(error)
    }
  }

  finish(html, error) {
    clearTimeout(this.timer)
    const job = this.active
    if (!job) return
    this.pending.delete(job.text)
    this.active = null
    if (!error) this.remember(job.text, html)
    for (const subscriber of job.subscribers) {
      if (error) subscriber.reject(error)
      else subscriber.resolve(html)
    }
    // Sanitization and HTML commits for separate messages must not form one
    // unbounded microtask chain before the browser can paint.
    setTimeout(() => this.pump(), 0)
  }

  remember(text, html) {
    const size = 2 * (text.length + html.length)
    if (size > this.maxBytes || this.maxEntries < 1) return
    const previous = this.cache.get(text)
    if (previous) { this.bytes -= previous.size; this.cache.delete(text) }
    this.cache.set(text, { html, size })
    this.bytes += size
    while (this.cache.size > this.maxEntries || this.bytes > this.maxBytes) {
      const [key, item] = this.cache.entries().next().value
      this.cache.delete(key)
      this.bytes -= item.size
    }
  }

  stopWorker() {
    clearTimeout(this.timer)
    this.worker?.terminate()
    this.worker = null
  }

  failPending(error) {
    const jobs = [...this.pending.values()]
    this.pending.clear()
    this.active = null
    for (const job of jobs) for (const subscriber of job.subscribers) subscriber.reject(error)
  }

  reset() {
    this.stopWorker()
    this.failPending(new Error('Conversation changed'))
  }

  dispose() {
    this.disposed = true
    this.reset()
    this.cache.clear()
    this.bytes = 0
  }
}
