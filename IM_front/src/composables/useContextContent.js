import { ref, watch } from 'vue'
import { runApi } from '@/api/im'

/** 某个智能体最近一次发给模型的内容。target 返回 { runId, agentId }，返回 null 时不读取。 */
export function useContextContent(target) {
  const content = ref(null)
  const loading = ref(false)
  const failed = ref(false)
  let revision = 0

  async function refresh() {
    const request = ++revision
    const current = target()
    failed.value = false
    loading.value = Boolean(current)
    if (!current) return
    try {
      const { item } = await runApi.contextContent(current.runId, current.agentId)
      if (request === revision) content.value = item
    } catch {
      if (request === revision) failed.value = true
    } finally {
      if (request === revision) loading.value = false
    }
  }
  watch(() => { const current = target(); return current && `${current.runId}/${current.agentId}` }, () => {
    content.value = null
    refresh()
  }, { immediate: true })
  return { content, loading, failed, refresh }
}
