const RETRYABLE = new Set(['sent', 'failed', 'cancelled'])

export function formatTime(seconds) { return seconds ? new Date(seconds * 1000).toLocaleTimeString() : '' }
export function formatDateTime(seconds) { return seconds ? new Date(seconds * 1000).toLocaleString() : '' }

export function clip(text, length) { return text.length > length ? `${text.slice(0, length)}…` : text }

export function plainText(message) {
  return (message?.content_parts || [])
    .map(part => part.text || part.diff || part.title || part.name || part.url || '')
    .filter(Boolean).join('\n').trim()
}

export function quoteSummary(message) { return clip(plainText(message), 80) || '（无文本内容）' }

export function partArtifact(part) { return part.metadata?.artifact || part }

/** 产物所在的任务，文件修改都要指明任务。 */
export function artifactRunId(part, message) { return part.metadata?.artifact_source?.run_id || message?.run_id || '' }

/** 智能体回复可以重新生成；没有得到回复的用户消息可以重试。返回要重新执行的用户消息编号。 */
export function regenerateTarget(message) {
  const source = message.metadata?.source
  if (source === 'agent_reply') return message.metadata.reply_to || ''
  if (message.sender_type !== 'user' || source === 'human_answer') return ''
  return RETRYABLE.has(message.status) ? message.message_id : ''
}

export function statusTag(status) {
  return {
    pending: { label: '等待执行', color: 'default' }, running: { label: '执行中', color: 'processing' },
    failed: { label: '失败', color: 'error' }, cancelled: { label: '已取消', color: 'warning' },
  }[status] || null
}

/** 把选区修改请求写成发给智能体的消息。 */
export function selectionPrompt(target, request) {
  return [`请针对文件 ${target.file_path || '(当前文档)'} 中的下面这段选区进行修改：`,
    `\`\`\`\n${target.text.slice(0, 2000)}\n\`\`\``, `修改要求：${request}`,
    '请使用 diff_editor 工具的 propose_edit（基于完整文件内容）生成 Diff 供我确认。'].join('\n\n')
}
