import http from './http'
import { saveBlob } from '@/utils/download'

const root = '/api/im/knowledge-bases'
const basePath = baseId => `${root}/${encodeURIComponent(baseId)}`
const documentPath = (baseId, documentId) => `${basePath(baseId)}/documents/${encodeURIComponent(documentId)}`

export const knowledgeApi = {
  list: () => http.get(root),
  create: payload => http.post(root, payload),
  update: (baseId, payload) => http.patch(basePath(baseId), payload),
  remove: baseId => http.delete(basePath(baseId)),
  search: (baseId, query) => http.post(`${basePath(baseId)}/search`, { query }),
  documents: (baseId, options) => http.get(`${basePath(baseId)}/documents`, options),
  upload(baseId, file, options) {
    const data = new FormData()
    data.append('file', file)
    return http.post(`${basePath(baseId)}/documents`, data, { timeout: 600000, silent: true, ...options })
  },
  removeDocument: (baseId, documentId) => http.delete(documentPath(baseId, documentId)),
  retry: (baseId, documentId) => http.post(`${documentPath(baseId, documentId)}/retry`),
  chunks: (baseId, documentId, start, limit) => http.get(`${documentPath(baseId, documentId)}/chunks`, { params: { start, limit }, silent: true }),
  async download(baseId, document) {
    const blob = await http.get(`${documentPath(baseId, document.document_id)}/download`, { responseType: 'blob', timeout: 600000 })
    saveBlob(blob, document.name)
  },
}
