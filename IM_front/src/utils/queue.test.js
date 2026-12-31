import assert from 'node:assert/strict'
import test from 'node:test'
import { canWithdraw, queueHint, queueSummary } from './queue.js'
import { isStale, regenerateTarget } from './messages.js'

const run = { run_id: 'r', status: 'running' }

test('说明排队的消息什么时候送达', () => {
  assert.equal(queueHint(run, []), '智能体完成当前这一步后读取')
  assert.equal(queueHint(run, [{ run_id: 'r', kind: 'tool' }]), '处理审批后送达')
  assert.equal(queueHint(run, [{ run_id: 'r', kind: 'tool' }, { run_id: 'r', kind: 'question' }]), '回答问题后送达')
  assert.equal(queueHint(run, [{ run_id: 'other', kind: 'tool' }]), '智能体完成当前这一步后读取')
  assert.equal(queueHint({ ...run, cancel_requested: true }, []), '正在停止')
  assert.equal(queueHint({ ...run, status: 'finished' }, []), '正在发送')
})

test('排队的消息显示成一行', () => {
  const file = { type: 'file', name: 'a.txt' }
  assert.equal(queueSummary({ content_parts: [{ type: 'text', text: '用中文\n写' }, file] }), '用中文 写（1 个附件）')
  assert.equal(queueSummary({ content_parts: [file, { ...file, name: 'b.txt' }] }), 'a.txt、b.txt')
})

test('智能体发来的消息说明来源，不能撤回', () => {
  const content_parts = [{ type: 'text', text: '【子会话结果】查资料\n正文' }]
  const result = { content_parts, metadata: { source: 'conversation_result', result: { title: '查资料' } } }
  assert.equal(queueSummary(result), '子会话「查资料」的结果')
  assert.equal(canWithdraw(result), false)
  const lead = { content_parts: [{ type: 'text', text: '补充例子' }], metadata: { source: 'lead_agent' } }
  assert.equal(queueSummary(lead), '主智能体：补充例子')
  assert.equal(canWithdraw(lead), false)
  assert.equal(queueSummary({ content_parts, metadata: { source: 'conversation_result', result: { title: '写报告', lead: true } } }), '主智能体的答复')
  const peer = { content_parts: [{ type: 'text', text: '【子会话消息】查资料（conversation_id: c1），需要答复\n用哪种格式？' }],
    metadata: { source: 'peer_agent', sender: { title: '查资料' } } }
  assert.equal(queueSummary(peer), '子会话「查资料」：用哪种格式？')
  assert.equal(canWithdraw(peer), false)
  assert.equal(canWithdraw({ content_parts, metadata: {} }), true)
})

test('晚到的排队状态不覆盖新状态，重新发送的可以', () => {
  const queued = { status: 'queued', created_at: 1 }
  assert.equal(isStale(undefined, queued), false)
  assert.equal(isStale({ status: 'delivered', created_at: 2 }, queued), true)
  assert.equal(isStale({ status: 'undelivered', created_at: 1 }, queued), true)
  assert.equal(isStale({ status: 'undelivered', created_at: 1 }, { status: 'queued', created_at: 3 }), false)
  assert.equal(isStale(queued, { status: 'delivered', created_at: 2 }), false)
})

test('没有送达的消息重新发送，不走重新生成', () => {
  assert.equal(regenerateTarget({ sender_type: 'user', status: 'undelivered', message_id: 'm' }), '')
  assert.equal(regenerateTarget({ sender_type: 'user', status: 'delivered', message_id: 'm' }), '')
})
