import { executionHealthLabel } from './executionHealth.js'

const finished = new Set(['finished', 'failed', 'cancelled'])
const statusLabels = { pending: '等待执行', running: '执行中', finished: '已完成', failed: '失败', cancelled: '已取消' }

export function isActive(run) { return Boolean(run) && !finished.has(run.status) }
export function runStatusLabel(status) { return statusLabels[status] || status || '' }
export function statusColor(status) {
  return { finished: 'success', failed: 'error', cancelled: 'warning', running: 'processing' }[status] || 'default'
}

/** 合并任务状态。晚到的旧状态不会覆盖新状态，结束的任务不会重新变成进行中。 */
export function mergeRun(runs, incoming) {
  const saved = runs[incoming.run_id]
  if (saved) {
    if (!isActive(saved) && isActive(incoming)) return runs
    if ((incoming.updated_at || 0) < (saved.updated_at || 0)) return runs
  }
  return { ...runs, [incoming.run_id]: { ...saved, ...incoming } }
}

/** 会话里最新的任务，输入框上方显示它的计划和智能体卡片。 */
export function latestRun(runs, conversationId) {
  return Object.values(runs)
    .filter(run => run.conversation_id === conversationId)
    .sort((a, b) => b.created_at - a.created_at || b.run_id.localeCompare(a.run_id))[0] || null
}

/** 其他智能体参与后才显示卡片。只有主智能体工作时直接显示它的流程。 */
export function hasTeam(run) { return (run?.agents || []).some(card => !card.lead) }
export function leadCard(run) {
  return run.agents?.find(card => card.lead) || {
    agent_id: run.lead_agent_id, agent_name: '', lead: true, status: run.status, step: '', pending_confirmation_ids: [],
  }
}

/** 需要用户处理的审批和提问的编号。 */
export function pendingConfirmations(run) {
  return isActive(run) ? (run.agents || []).flatMap(card => card.pending_confirmation_ids || []) : []
}

/** 任务的名称：主智能体，以及另外有几个智能体参与。 */
export function runTitle(run, nameOf) {
  const lead = leadCard(run)
  return `${nameOf(lead.agent_id, lead.agent_name)}${hasTeam(run) ? ` 和另外 ${run.agents.length - 1} 个智能体` : ''}`
}

/** 已经结束的任务用了多少秒，还没有结束时返回 0。 */
export function runElapsed(run) {
  return run && !isActive(run) && run.finished_at ? Math.max(0, run.finished_at - run.created_at) : 0
}

export function runSummary(run) {
  const health = isActive(run) && executionHealthLabel(run.execution_health)
  if (health) return health
  if (run.cancel_requested && isActive(run)) return '正在取消…'
  if (run.status === 'failed') return `执行失败${run.error ? `：${run.error}` : ''}`
  if (!isActive(run)) return runStatusLabel(run.status)
  const waiting = pendingConfirmations(run).length
  if (waiting) return `等待你处理 ${waiting} 项`
  const working = (run.agents || []).filter(card => card.status === 'running')
  if (hasTeam(run) && working.length > 1) return `${working.length} 个智能体正在工作`
  const card = working[0] || leadCard(run)
  return [hasTeam(run) && !card.lead ? card.agent_name : '', card.step || runStatusLabel(run.status)].filter(Boolean).join(' · ')
}

/** 整理计划。不是计划模式时返回 null。 */
export function planView(run) {
  if (!run || run.mode !== 'plan') return null
  const steps = run.plan?.steps || []
  const terminal = !isActive(run)
  const count = status => steps.filter(step => step.status === status).length
  const running = steps.filter(step => step.status === 'in_progress')
  const parts = [planPhase(run, steps, running)]
  if (steps.length) parts.push(`已完成 ${count('done')}/${steps.length}`)
  if (count('failed')) parts.push(`失败 ${count('failed')} 项`)
  if (count('skipped')) parts.push(`跳过 ${count('skipped')} 项`)
  if (!terminal && running.length) {
    parts.push(running.length > 1 ? `执行中 ${running.length} 项` : `正在${running[0].title || running[0].step_id}`)
  }
  return { runId: run.run_id, steps, terminal, summary: parts.join(' · ') }
}

function planPhase(run, steps, running) {
  if (run.status === 'failed') return `计划失败${run.error ? `：${run.error}` : ''}`
  if (run.status === 'cancelled') return '计划已取消'
  if (run.status === 'finished') return steps.every(step => step.status === 'done') ? '计划已完成' : '计划已结束'
  const health = executionHealthLabel(run.execution_health)
  if (health) return health
  if (!steps.length) return '计划生成中'
  if (running.length) return '计划执行中'
  return steps.some(step => step.status === 'pending') ? '等待下一步骤' : '计划汇总中'
}

/** 把消息和任务排成聊天时间线，任务紧跟在它的用户消息后面。 */
export function buildTimeline(messages, runs) {
  const items = []
  const placed = new Set()
  for (const message of messages) {
    items.push({ key: `message-${message.message_id}`, kind: 'message', created_at: message.created_at, message })
    const run = message.sender_type === 'user' && runs[message.run_id]
    if (!run || run.message_id !== message.message_id || placed.has(run.run_id)) continue
    placed.add(run.run_id)
    items.push({ key: `run-${run.run_id}`, kind: 'run', created_at: run.created_at, run })
  }
  return items
}
