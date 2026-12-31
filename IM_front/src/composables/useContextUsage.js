import { computed, ref, watch } from 'vue'
import { runApi } from '@/api/im'
import { isActive } from '@/utils/runs'
import { mergeContextUsage } from '@/utils/contextUsage'

/** 当前任务里每个智能体的上下文用量。先读接口，再用实时事件更新。 */
export function useContextUsage(chat) {
  const items = ref([])
  const loading = ref(false)
  const runId = computed(() => chat.run?.run_id || '')
  let revision = 0

  async function refresh() {
    const request = ++revision
    if (!runId.value) { items.value = []; return }
    loading.value = true
    try {
      const response = await runApi.contextUsage(runId.value)
      if (request === revision) items.value = response.items
    } catch { /* 用量只是辅助信息，读取失败时保留上一次的结果。 */ } finally {
      if (request === revision) loading.value = false
    }
  }
  watch(runId, () => { items.value = []; refresh() }, { immediate: true })
  watch(() => isActive(chat.run), active => { if (!active) refresh() })
  watch(() => chat.contextEvent, event => {
    if (event?.run_id === runId.value) items.value = mergeContextUsage(items.value, event)
  })
  return { items, loading, refresh }
}
