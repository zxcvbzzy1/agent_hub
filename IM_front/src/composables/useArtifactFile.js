import { computed, toRefs } from 'vue'
import { message } from 'ant-design-vue'
import { runApi } from '@/api/im'
import { artifactPath } from '@/utils/artifacts'

/** 产物对应的原文件：应用修改、写回、查看历史和回退。state 由页面保存，滚出屏幕后不丢失。 */
export function useArtifactFile(props, state) {
  const { applyState, appliedVersion, saving, historyOpen, historyLoading, historyItems, docContent, docMode } = toRefs(state)
  const path = computed(() => artifactPath(props.artifact))
  const editId = computed(() => props.artifact.metadata?.edit_id || '')
  const linked = computed(() => Boolean(path.value && props.runId))
  const versionLabel = result => result?.version ? `（v${result.version}）` : ''

  async function apply() {
    if (applyState.value === 'applying') return
    applyState.value = 'applying'
    try {
      const { item } = await runApi.applyEdit(props.runId, editId.value)
      applyState.value = 'applied'
      appliedVersion.value = item.version || 0
      message.success(`已写入原文件${versionLabel(item)}`)
    } catch { applyState.value = 'idle' /* 文件已被改过或修改已过期时，可以让智能体重新生成。 */ }
  }

  async function save() {
    if (saving.value) return
    saving.value = true
    try {
      const { item } = await runApi.saveFile(props.runId, {
        file_path: path.value, content: docContent.value, base_sha: state.baseSha ?? props.artifact.metadata?.base_sha ?? '',
      })
      state.baseSha = item.applied_sha
      docMode.value = 'preview'
      message.success(`已写回原文件${versionLabel(item)}`)
    } catch { /* 请求层已经提示错误，修改的内容仍然保留。 */ } finally { saving.value = false }
  }

  async function openHistory() {
    historyOpen.value = true
    historyLoading.value = true
    try {
      const { item } = await runApi.fileHistory(props.runId, path.value)
      historyItems.value = [...item.versions].reverse()
    } catch { historyItems.value = [] } finally { historyLoading.value = false }
  }

  async function revert(version) {
    try {
      const { item } = await runApi.revertFile(props.runId, { file_path: path.value, version })
      state.baseSha = item.applied_sha
      if (typeof item.content === 'string') docContent.value = item.content
      message.success(`已回退到 v${version}${versionLabel(item)}`)
      await openHistory()
    } catch { /* 请求层已经提示错误。 */ }
  }

  return { path, linked, canApply: computed(() => linked.value && Boolean(editId.value)), apply, save, openHistory, revert }
}
