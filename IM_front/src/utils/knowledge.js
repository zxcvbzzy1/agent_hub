// 和 agent_flow 支持的格式、大小上限一致。上传前先检查，不用等传完才知道不行。
const suffixes = ['.pdf', '.docx', '.md', '.markdown', '.txt', '.html', '.htm', '.csv']
export const ACCEPT = suffixes.join(',')
export const MAX_FILE_BYTES = 50 * 1024 * 1024
export const FORMATS = 'PDF、Word（.docx）、Markdown、TXT、HTML、CSV'

/** 返回不能上传的原因，可以上传时返回空字符串。 */
export function fileProblem(file) {
  const name = file.name.toLowerCase()
  if (name.endsWith('.doc')) return '不支持旧版 Word（.doc），请另存为 .docx'
  if (!suffixes.some(suffix => name.endsWith(suffix))) return `不支持这种格式，可以上传 ${FORMATS}`
  if (!file.size) return '文件是空的'
  return file.size > MAX_FILE_BYTES ? '文件超过 50 MiB' : ''
}

const statuses = {
  waiting: { label: '等待处理', color: 'default' }, parsing: { label: '解析中', color: 'processing' },
  embedding: { label: '计算向量', color: 'processing' }, ready: { label: '可以使用', color: 'success' },
  failed: { label: '失败', color: 'error' },
}

export function documentStatus(document) {
  if (document.status === 'ready' && document.embedding_error) return { label: '向量未完成', color: 'warning' }
  return statuses[document.status] || { label: document.status, color: 'default' }
}

export const documentProblem = document => document.error || document.embedding_error || ''
export const isProcessing = document => ['waiting', 'parsing', 'embedding'].includes(document.status)

/** 距离上次状态变化越久，查询得越慢，最慢 15 秒一次。 */
export const nextPollDelay = delay => Math.min(delay * 1.5, 15000)

export const allKnowledge = () => ({ mode: 'all', base_ids: [] })

/** 会话的知识库范围：给界面用的说明，以及选中的知识库里还存在的那些。 */
export function describeScope(scope, bases) {
  if (scope.mode === 'off') return { label: '不使用', selected: [] }
  if (scope.mode === 'all') return { label: bases.length ? `全部（${bases.length} 个）` : '还没有知识库', selected: [] }
  const selected = bases.filter(base => scope.base_ids.includes(base.base_id))
  if (!selected.length) return { label: '选中的已删除', selected }
  return { label: selected.length === 1 ? selected[0].name : `${selected.length} 个知识库`, selected }
}

/** 勾选或取消一个知识库。已经删除的不再保留，返回新的范围。 */
export function toggleBase(scope, bases, baseId) {
  const current = scope.mode === 'selected' ? describeScope(scope, bases).selected.map(base => base.base_id) : []
  const ids = current.includes(baseId) ? current.filter(id => id !== baseId) : [...current, baseId]
  return { mode: 'selected', base_ids: ids }
}

/** 段落在资料里的位置，例如“差旅制度 / 住宿 · 第 3 页”。 */
export function chunkPlace(chunk) {
  return [chunk.heading, chunk.page ? `第 ${chunk.page} 页` : ''].filter(Boolean).join(' · ')
}

export function hitReason(hit) {
  if (hit.by_keyword && hit.by_vector) return '关键词和向量都找到'
  return hit.by_keyword ? '关键词找到' : '向量找到'
}
