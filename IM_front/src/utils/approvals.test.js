import test from 'node:test'
import assert from 'node:assert/strict'
import { approvalRows } from './approvals.js'

test('命令直接显示原文', () => {
  assert.deepEqual(approvalRows({ tool_name: 'bash', arguments: { command: 'rm -rf dist' } }), [{ label: '命令', value: 'rm -rf dist' }])
})

test('文件操作显示操作、路径和内容', () => {
  const rows = approvalRows({ tool_name: 'file', arguments: { operation: 'write', write: { path: '/tmp/a.txt', content: 'hi' } } })
  assert.deepEqual(rows, [{ label: '操作', value: '写入文件' }, { label: '文件', value: '/tmp/a.txt' }, { label: '内容', value: 'hi' }])
})

test('文件操作不丢掉没有登记的参数', () => {
  const rows = approvalRows({ tool_name: 'file', arguments: { operation: 'edit', edit: { path: '/a', replace_all: true } } })
  assert.match(rows.at(-1).value, /replace_all/)
})

test('部署显示启动命令和环境变量', () => {
  const rows = approvalRows({ tool_name: 'deploy', arguments: { kind: 'command', title: '接口', command: 'node a.js', env: { A: '1' } } })
  assert.deepEqual(rows.map(row => row.label), ['方式', '标题', '启动命令', '环境变量'])
})

test('其他工具显示完整参数', () => {
  assert.deepEqual(approvalRows({ tool_name: 'x', arguments: { a: 1 } }), [{ label: '参数', value: '{\n  "a": 1\n}' }])
})
