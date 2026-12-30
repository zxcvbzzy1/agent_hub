import { onUnmounted, reactive, ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { knowledgeApi } from '@/api/knowledge'
import { useKnowledgeStore } from '@/stores/knowledge'
import { fileProblem, isProcessing, nextPollDelay } from '@/utils/knowledge'
import { createUUID } from '@/utils/uuid'

const FIRST_DELAY = 1000
const PARALLEL_UPLOADS = 2

/** 一个知识库里的资料。有资料在处理时定时查询，全部处理完就停下。 */
export function useKnowledgeDocuments(baseId) {
  const knowledge = useKnowledgeStore()
  const documents = ref([])
  const loading = ref(false)
  let timer = null
  let delay = FIRST_DELAY
  let snapshot = ''
  let revision = 0

  async function load(silent = false) {
    clearTimeout(timer)
    const id = baseId.value
    if (!id) return
    const current = ++revision
    const response = await knowledgeApi.documents(id, { silent }).catch(() => null) // 请求层已经提示错误。
    if (current !== revision) return
    loading.value = false
    if (response) documents.value = response.items
    const state = documents.value.map(item => `${item.document_id}:${item.status}`).join()
    delay = state === snapshot ? nextPollDelay(delay) : FIRST_DELAY
    if (state !== snapshot) knowledge.fetch().catch(() => {})
    snapshot = state
    if (documents.value.some(isProcessing)) timer = setTimeout(() => load(true), delay)
  }
  function reset() {
    revision++
    clearTimeout(timer)
    documents.value = []
    snapshot = ''
    loading.value = Boolean(baseId.value)
    load()
  }
  watch(baseId, reset, { immediate: true })
  onUnmounted(() => { revision++; clearTimeout(timer) })

  async function run(work, done) {
    try {
      await work()
      if (done) message.success(done)
      await load()
    } catch { /* 请求层已经提示错误。 */ }
  }
  return {
    documents, loading, load,
    ...useKnowledgeUploads(baseId, load),
    remove: item => run(() => knowledgeApi.removeDocument(item.base_id, item.document_id), '资料已删除'),
    retry: item => run(() => knowledgeApi.retry(item.base_id, item.document_id)),
    download: item => knowledgeApi.download(item.base_id, item).catch(() => {}),
  }
}

const existsNote = (name, saved) => name === saved ? `“${name}”已存在` : `“${name}”没有重复添加，内容和已有的“${saved}”相同`

/** 上传队列。没有传完或失败的文件留在列表里，切换知识库不影响正在上传的文件。 */
function useKnowledgeUploads(baseId, uploaded) {
  const uploads = ref([])
  let running = 0
  const discard = item => {
    item.controller.abort()
    uploads.value = uploads.value.filter(entry => entry.key !== item.key)
  }
  async function send(item) {
    item.state = 'uploading'
    try {
      const { item: saved } = await knowledgeApi.upload(item.baseId, item.file, {
        signal: item.controller.signal,
        onUploadProgress: event => { item.progress = Math.round(event.loaded * 100 / (event.total || item.file.size)) },
      })
      discard(item)
      if (saved.existed) message.info(existsNote(item.file.name, saved.name))
      if (item.baseId === baseId.value) await uploaded()
    } catch (error) {
      item.state = 'failed'
      item.error = error.response?.data?.detail || '上传失败，请检查网络后重试'
    }
  }
  function next() {
    const item = running < PARALLEL_UPLOADS && uploads.value.find(entry => entry.state === 'queued')
    if (!item) return
    running++
    send(item).finally(() => { running--; next() })
    next()
  }
  onUnmounted(() => uploads.value.forEach(item => item.controller.abort()))
  return {
    uploads, discard,
    upload(files) {
      for (const file of files) {
        const error = fileProblem(file)
        uploads.value.push(reactive({
          key: createUUID(), baseId: baseId.value, file, error,
          retryable: !error, state: error ? 'failed' : 'queued', progress: 0, controller: new AbortController(),
        }))
      }
      next()
    },
    retryUpload(item) {
      Object.assign(item, { state: 'queued', error: '', progress: 0 })
      next()
    },
  }
}
