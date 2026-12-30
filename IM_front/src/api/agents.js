import http from '@/api/http'

const root = '/api/im'
const path = agentId => `${root}/agents/${encodeURIComponent(agentId)}`

export const agentApi = {
  list: () => http.get(`${root}/agents`),
  create: payload => http.post(`${root}/agents`, payload),
  // tool_names 和 tool_fields 必须一起提交
  update: (agentId, payload) => http.patch(path(agentId), payload),
  remove: agentId => http.delete(path(agentId)),
  // payload: { messages, draft }
  builderChat: payload => http.post(`${root}/agents/builder/chat`, payload, { timeout: 90000 }),
  toolConfig: agentId => http.get(`${path(agentId)}/tool-config`),
  // payload: { danger_policy, auto_confirm }
  updateToolConfig: (agentId, payload) => http.patch(`${path(agentId)}/tool-config`, payload),
  // 上下文来源的顺序和开关，按当前用户保存
  contextLayout: agentId => http.get(`${path(agentId)}/context-layout`),
  // items: [{ provider_id, enabled }]
  saveContextLayout: (agentId, items) => http.put(`${path(agentId)}/context-layout`, { items }),
  resetContextLayout: agentId => http.delete(`${path(agentId)}/context-layout`),
  tools: () => http.get(`${root}/tools`),
}
