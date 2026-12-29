// 把一个智能体的执行事件整理成界面上的步骤。
const titles = {
  'agent.think': '思考', 'agent.tool.reasoning': '工具决策', 'agent.final': '回复',
  'planner.plan.generated': '生成计划', 'planner.replan.reasoning': '检查计划', 'planner.final': '汇总结果',
  'plan.step.started': '开始步骤', 'plan.step.failed': '步骤失败', 'plan.replan.rejected': '计划调整未通过校验',
  'agent.execution.failed': '执行失败', 'agent.execution.cancelled': '执行已取消', 'workflow.failed': '任务未完成',
  'context.compaction.finished': '已压缩上下文', 'context.compaction.failed': '上下文压缩未完成',
}
const toolStates = { 'tool.called': 'running', 'tool.retrying': 'retrying', 'tool.succeeded': 'finished', 'tool.failed': 'failed' }

const planText = steps => (steps || []).map((step, index) => `${index + 1}. ${step.title || step.instruction || step.step_id}`).join('\n')
const json = value => JSON.stringify(value, null, 2)

function body(event) {
  const p = event.payload || {}
  switch (event.name) {
    case 'agent.think': return p.think || p.content || ''
    case 'agent.tool.reasoning': return p.reasoning || p.reason || ''
    case 'agent.final': case 'planner.final': return p.final || p.finish_reason || ''
    case 'planner.plan.generated': return planText(p.steps)
    case 'planner.replan.reasoning': return [p.reason, planText(p.steps)].filter(Boolean).join('\n\n')
    case 'plan.step.started': return p.step?.instruction || ''
    default: return p.error || p.reason || ''
  }
}

function tone(name) {
  if (name.endsWith('.failed') || name.endsWith('.rejected')) return 'danger'
  if (name.endsWith('.cancelled')) return 'warning'
  if (name.endsWith('.final')) return 'success'
  return name.startsWith('planner.') || name.startsWith('plan.') ? 'planner' : 'agent'
}

class FlowBuilder {
  constructor() {
    this.rows = new Map()
    this.streaming = new Map()
    this.executions = 0
  }

  add(event) {
    const p = event.payload || {}
    if (event.name === 'llm.delta') return this.stream(event, p)
    if (event.name === 'llm.completed') return this.streaming.delete(p.call_id)
    // 执行中断时没有 llm.completed，输出到一半的内容不再显示为进行中。
    if (event.name === 'llm.started' || /^(agent\.execution|workflow)\.(finished|failed|cancelled)$/.test(event.name)) this.streaming.clear()
    if (toolStates[event.name]) return this.tool(event, p)
    if (event.name.startsWith('human.confirmation.')) return this.confirmation(event, p)
    if (event.name === 'agent.execution.started') this.executions++
    if (event.name === 'agent.execution.started' && this.executions > 1) {
      return this.put(event, { kind: 'divider', title: `第 ${this.executions} 次执行` })
    }
    if (event.name.startsWith('artifacts.')) {
      return this.put(event, { kind: 'artifact', title: `产物 · ${p.artifact?.title || p.artifact_type || ''}`, tone: 'agent' })
    }
    if (titles[event.name]) {
      const detail = event.name === 'plan.step.started' ? ` · ${p.step?.title || ''}` : ''
      this.put(event, { kind: 'text', title: titles[event.name] + detail, body: body(event), tone: tone(event.name) })
    }
    return undefined
  }

  put(event, row) { this.rows.set(event.event_id, { key: event.event_id, created_at: event.created_at, ...row }) }

  stream(event, p) {
    const saved = this.streaming.get(p.call_id)
    // 重试会从头输出，丢弃上一次的内容。
    const row = saved?.attempt === p.attempt ? saved : { key: `streaming-${p.call_id}`, kind: 'streaming',
      title: '正在输出', tone: 'stream', body: '', attempt: p.attempt, created_at: event.created_at }
    this.streaming.set(p.call_id, { ...row, body: row.body + (p.delta || '') })
  }

  tool(event, p) {
    const key = `tool-${p.call_id || event.event_id}`
    const saved = this.rows.get(key) || { key, kind: 'tool', title: p.tool_name || '工具', arguments: '', created_at: event.created_at }
    const status = toolStates[event.name]
    const called = Object.keys(p.arguments || {}).length ? json(p.arguments) : saved.arguments
    const respond = p.respond ?? p.reason
    this.rows.set(key, { ...saved, status, arguments: called, tone: status === 'failed' ? 'danger' : 'tool',
      body: respond == null ? saved.body : typeof respond === 'string' ? respond : json(respond) })
  }

  confirmation(event, p) {
    const key = `confirmation-${p.confirmation_id}`
    const saved = this.rows.get(key) || { key, kind: 'text', tone: 'warning', created_at: event.created_at }
    const subject = p.kind === 'question' ? '提问' : `审批 · ${p.tool_name || ''}`
    const result = p.status === 'pending' ? '等待处理' : p.kind === 'question' ? '已处理' : p.approved ? '已允许' : '已拒绝'
    this.rows.set(key, { ...saved, title: `${subject} · ${result}`, body: p.reason || '' })
  }
}

export function buildAgentFlow(events) {
  const builder = new FlowBuilder()
  for (const event of events) builder.add(event)
  return [...builder.rows.values(), ...builder.streaming.values()]
}
