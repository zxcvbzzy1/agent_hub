import test from 'node:test'
import assert from 'node:assert/strict'
import { buildTimeline, hasTeam, latestRun, mergeRun, pendingConfirmations, planView, runSummary } from './runs.js'

const card = values => ({ agent_id: 'lead', agent_name: '主智能体', lead: true, status: 'running', step: '', pending_confirmation_ids: [], ...values })
const run = values => ({ run_id: 'r', message_id: 'm', conversation_id: 'c', status: 'running', mode: 'react', created_at: 1, updated_at: 1,
  agents: [card()], plan: {}, ...values })

test('晚到的旧状态不覆盖新状态，结束的任务不会重新开始', () => {
  const runs = mergeRun({}, run({ updated_at: 5 }))
  assert.equal(mergeRun(runs, run({ updated_at: 4, error: '旧' })), runs)
  const closed = mergeRun(runs, run({ updated_at: 6, status: 'finished' }))
  assert.equal(mergeRun(closed, run({ updated_at: 7 })), closed)
  assert.equal(mergeRun(closed, run({ updated_at: 7, status: 'finished', final: '好' })).r.final, '好')
})

test('只取当前会话里最新的任务', () => {
  const runs = Object.fromEntries([run({ run_id: 'a' }), run({ run_id: 'b', created_at: 2 }), run({ run_id: 'x', created_at: 9, conversation_id: 'other' })]
    .map(item => [item.run_id, item]))
  assert.equal(latestRun(runs, 'c').run_id, 'b')
  assert.equal(latestRun({}, 'c'), null)
})

test('其他智能体参与后才显示卡片', () => {
  assert.equal(hasTeam(run()), false)
  assert.equal(hasTeam(run({ agents: [card(), card({ agent_id: 'b', lead: false })] })), true)
  assert.equal(hasTeam(null), false)
})

test('任务结束后不再有待处理的审批', () => {
  const agents = [card({ pending_confirmation_ids: ['one'] }), card({ agent_id: 'b', lead: false, pending_confirmation_ids: ['two'] })]
  assert.deepEqual(pendingConfirmations(run({ agents })), ['one', 'two'])
  assert.equal(runSummary(run({ agents })), '等待你处理 2 项')
  assert.deepEqual(pendingConfirmations(run({ agents, status: 'cancelled' })), [])
  assert.equal(runSummary(run({ status: 'failed', error: '超时' })), '执行失败：超时')
  assert.equal(runSummary(run({ cancel_requested: true })), '正在取消…')
})

test('计划摘要跟随步骤和任务状态', () => {
  assert.equal(planView(run()), null)
  const steps = [{ step_id: 'a', title: '调研', status: 'done' }, { step_id: 'b', title: '编写', status: 'in_progress' }, { step_id: 'c', status: 'pending' }]
  assert.match(planView(run({ mode: 'plan', plan: { steps } })).summary, /已完成 1\/3 · 正在编写/)
  assert.match(planView(run({ mode: 'plan', plan: {} })).summary, /计划生成中/)
  const failed = planView(run({ mode: 'plan', status: 'failed', error: '停止', plan: { steps } }))
  assert.equal(failed.terminal, true)
  assert.match(failed.summary, /计划失败：停止/)
})

test('任务排在触发它的消息后面，重新生成只显示最近一次', () => {
  const messages = [{ message_id: 'm', sender_type: 'user', run_id: 'new', created_at: 1 }, { message_id: 'n', sender_type: 'agent', run_id: 'new', created_at: 2 }]
  const runs = { old: run({ run_id: 'old' }), new: run({ run_id: 'new' }) }
  assert.deepEqual(buildTimeline(messages, runs).map(item => item.key), ['message-m', 'run-new', 'message-n'])
})
