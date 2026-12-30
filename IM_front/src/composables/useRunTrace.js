import { computed, onUnmounted, ref, shallowRef, watch } from 'vue'
import { API_BASE_URL } from '@/api/http'
import { runApi } from '@/api/im'
import { EventStream } from '@/utils/eventStream'
import { isRunClosed } from '@/utils/runtimeEvents'
import { buildRunTrace, settleTrace } from '@/utils/runTrace'
import { sessionToken } from '@/utils/session'

const FLUSH_INTERVAL = 100
const CLOCK_INTERVAL = 1000

/** 读取一次任务里所有智能体的轨迹。任务进行中时持续更新，结束后自动断开。 */
export function useRunTrace(runId, leadId, active) {
  const built = shallowRef(buildRunTrace([]))
  const now = ref(Date.now() / 1000)
  const status = ref('connecting')
  const loading = ref(true)
  let events = new Map()
  let stream = null
  let timer = null
  const clock = setInterval(() => { if (active() && !built.value.closed) now.value = Date.now() / 1000 }, CLOCK_INTERVAL)

  // 模型输出的事件很多，合并后再更新界面。
  function flush() {
    timer = null
    built.value = buildRunTrace(events.values(), leadId())
  }
  function schedule() { timer ??= setTimeout(flush, FLUSH_INTERVAL) }
  function close() {
    stream?.close()
    stream = null
  }
  function open() {
    close()
    events = new Map()
    loading.value = true
    let closing = false
    const url = new URL(API_BASE_URL + runApi.eventsPath(runId()), window.location.href)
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
        clearTimeout(timer)
        flush()
        loading.value = false
        if (closing || !active()) close()
      },
      onStatus(value) {
        status.value = value
        if (value === 'failed') loading.value = false
      },
    }, { token: sessionToken })
  }

  watch(runId, open, { immediate: true })
  onUnmounted(() => { close(); clearTimeout(timer); clearInterval(clock) })
  // 任务已经结束但缺少结束事件时，不再按当前时间延长。
  const trace = computed(() => settleTrace(built.value, active() ? now.value : 0))
  return { trace, status, loading, reload: open }
}
