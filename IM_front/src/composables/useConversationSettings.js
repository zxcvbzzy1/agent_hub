import { computed, onUnmounted, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { conversationApi } from '@/api/im'
import { useConversationStore } from '@/stores/conversations'
import { collectDirectoryDrop, workspaceForm, workspaceManifest } from '@/utils/workspaceImport'

/** 会话的执行方式、审批设置、记忆和工作目录。还没有创建的会话先保存在本地。 */
export function useConversationSettings(chat, ensureConversation) {
  const saving = ref(false)
  const save = changes => submit(() => chat.updateSettings(changes))
  const saveAccess = changes => submit(() => chat.updateAccess(changes))
  async function submit(work) {
    if (saving.value) return false
    saving.value = true
    try {
      await work()
      return true
    } catch { return false /* 请求层已经提示错误。 */ } finally { saving.value = false }
  }
  async function saveWorkspacePath(value) {
    if (await save({ workspace_path: value.trim() })) message.success('工作目录已更新，后续任务使用这个目录')
  }

  const workspacePath = computed(() => chat.settings.workspace?.path || '')
  const importing = ref(false)
  const progress = ref(0)
  let task = null
  watch(() => chat.scopeKey, () => { if (!task?.creating) task?.controller.abort() }, { flush: 'sync' })
  onUnmounted(() => task?.controller.abort())

  // collect 要在拖放事件里同步开始，否则浏览器会清空拖放内容。
  async function runImport(collect) {
    if (importing.value) return
    const { signal } = (task = { controller: new AbortController(), creating: false }).controller
    importing.value = true
    progress.value = 0
    try {
      const files = await collect(signal)
      // 选好目录后才创建新会话，取消选择不会留下空会话。
      task.creating = true
      const conversationId = await ensureConversation()
      task.creating = false
      const { item } = await conversationApi.importWorkspace(conversationId, workspaceForm(files), {
        signal, onUploadProgress: event => { progress.value = Math.round(event.loaded * 100 / (event.total || 1)) },
      })
      useConversationStore().apply(item)
      message.success('目录已导入，后续任务使用这个目录')
    } catch (error) {
      if (!signal.aborted && !error.response) message.error(error.message || '目录导入失败')
    } finally { importing.value = false; task = null }
  }

  return {
    saving, save, saveAccess, saveWorkspacePath, workspacePath, importing, progress,
    importDrop: transfer => runImport(signal => collectDirectoryDrop(transfer.items, undefined, signal)),
    importFiles: list => {
      const files = Array.from(list).map(file => ({ file, path: file.webkitRelativePath || file.name }))
      return runImport(async () => ({ files, ...workspaceManifest(files) }))
    },
    cancelImport: () => task?.controller.abort(),
  }
}
