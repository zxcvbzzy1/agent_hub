import { inject, onUnmounted, provide, reactive, watch } from 'vue'
import { MarkdownRenderService } from '../services/markdownRenderService.js'
import { sanitizeMarkdown } from '../utils/markdownSafety.js'
import { ChatPageState } from '../utils/chatPageState.js'

export const CHAT_PAGE = Symbol('chat-page')
export const CHAT_ROW = Symbol('chat-row')

export function createMarkdownService() {
  return new MarkdownRenderService({
    createWorker: () => new Worker(new URL('../workers/markdown.worker.js', import.meta.url), { type: 'module' }),
    sanitize: sanitizeMarkdown,
  })
}

// A page owns UI state, rendering work, and deployment leases, rather than the
// short-lived components created by a virtual list. Nothing is persisted.
export function useChatPage(scope, api) {
  const states = new ChatPageState(reactive)
  const pins = reactive(new Map())
  const deployments = new Map()
  let inventory = null
  let disposed = false
  const renderer = createMarkdownService()
  const page = {
    renderer, pins,
    state(scopeKey, rowKey, widgetKey, factory) {
      return states.get(scopeKey, rowKey, widgetKey, factory)
    },
    pin(scopeKey, rowKey, token, active) {
      const key = JSON.stringify([scopeKey, rowKey])
      if (active) {
        if (!pins.has(key)) pins.set(key, new Set())
        pins.get(key).add(token)
      } else {
        pins.get(key)?.delete(token)
        if (!pins.get(key)?.size) pins.delete(key)
      }
    },
    pinned(scopeKey) {
      return [...pins.keys()].map(key => JSON.parse(key)).filter(([value]) => value === scopeKey).map(([, key]) => key)
    },
    deployment(id, initial) {
      const key = JSON.stringify([scope.value, id])
      if (deployments.has(key)) {
        const lease = deployments.get(key)
        for (const field of ['status', 'url', 'port']) {
          if (lease.source[field] !== initial[field]) lease.state[field] = initial[field]
        }
        lease.source = { ...initial }
        return lease.state
      }
      const state = reactive({ ...initial })
      deployments.set(key, { id, scopeKey: scope.value, state, source: { ...initial } })
      if (state.status === 'running') {
        // Multiple cards discovered in the same update share reconciliation.
        if (!inventory) {
          inventory = api.listDeployments()
          inventory.finally(() => { inventory = null }).catch(() => {})
        }
        inventory.then(response => {
          if (disposed || state.status !== 'running') return
          const live = response?.items?.find(item => item.deployment_id === id)
          state.status = live?.status === 'running' ? 'running' : 'stopped'
          if (live?.url) state.url = live.url
          if (live?.port) state.port = live.port
        }).catch(() => {})
      }
      return state
    },
    syncDeployments(items) {
      for (const entry of items) {
        const artifacts = entry.kind === 'message'
          ? (entry.message.content_parts || []).map(part => part.metadata?.artifact || part)
          : entry.kind === 'artifact' ? [entry.artifact] : []
        for (const artifact of artifacts) {
          if (artifact?.type === 'deploy' && artifact.deployment_id) {
            page.deployment(artifact.deployment_id, {
              status: artifact.status || 'stopped', url: artifact.url || '', port: artifact.port || '',
            })
          }
        }
      }
    },
  }
  const timer = setInterval(() => {
    for (const lease of deployments.values()) {
      if (lease.scopeKey === scope.value && lease.state.status === 'running') {
        api.touchDeployment(lease.id).catch(() => {})
      }
    }
  }, 60000)
  watch(scope, () => renderer.reset(), { flush: 'sync' })
  provide(CHAT_PAGE, page)
  onUnmounted(() => {
    disposed = true
    clearInterval(timer)
    renderer.dispose()
    states.clear()
    pins.clear()
    deployments.clear()
  })
  return page
}

export function useChatItemState(key, factory) {
  const row = inject(CHAT_ROW, null)
  return {
    state: row ? row.page.state(row.scopeKey, row.key, key, factory) : reactive(factory()),
    retained: Boolean(row),
  }
}

export function useTimelineActivity(source) {
  const row = inject(CHAT_ROW, null)
  if (!row) return
  const token = Symbol('active-widget')
  watch(source, active => row.page.pin(row.scopeKey, row.key, token, Boolean(active)), { immediate: true, flush: 'sync' })
  onUnmounted(() => row.page.pin(row.scopeKey, row.key, token, false))
}
