import test from 'node:test'
import assert from 'node:assert/strict'
import { canStop, conversationResult, dispatchStatus, nestConversations } from './dispatch.js'

test('子会话放在来源会话下面，来源不在这一组时单独显示', () => {
  const items = [
    { conversation_id: 'b', origin_conversation_id: 'a', dispatched: true },
    { conversation_id: 'a' },
    { conversation_id: 'c', origin_conversation_id: 'gone', dispatched: true },
    { conversation_id: 'd', origin_conversation_id: 'a' },
  ]
  assert.deepEqual(nestConversations(items).map(({ item, children }) => [item.conversation_id, children.map(child => child.conversation_id)]),
    [['a', ['b']], ['c', []], ['d', []]])
})

test('结果去掉给智能体看的来源说明', () => {
  const message = { content_parts: [{ type: 'text', text: '【子会话结果】查资料（conversation_id: c1）\n第一行\n第二行' }],
    metadata: { source: 'conversation_result', result: { conversation_id: 'c1', title: '查资料', status: 'finished' } } }
  const result = conversationResult(message)
  assert.equal(result.text, '第一行\n第二行')
  assert.equal(result.title, '查资料')
  assert.equal(conversationResult({ metadata: { source: 'agent_reply' } }), null)
})

test('只有进行中的任务可以停止', () => {
  assert.equal(canStop({ run_id: '', status: 'pending' }), false)
  assert.equal(canStop({ run_id: 'r', status: 'waiting' }), true)
  assert.equal(canStop({ run_id: 'r', status: 'finished' }), false)
  assert.equal(dispatchStatus('waiting').label, '等你处理')
})
