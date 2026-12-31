import { isActive } from './runs.js'
import { conversationResult, peerMessage } from './dispatch.js'
import { clip, plainText } from './messages.js'

/** 说明排队的消息什么时候送达。智能体在等用户处理时，不会往下执行，也就读不到新消息。 */
export function queueHint(run, confirmations) {
  if (!isActive(run)) return '正在发送'
  if (run.cancel_requested) return '正在停止'
  const waiting = confirmations.filter(item => item.run_id === run.run_id)
  if (waiting.some(item => item.kind === 'question')) return '回答问题后送达'
  if (waiting.some(item => item.kind === 'creation')) return '处理创建方案后送达'
  if (waiting.length) return '处理审批后送达'
  return '智能体完成当前这一步后读取'
}

/** 排队的消息只显示一行：文字，以及附件的数量。 */
export function queueSummary(message) {
  const result = conversationResult(message)
  if (result) return `${result.name}的${result.lead ? '答复' : '结果'}`
  const peer = peerMessage(message)
  if (peer) message = peer.message
  const files = message.content_parts.filter(part => part.type === 'file')
  const text = plainText({ content_parts: message.content_parts.filter(part => part.type !== 'file') }).replace(/\s+/g, ' ')
  if (!text) return files.map(file => file.name).join('、')
  const sender = peer ? `子会话「${peer.title}」：` : message.metadata?.source === 'lead_agent' ? '主智能体：' : ''
  return sender + clip(text, 200) + (files.length ? `（${files.length} 个附件）` : '')
}

/** 其他会话的智能体发来的消息和结果不是用户写的，不能撤回。 */
export function canWithdraw(message) { return !['lead_agent', 'peer_agent', 'conversation_result'].includes(message.metadata?.source) }
