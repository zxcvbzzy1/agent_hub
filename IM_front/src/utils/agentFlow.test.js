import test from 'node:test'
import assert from 'node:assert/strict'
import { buildAgentFlow } from './agentFlow.js'

let sequence = 0
const event = (name, payload = {}) => ({ event_id: `e${++sequence}`, name, payload, created_at: sequence })

test('同一次工具调用合并成一行，结果更新状态', () => {
  const rows = buildAgentFlow([
    event('tool.called', { call_id: 'c', tool_name: 'bash', arguments: { command: 'ls' } }),
    event('tool.retrying', { call_id: 'c', tool_name: 'bash', reason: '超时' }),
    event('tool.succeeded', { call_id: 'c', tool_name: 'bash', respond: 'a.txt' }),
  ])
  assert.equal(rows.length, 1)
  assert.deepEqual([rows[0].title, rows[0].status, rows[0].body, JSON.parse(rows[0].arguments)], ['bash', 'finished', 'a.txt', { command: 'ls' }])
})

test('输出过程只在完成前显示，重试时重新开始', () => {
  const deltas = [event('llm.started', { call_id: 'c' }), event('llm.delta', { call_id: 'c', attempt: 1, delta: '旧' }),
    event('llm.delta', { call_id: 'c', attempt: 2, delta: '你' }), event('llm.delta', { call_id: 'c', attempt: 2, delta: '好' })]
  assert.deepEqual(buildAgentFlow(deltas).map(row => [row.kind, row.body]), [['streaming', '你好']])
  assert.deepEqual(buildAgentFlow([...deltas, event('llm.completed', { call_id: 'c' }), event('agent.final', { final: '你好' })])
    .map(row => [row.kind, row.body]), [['text', '你好']])
})

test('审批的处理结果更新原来的那一行', () => {
  const rows = buildAgentFlow([
    event('human.confirmation.requested', { confirmation_id: 'h', tool_name: 'bash', status: 'pending', reason: '高危' }),
    event('human.confirmation.resolved', { confirmation_id: 'h', tool_name: 'bash', status: 'resolved', approved: false, reason: '用户拒绝执行' }),
  ])
  assert.deepEqual(rows.map(row => [row.title, row.body]), [['审批 · bash · 已拒绝', '用户拒绝执行']])
})

test('再次被请来执行时加一条分隔', () => {
  const rows = buildAgentFlow([event('agent.execution.started'), event('agent.final', { final: '一' }), event('agent.execution.started')])
  assert.deepEqual(rows.map(row => row.kind), ['text', 'divider'])
})

test('取消后不再显示正在输出', () => {
  const rows = buildAgentFlow([event('llm.delta', { call_id: 'c', attempt: 1, delta: '一半' }), event('agent.execution.cancelled'),
    event('workflow.failed', { error: '用户取消', cancelled: true })])
  assert.deepEqual(rows.map(row => [row.title, row.body]), [['执行已取消', ''], ['任务未完成', '用户取消']])
})
