import { computed, ref, watch } from 'vue'
import { agentApi } from '@/api/agents'
import { layoutChoices, sameLayout } from '@/utils/contextLayout'

/** 一个智能体的上下文来源顺序和开关。修改先放在 items 里，保存后从下一次任务开始生效。 */
export function useContextLayout(agentId) {
  const saved = ref([])
  const items = ref([])
  const customized = ref(false)
  const loading = ref(false)
  const saving = ref(false)
  const failed = ref(false)
  const changed = computed(() => !sameLayout(saved.value, items.value))
  let revision = 0

  function show(item) {
    saved.value = item.items
    items.value = item.items.map(source => ({ ...source }))
    customized.value = item.customized
  }
  async function load() {
    const request = ++revision
    failed.value = false
    show({ items: [], customized: false })
    loading.value = Boolean(agentId())
    if (!agentId()) return
    try {
      const { item } = await agentApi.contextLayout(agentId())
      if (request === revision) show(item)
    } catch {
      if (request === revision) failed.value = true
    } finally {
      if (request === revision) loading.value = false
    }
  }
  async function submit(request) {
    const current = revision
    saving.value = true
    try {
      const { item } = await request
      if (current === revision) show(item)
      return true
    } catch { return false /* 请求层已经提示错误，保留未保存的修改。 */ } finally { saving.value = false }
  }
  const save = () => submit(agentApi.saveContextLayout(agentId(), layoutChoices(items.value)))
  const reset = () => submit(agentApi.resetContextLayout(agentId()))
  watch(agentId, load, { immediate: true })
  return { saved, items, customized, loading, saving, failed, changed, load, save, reset }
}
