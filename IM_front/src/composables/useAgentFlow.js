import { onUnmounted, ref, shallowRef, watch } from 'vue'
import { API_BASE_URL } from '@/api/http'
import { runApi } from '@/api/im'
import { buildAgentFlow } from '@/utils/agentFlow'
import { EventStream } from '@/utils/eventStream'
import { isRunClosed } from '@/utils/runtimeEvents'
import { sessionToken } from '@/utils/session'

const FLUSH_INTERVAL = 100

/** 读取一个智能体在一次任务里的流程。任务进行中时持续更新，结束后自动断开。 */
export function useAgentFlow(runId, agentId, active) {
  const rows = shallowRef([])
  const status = ref('connecting')
  const loading = ref(true)
  let events = new Map()
  let stream = null
  let timer = null

  // 模型输出的事件很多，合并后再更新界面。
  function flush() {
    timer = null
    rows.value = buildAgentFlow(events.values())
  }
  function schedule() { timer ??= setTimeout(flush, FLUSH_INTERVAL) }
  function close() {
    stream?.close()
    stream = null
  }
  function open() {
    close()
    events = new Map()
    rows.value = []
    loading.value = true
    if (!runId() || !agentId()) return
    let closing = false
    const url = new URL(API_BASE_URL + runApi.eventsPath(runId(), agentId()), window.location.href)
    stream = new EventStream(url.toString(), {
      onReset() { events = new Map(); schedule() },
      onEvent(event) {
        events.set(event.event_id, event)
        schedule()
        if (isRunClosed(event)) {
          closing = true
          if (!loading.value) close()
        }
      },
      onReady() {
        loading.value = false
        if (closing || !active()) close()
      },
      onStatus(value) {
        status.value = value
        if (value === 'failed') loading.value = false
      },
    }, { token: sessionToken })
  }

  watch([runId, agentId], open, { immediate: true })
  onUnmounted(() => { close(); clearTimeout(timer) })
  return { rows, status, loading, reload: open }
}
