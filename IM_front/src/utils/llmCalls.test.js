import test from 'node:test'
import assert from 'node:assert/strict'
import { callKey, mergeCall } from './llmCalls.js'

const event = values => ({ run_id: 'r', agent_id: 'a', payload: { call_id: 'one', call_started_at: 1, status_sequence: 1, status: 'waiting', ...values } })

test('只保留每个智能体最近一次调用的最新状态', () => {
  let calls = mergeCall({}, event())
  assert.equal(calls[callKey('r', 'a')].label, '等待模型输出')
  calls = mergeCall(calls, event({ status: 'retrying', status_sequence: 3, reason: '限流' }))
  assert.equal(mergeCall(calls, event({ status_sequence: 2 })), calls)
  calls = mergeCall(calls, event({ call_id: 'two', call_started_at: 5 }))
  assert.equal(mergeCall(calls, event({ status: 'failed', status_sequence: 9 })), calls)
  assert.equal(mergeCall(calls, event({ call_id: 'two', status_sequence: 2, status: 'completed' }))[callKey('r', 'a')].label, '')
})
