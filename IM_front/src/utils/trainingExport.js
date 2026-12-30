export const trainingFormats = [
  { value: 'openai_sft', label: 'SFT 监督微调', hint: '每行是一段完整的对话，包括工具定义、工具调用和结果，模型学习其中的回复。' },
  { value: 'openai_rft', label: 'RL 强化微调', hint: '每行是任务的开头，加上参考答案、工具调用、完整过程、执行结果和评价，供评分程序使用。' },
]

// 请求里的范围：一个任务，或者整个会话。
export function exportRequest(target, { format, includeFailed, includeReasoning }) {
  const scope = target.runId ? { run_ids: [target.runId] } : { conversation_id: target.conversationId }
  return { format, scope, include_failed: includeFailed, include_reasoning: includeReasoning }
}

export function previewText({ runs, rows, tokens }) {
  if (!rows) return '没有可以导出的内容'
  return `可以导出 ${runs} 个任务，共 ${rows} 行，约 ${tokens.toLocaleString('zh-CN')} 个 token`
}

export function exportFilename({ format }, now = new Date()) {
  const pad = value => String(value).padStart(2, '0')
  return `${format}-${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}.zip`
}
