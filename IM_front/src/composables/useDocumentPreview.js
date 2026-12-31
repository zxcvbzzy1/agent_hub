import { computed, ref, watch } from 'vue'
import { knowledgeApi } from '@/api/knowledge'

const PAGE_SIZE = 20
const LEAD = 3 // 从引用打开时，先多显示前面几段

/** 按段读取一份资料。target 是 { baseId, documentId, chunk }，没有打开时为 null。 */
export function useDocumentPreview(target) {
  const document = ref(null)
  const chunks = ref([])
  const loading = ref(false)
  const failure = ref('')
  let revision = 0
  const first = computed(() => chunks.value[0]?.position ?? 0)
  const last = computed(() => chunks.value.at(-1)?.position ?? -1)

  async function read(start, limit, place) {
    const current = revision
    const { baseId, documentId } = target.value
    loading.value = true
    try {
      const { item } = await knowledgeApi.chunks(baseId, documentId, start, limit)
      if (current !== revision) return
      document.value = item.document
      chunks.value = place(item.chunks)
      failure.value = ''
    } catch (error) {
      if (current === revision) failure.value = error.response?.status === 404 ? '资料已删除' : error.response?.data?.detail || '读取失败，请重试'
    } finally { if (current === revision) loading.value = false }
  }
  function open() {
    revision++
    document.value = null
    chunks.value = []
    failure.value = ''
    loading.value = false
    if (target.value) return read(Math.max(0, target.value.chunk - LEAD), PAGE_SIZE, items => items)
  }
  watch(target, open, { immediate: true })
  return {
    document, chunks, loading, failure, reload: open,
    hasEarlier: computed(() => first.value > 0),
    hasLater: computed(() => Boolean(document.value) && last.value + 1 < document.value.chunk_count),
    loadEarlier() {
      const start = Math.max(0, first.value - PAGE_SIZE)
      return read(start, first.value - start, items => [...items, ...chunks.value])
    },
    loadLater: () => read(last.value + 1, PAGE_SIZE, items => [...chunks.value, ...items]),
  }
}
