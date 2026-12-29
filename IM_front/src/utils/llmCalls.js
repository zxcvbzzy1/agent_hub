// 模型调用的等待、重试和失败提示。只保留每个智能体最近一次调用。
const visible = { waiting: '等待模型输出', retrying: '模型调用重试中', failed: '模型调用失败' }

export function callKey(runId, agentId) { return `${runId}:${agentId}` }

export function mergeCall(calls, event) {
  const call = event.payload || {}
  if (!call.call_id || !event.agent_id) return calls
  const key = callKey(event.run_id, event.agent_id)
  const saved = calls[key]
  if (saved?.call_id === call.call_id && (call.status_sequence || 0) <= saved.sequence) return calls
  if (saved && saved.call_id !== call.call_id && (call.call_started_at || 0) < saved.startedAt) return calls
  return { ...calls, [key]: { call_id: call.call_id, sequence: call.status_sequence || 0,
    startedAt: call.call_started_at || 0, label: visible[call.status] || '', reason: call.reason || '' } }
}
