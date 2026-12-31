// 主智能体派发的子会话：卡片的状态、送回的结果和边栏的层级。
const labels = { pending: '等待执行', running: '执行中', waiting: '等你处理', finished: '已完成', failed: '失败', cancelled: '已停止' }
const colors = { running: 'processing', waiting: 'warning', finished: 'success', failed: 'error' }

export function dispatchCard(message) {
  return message.metadata?.source === 'dispatch' ? message.metadata.dispatch || null : null
}

/** status 除了任务的状态，还可以是 waiting，表示等用户审批或回答。 */
export function dispatchStatus(status) { return { label: labels[status] || status, color: colors[status] || 'default' } }

/** 有任务并且还没有结束时可以停止。 */
export function canStop(card) { return Boolean(card.run_id) && ['pending', 'running', 'waiting'].includes(card.status) }

/** 同一组里的子会话发来的消息。第一行是给智能体看的来源说明，message 去掉了这一行。不是这种消息时返回 null。 */
export function peerMessage(message) {
  if (message.metadata?.source !== 'peer_agent') return null
  const [first, ...rest] = message.content_parts || []
  const text = (first?.text || '').replace(/^【子会话消息】[^\n]*\n/, '')
  return { ...message.metadata.sender, message: { ...message, content_parts: [{ ...first, text }, ...rest] } }
}

/** 其他会话送回的结果，lead 表示是主智能体的答复。第一行是给智能体看的来源说明，界面用标题代替。 */
export function conversationResult(message) {
  if (message.metadata?.source !== 'conversation_result') return null
  const text = (message.content_parts || []).map(part => part.text || '').join('\n')
  const result = message.metadata.result
  return { ...result, name: result.lead ? '主智能体' : `子会话「${result.title}」`, text: text.replace(/^【(?:子会话结果|主智能体的答复)】[^\n]*\n/, '') }
}

/** 把子会话放到来源会话下面。来源会话不在这一组里时，子会话单独显示。 */
export function nestConversations(items) {
  const parents = new Map(items.filter(item => !item.dispatched).map(item => [item.conversation_id, []]))
  const top = []
  for (const item of items) {
    const siblings = item.dispatched && parents.get(item.origin_conversation_id)
    if (siblings) siblings.push(item)
    else top.push(item)
  }
  return top.map(item => ({ item, children: parents.get(item.conversation_id) || [] }))
}
