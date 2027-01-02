import test from 'node:test'
import assert from 'node:assert/strict'
import { agentTrace, buildRunTrace, settleTrace } from './runTrace.js'

let sequence = 0
const event = (time, name, payload = {}, agent = 'a') => ({ event_id: `e${++sequence}`, name, payload: { agent_name: agent, ...payload },
  agent_id: name.startsWith('workflow.') ? '' : agent, execution_id: `x-${agent}`, created_at: 1000 + time })
const brief = item => [item.kind, item.title, item.start, item.end]

test('一次模型调用和它的输出合并成一项', () => {
  const { items } = buildRunTrace([
    event(0, 'workflow.started'), event(1, 'llm.started', { call_id: 'c', model: 'm' }), event(4, 'llm.completed', { call_id: 'c' }),
    event(4.1, 'agent.think', { think: '先看代码' }), event(4.2, 'agent.tool.reasoning', { reasoning: '读取文件\n再修改' }),
  ])
  assert.deepEqual(items.map(brief), [['model', '工具决策', 1, 4]])
  assert.equal(items[0].brief, '读取文件')
  assert.deepEqual(items[0].parts.map(part => part.label), ['思考', '工具决策'])
})

test('工具的参数和结果在同一项里，失败有标记', () => {
  const { items } = buildRunTrace([
    event(0, 'tool.called', { call_id: 't', tool_name: 'bash', arguments: { command: 'npm test' } }),
    event(3, 'tool.failed', { call_id: 't', tool_name: 'bash', arguments: {}, respond: '1 failed' }),
  ])
  assert.deepEqual(items.map(brief), [['tool', 'bash', 0, 3]])
  assert.deepEqual([items[0].failed, items[0].brief, items[0].parts.map(part => part.text)],
    [true, 'npm test', ['{\n  "command": "npm test"\n}', '1 failed']])
})

test('等待审批的时间不算进工具，处理之前不显示工具', () => {
  const waiting = [event(0, 'tool.called', { call_id: 't', tool_name: 'bash', arguments: { command: 'rm a' } }),
    event(0.1, 'human.confirmation.requested', { confirmation_id: 'h', tool_name: 'bash', status: 'pending', reason: '高危' })]
  const before = buildRunTrace(waiting).items
  assert.deepEqual(before.map(item => [item.kind, item.brief, item.end]), [['wait', 'bash · 等待处理', null]])
  const after = buildRunTrace([...waiting,
    event(600, 'human.confirmation.resolved', { confirmation_id: 'h', tool_name: 'bash', status: 'resolved', approved: true }),
    event(605, 'tool.succeeded', { call_id: 't', tool_name: 'bash', respond: 'ok' })]).items
  assert.deepEqual(after.map(item => [item.kind, Math.round(item.start), Math.round(item.end)]), [['wait', 0, 600], ['tool', 600, 605]])
  assert.equal(after[0].brief, 'bash · 已允许')
})

test('沿用会话权限的操作标明自动允许', () => {
  const { items } = buildRunTrace([event(0, 'tool.called', { call_id: 't', tool_name: 'bash', arguments: { command: 'rm a' } }),
    event(0.1, 'tool.permitted', { call_id: 't', tool_name: 'bash', permissions: [{ label: '执行 rm 命令' }] }),
    event(1, 'tool.succeeded', { call_id: 't', tool_name: 'bash', respond: 'ok' })])
  assert.deepEqual(items.map(brief), [['tool', 'bash', 0, 1]])
  assert.deepEqual(items[0].parts.map(part => part.label), ['参数', '审批', '结果'])
  assert.equal(items[0].parts[1].text, '按本会话权限自动允许执行 rm 命令')
})

test('输出过程只在完成前显示，重试时重新开始', () => {
  const deltas = [event(0, 'llm.started', { call_id: 'c' }), event(1, 'llm.delta', { call_id: 'c', attempt: 1, delta: '旧' }),
    event(2, 'llm.delta', { call_id: 'c', attempt: 2, delta: '你' }), event(3, 'llm.delta', { call_id: 'c', attempt: 2, delta: '好' })]
  assert.deepEqual(buildRunTrace(deltas).items.map(item => [item.title, item.brief, item.end]), [['正在输出', '你好', null]])
  const done = buildRunTrace([...deltas, event(4, 'llm.completed', { call_id: 'c' }), event(4, 'agent.final', { final: '你好' })])
  assert.deepEqual(done.items.map(brief), [['model', '回复', 0, 4]])
})

test('任务取消后关闭没有结束的项', () => {
  const trace = buildRunTrace([event(0, 'llm.started', { call_id: 'c' }), event(1, 'llm.delta', { call_id: 'c', attempt: 1, delta: '一半' }),
    event(2, 'agent.execution.cancelled'), event(3, 'workflow.failed', { error: '用户取消', cancelled: true })], 'a')
  assert.equal(trace.closed, true)
  assert.deepEqual(trace.items.map(item => [item.title, item.end, item.failed]),
    [['模型调用', 2, false], ['执行已取消', 2, false], ['任务未完成', 3, false]])
  assert.equal(trace.items[2].agentId, 'a')
})

test('多个智能体各自归类，再次执行时加一个标记', () => {
  const trace = buildRunTrace([
    event(0, 'agent.execution.started', {}, 'lead'), event(1, 'tool.called', { call_id: 'd', tool_name: 'delegate_agent', arguments: { task: '读代码' } }, 'lead'),
    event(2, 'agent.execution.started', { parent_agent_id: 'lead' }, 'b'), event(3, 'agent.final', { final: '好' }, 'b'),
    event(4, 'agent.execution.finished', {}, 'b'), event(5, 'agent.execution.started', {}, 'b'),
  ])
  assert.deepEqual(trace.agents, [{ id: 'lead', name: 'lead', parentId: '' }, { id: 'b', name: 'b', parentId: 'lead' }])
  assert.deepEqual(trace.items.map(item => [item.agentId, item.title]), [['lead', '请智能体参与'], ['b', '回复'], ['b', '第 2 次执行']])
})

test('等待和停掉智能体显示中文名称', () => {
  const { items } = buildRunTrace([event(0, 'tool.called', { call_id: 'w', tool_name: 'wait_agents', arguments: {} }),
    event(5, 'tool.succeeded', { call_id: 'w', tool_name: 'wait_agents', respond: '结果' }),
    event(6, 'tool.called', { call_id: 's', tool_name: 'stop_agent', arguments: { delegation_id: 'd1' } })])
  assert.deepEqual(items.map(item => [item.title, item.end]), [['等待智能体', 5], ['停掉智能体', null]])
})

test('压缩上下文有开始和结束', () => {
  const { items } = buildRunTrace([event(0, 'context.compaction.started'), event(2, 'context.compaction.finished')])
  assert.deepEqual(items.map(brief), [['other', '已压缩上下文', 0, 2]])
})

test('进行中的项画到现在，任务结束后不再变长', () => {
  const running = buildRunTrace([event(0, 'llm.started', { call_id: 'c' })])
  const settled = settleTrace(running, 1010)
  assert.deepEqual([settled.end, settled.items[0].end, settled.items[0].live], [10, 10, true])
  const closed = buildRunTrace([event(0, 'llm.started', { call_id: 'c' }), event(4, 'workflow.finished')])
  assert.deepEqual([settleTrace(closed, 2000).end, settleTrace(closed, 2000).items[0].live], [4, false])
})

test('只看一个智能体时只留它的步骤，时间从它的第一步开始', () => {
  const trace = settleTrace(buildRunTrace([
    event(0, 'tool.called', { call_id: 'd', tool_name: 'delegate_agent' }, 'lead'), event(5, 'llm.started', { call_id: 'c' }, 'b'),
    event(9, 'llm.completed', { call_id: 'c' }, 'b'), event(20, 'workflow.finished'),
  ]), 0)
  const view = agentTrace(trace, 'b')
  assert.deepEqual([view.start, view.end, view.items.map(item => item.agentId)], [5, 9, ['b']])
  assert.deepEqual(agentTrace(trace, 'none').items, [])
})

test('运行中收到的用户消息显示在读到它的时间', () => {
  const { items } = buildRunTrace([event(0, 'llm.started', { call_id: 'c' }), event(3, 'user.message.delivered', { text: '用中文\n写短一点' })])
  assert.deepEqual([items[1].title, items[1].brief, items[1].start, items[1].point], ['收到用户消息', '用中文', 3, true])
  assert.deepEqual(items[1].parts, [{ text: '用中文\n写短一点' }])
})
