import http from '@/api/http'

const root = '/api/im/memory'
export const listMemoryBlocks = (params) => http.get(`${root}/blocks`, { params })
export const getMemoryBlock = (id) => http.get(`${root}/blocks/${encodeURIComponent(id)}`)
export const deleteMemoryBlock = (id) => http.delete(`${root}/blocks/${encodeURIComponent(id)}`)
export const getMemoryDocument = () => http.get(`${root}/document`)
export const getMemorySource = (id) => http.get(`${root}/sources/${encodeURIComponent(id)}`)
export const getMemoryConversations = () => http.get(`${root}/conversations`)
export const getMemorySettings = () => http.get(`${root}/settings`)
export const saveMemorySettings = (config) => http.put(`${root}/settings`, config)
export const testMemoryRecall = (query, config) => http.post(`${root}/recall-test`, { query, config })
export const getMemoryProcessingSettings = () => http.get(`${root}/processing-settings`)
export const saveMemoryProcessingSettings = (config) => http.put(`${root}/processing-settings`, config)
export const listMemoryBatches = (params) => http.get(`${root}/batches`, { params })
export const getMemoryBatch = (id) => http.get(`${root}/batches/${encodeURIComponent(id)}`)
export const retryMemoryBatch = (id) => http.post(`${root}/batches/${encodeURIComponent(id)}/retry`)
export const deleteMemoryBatch = (id) => http.delete(`${root}/batches/${encodeURIComponent(id)}`)
