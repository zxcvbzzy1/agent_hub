import { reactive, ref, shallowRef, watch } from 'vue'
import { trainingApi } from '@/api/im'
import { saveBlob } from '@/utils/download'
import { exportFilename, exportRequest } from '@/utils/trainingExport'

// 要导出的内容：{ runId } 或 { conversationId }，加上弹窗里显示的 title。为空时弹窗关闭。
// 轨迹弹窗和对话菜单都可以打开。
export const exportTarget = shallowRef(null)

export function useTrainingExport() {
  const options = reactive({ format: 'openai_sft', includeFailed: false, includeReasoning: false })
  const preview = ref(null)
  const loading = ref(false)
  const failed = ref(false)
  const downloading = ref(false)
  let latest = 0 // 只使用最后一次请求的结果

  async function refresh() {
    const current = ++latest
    preview.value = null
    failed.value = false
    loading.value = Boolean(exportTarget.value)
    if (!exportTarget.value) return
    try {
      const { item } = await trainingApi.preview(exportRequest(exportTarget.value, options))
      if (current === latest) preview.value = item
    } catch {
      if (current === latest) failed.value = true
    } finally {
      if (current === latest) loading.value = false
    }
  }
  watch([exportTarget, options], refresh)

  /** 导出成功后关闭弹窗，失败时保留选择。 */
  async function download() {
    downloading.value = true
    try {
      saveBlob(await trainingApi.download(exportRequest(exportTarget.value, options)), exportFilename(options))
      exportTarget.value = null
    } catch { /* 请求层已经提示错误。 */ } finally { downloading.value = false }
  }
  return { options, preview, loading, failed, downloading, refresh, download }
}
