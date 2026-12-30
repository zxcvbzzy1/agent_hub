import assert from 'node:assert/strict'
import test from 'node:test'
import { exportFilename, exportRequest, previewText } from './trainingExport.js'

const options = { format: 'openai_sft', includeFailed: true, includeReasoning: false }

test('导出一个任务或整个会话', () => {
  assert.deepEqual(exportRequest({ runId: 'r' }, options),
    { format: 'openai_sft', scope: { run_ids: ['r'] }, include_failed: true, include_reasoning: false })
  assert.deepEqual(exportRequest({ conversationId: 'c' }, options).scope, { conversation_id: 'c' })
})

test('预览说明能导出多少内容', () => {
  assert.equal(previewText({ runs: 2, rows: 3, tokens: 12345 }), '可以导出 2 个任务，共 3 行，约 12,345 个 token')
  assert.equal(previewText({ runs: 0, rows: 0, tokens: 0 }), '没有可以导出的内容')
})

test('文件名带有格式和时间', () => {
  assert.equal(exportFilename(options, new Date(2026, 0, 2, 3, 4)), 'openai_sft-20260102-0304.zip')
})
