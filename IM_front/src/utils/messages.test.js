import test from 'node:test'
import assert from 'node:assert/strict'
import { diffRows, diffSegments } from './diffSegments.js'
import { plainText, regenerateTarget, selectionPrompt } from './messages.js'

test('只有回复和没有得到回复的用户消息可以重新执行', () => {
  assert.equal(regenerateTarget({ message_id: 'b', sender_type: 'agent', metadata: { source: 'agent_reply', reply_to: 'a' } }), 'a')
  assert.equal(regenerateTarget({ message_id: 'a', sender_type: 'user', status: 'failed' }), 'a')
  assert.equal(regenerateTarget({ message_id: 'a', sender_type: 'user', status: 'running' }), '')
  assert.equal(regenerateTarget({ message_id: 'a', sender_type: 'user', status: 'sent', metadata: { source: 'human_answer' } }), '')
})

test('消息摘要包含文字和附件名称', () => {
  assert.equal(plainText({ content_parts: [{ type: 'text', text: '你好' }, { type: 'file', name: 'a.txt' }, { type: 'file' }] }), '你好\na.txt')
  assert.equal(plainText(null), '')
})

test('选区修改的消息包含文件、选区和要求', () => {
  const text = selectionPrompt({ file_path: 'src/a.js', text: 'let a' }, '改成 const')
  for (const part of ['src/a.js', 'let a', '改成 const']) assert.ok(text.includes(part))
})

test('离改动较远的行折叠，展开后显示', () => {
  const before = Array.from({ length: 20 }, (_, index) => `line ${index}`).join('\n')
  const rows = diffRows(before, before.replace('line 10', 'changed'))
  const segments = diffSegments(rows, new Set())
  assert.deepEqual(segments.map(item => [item.rows.length, item.collapsed]), [[7, true], [7, false], [6, true]])
  assert.equal(diffSegments(rows, new Set([segments[0].id]))[0].collapsed, false)
  assert.equal(segments.flatMap(item => item.rows).length, 20)
})
