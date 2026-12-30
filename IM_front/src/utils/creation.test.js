import test from 'node:test'
import assert from 'node:assert/strict'
import { createdParts, creationAction, creationError, creationForm, creationPayload, creationTitle } from './creation.js'

const agent = { name: '周报助手', agent_type: 'executor', tool_names: ['ask_user'] }
const conversation = { title: '周报模板', lead_agent_id: '', member_agent_ids: [], mode: 'react', message: '给我模板' }
const pending = { status: 'pending', proposal: { agent, conversation }, draft: null, result: { agent: null, conversation: null } }

test('表单是方案的副本，修改时不影响卡片里的方案', () => {
  const form = creationForm(pending)
  form.agent.name = '改过的名称'
  form.agent.tool_names.push('file')
  assert.equal(pending.proposal.agent.name, '周报助手')
  assert.deepEqual(pending.proposal.agent.tool_names, ['ask_user'])
})

test('重试时使用上次确认的内容，已经创建的部分不能再改', () => {
  const retry = { ...pending, draft: { agent: { ...agent, name: '确认过的名称' }, conversation }, result: { agent: { agent_id: 'a', name: '确认过的名称' }, conversation: null } }
  assert.equal(creationForm(retry).agent.name, '确认过的名称')
  assert.deepEqual(createdParts(retry), { agent: true, conversation: false })
})

test('可以只创建智能体，不创建会话', () => {
  const form = creationForm(pending)
  assert.equal(creationAction(form), '创建并开始')
  form.keep = false
  assert.equal(creationAction(form), '创建')
  assert.deepEqual(creationPayload(form), { agent, conversation: null })
})

test('检查必填内容', () => {
  assert.equal(creationError(creationForm(pending)), '')
  assert.equal(creationError({ agent: { ...agent, name: ' ' }, conversation: null, keep: false }), '请填写智能体名称')
  assert.equal(creationError({ agent: null, conversation, keep: true }), '请选择主智能体')
})

test('标题说明创建了什么', () => {
  assert.equal(creationTitle(pending), '确认创建智能体和会话')
  assert.equal(creationTitle({ status: 'created', result: { agent: null, conversation: { title: '周报' } } }), '已创建会话')
  assert.equal(creationTitle({ status: 'rejected', proposal: pending.proposal }), '没有创建')
})
