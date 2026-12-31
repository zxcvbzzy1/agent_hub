import { computed, toRefs } from 'vue'
import { message } from 'ant-design-vue'
import { runApi } from '@/api/im'
import { artifactPath } from '@/utils/artifacts'

/** 产物对应的原文件：应用修改、写回。state 由页面保存，滚出屏幕后不丢失。 */
export function useArtifactFile(props, state) {
  const { applyState, saving, docContent, docMode } = toRefs(state)
  const path = computed(() => artifactPath(props.artifact))
  const editId = computed(() => props.artifact.metadata?.edit_id || '')
  const linked = computed(() => Boolean(path.value && props.runId))

  async function apply() {
    if (applyState.value === 'applying') return
    applyState.value = 'applying'
    try {
      await runApi.applyEdit(props.runId, editId.value)
      applyState.value = 'applied'
      message.success('已写入原文件')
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
      message.success('已写回原文件')
    } catch { /* 请求层已经提示错误，修改的内容仍然保留。 */ } finally { saving.value = false }
  }

  return { path, linked, canApply: computed(() => linked.value && Boolean(editId.value)), apply, save }
}
