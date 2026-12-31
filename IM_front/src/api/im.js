import http from '@/api/http'

const root = '/api/im'
const id = encodeURIComponent
const conversation = value => `${root}/conversations/${id(value)}`
const run = value => `${root}/runs/${id(value)}`

export const conversationApi = {
  activity: () => http.get(`${root}/activity`, { silent: true }),
  list: () => http.get(`${root}/conversations`),
  get: conversationId => http.get(conversation(conversationId)),
  create: payload => http.post(`${root}/conversations`, payload),
  update: (conversationId, payload) => http.patch(conversation(conversationId), payload),
  remove: conversationId => http.delete(conversation(conversationId)),
  // params: { limit, before_id }
  messages: (conversationId, params) => http.get(`${conversation(conversationId)}/messages`, { params }),
  runs: conversationId => http.get(`${conversation(conversationId)}/tasks`),
  startTask: (conversationId, payload) => http.post(`${conversation(conversationId)}/tasks`, payload),
  regenerate: (conversationId, messageId, payload = {}) =>
    http.post(`${conversation(conversationId)}/messages/${id(messageId)}/regenerate`, payload),
  workspace: conversationId => http.get(`${conversation(conversationId)}/workspace`),
  importWorkspace: (conversationId, form, config) =>
    http.post(`${conversation(conversationId)}/workspace/import`, form, { timeout: 0, ...config }),
  // 会话里已经允许的操作
  permissions: conversationId => http.get(`${conversation(conversationId)}/permissions`),
  revokePermission: (conversationId, permissionId) => http.delete(`${conversation(conversationId)}/permissions/${id(permissionId)}`),
  eventsPath: conversationId => `${conversation(conversationId)}/events`,
}

export const runApi = {
  get: runId => http.get(`${root}/tasks/${id(runId)}`, { silent: true }),
  cancel: runId => http.post(`${root}/tasks/${id(runId)}/cancel`),
  contextUsage: runId => http.get(`${run(runId)}/context-usage`, { silent: true }),
  // 某个智能体最近一次发给模型的内容，还没有时 item 为 null
  contextContent: (runId, agentId) => http.get(`${run(runId)}/context`, { params: { agent_id: agentId } }),
  confirmations: runId => http.get(`${run(runId)}/confirmations`, { silent: true }),
  // payload: { approved, reason, remember }，remember 表示会话里的同类操作不再询问
  resolve: (runId, confirmationId, payload) => http.post(`${run(runId)}/confirmations/${id(confirmationId)}`, payload),
  // payload: { answers, file_ids }
  answer: (runId, confirmationId, payload) => http.post(`${run(runId)}/confirmations/${id(confirmationId)}/answer`, payload),
  // payload: { agent, conversation }，不创建的部分为 null
  create: (runId, confirmationId, payload) => http.post(`${run(runId)}/confirmations/${id(confirmationId)}/create`, payload),
  // 一次任务里所有智能体的事件
  eventsPath: runId => `${run(runId)}/events`,
  applyEdit: (runId, editId) => http.post(`${run(runId)}/edits/${id(editId)}/apply`),
  // payload: { file_path, content, base_sha }
  saveFile: (runId, payload) => http.put(`${run(runId)}/files`, payload),
  fileHistory: (runId, filePath) => http.get(`${run(runId)}/files/history`, { params: { file_path: filePath } }),
  // payload: { file_path, version }
  revertFile: (runId, payload) => http.post(`${run(runId)}/files/revert`, payload),
}

export const favoriteApi = {
  list: conversationId => http.get(`${root}/favorites`, { params: { conversation_id: conversationId } }),
  addMessage: messageId => http.post(`${root}/messages/${id(messageId)}/favorite`, {}),
  update: (favoriteId, payload) => http.patch(`${root}/favorites/${id(favoriteId)}`, payload),
  remove: favoriteId => http.delete(`${root}/favorites/${id(favoriteId)}`),
}

export const messageApi = {
  // 撤回还没有送达的消息，返回它的内容
  withdraw: messageId => http.post(`${root}/messages/${id(messageId)}/withdraw`),
  // rating: good、bad，或者空表示取消
  rate: (messageId, rating) => http.put(`${root}/messages/${id(messageId)}/rating`, { rating }),
}

// payload: { format, scope: { run_ids, conversation_id, since, until }, include_failed, include_reasoning }
export const trainingApi = {
  preview: payload => http.post(`${root}/training-exports/preview`, payload, { timeout: 60000 }),
  download: payload => http.post(`${root}/training-exports`, payload, { responseType: 'blob', timeout: 0 }),
}

export const artifactApi = {
  list: () => http.get(`${root}/artifacts`),
  // payload: { filename, content_base64, content_type }
  upload: payload => http.post(`${root}/artifacts/upload`, payload),
  bundle: payload => http.post(`${root}/artifacts/bundle`, payload, { responseType: 'blob' }),
}

export const deploymentApi = {
  list: () => http.get(`${root}/deployments`, { silent: true }),
  stop: deploymentId => http.delete(`${root}/deployments/${id(deploymentId)}`),
  restart: deploymentId => http.post(`${root}/deployments/${id(deploymentId)}/restart`, {}, { timeout: 90000 }),
  touch: deploymentId => http.post(`${root}/deployments/${id(deploymentId)}/touch`, {}, { silent: true }),
  download: (deploymentId, dir) => http.get(`${root}/deployments/${id(deploymentId)}/download`,
    { params: { dir }, responseType: 'blob', timeout: 120000 }),
}
