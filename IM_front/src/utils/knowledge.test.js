import assert from 'node:assert/strict'
import test from 'node:test'
import { MAX_FILE_BYTES, allKnowledge, chunkPlace, describeScope, documentProblem, documentStatus, fileProblem, hitReason, isProcessing, nextPollDelay, toggleBase } from './knowledge.js'

const bases = [{ base_id: 'a', name: '制度' }, { base_id: 'b', name: '产品' }]

test('上传前检查格式和大小', () => {
  assert.equal(fileProblem({ name: '制度.PDF', size: MAX_FILE_BYTES }), '')
  assert.match(fileProblem({ name: '制度.pdf', size: MAX_FILE_BYTES + 1 }), /50 MiB/)
  assert.match(fileProblem({ name: '旧.doc', size: 1 }), /另存为/)
  assert.match(fileProblem({ name: 'a.exe', size: 1 }), /不支持/)
  assert.match(fileProblem({ name: 'a.txt', size: 0 }), /空/)
})

test('资料状态和原因', () => {
  assert.equal(documentStatus({ status: 'ready', embedding_error: '' }).label, '可以使用')
  const partial = { status: 'ready', error: '', embedding_error: '连接不上向量服务' }
  assert.equal(documentStatus(partial).label, '向量未完成')
  assert.equal(documentProblem(partial), '连接不上向量服务')
  assert.equal(documentStatus({ status: 'failed' }).color, 'error')
  assert.deepEqual(['waiting', 'embedding', 'ready', 'failed'].map(status => isProcessing({ status })), [true, true, false, false])
})

test('查询间隔逐渐变长并有上限', () => {
  assert.equal(nextPollDelay(1000), 1500)
  assert.equal(nextPollDelay(14000), 15000)
})

test('会话范围的说明', () => {
  assert.equal(describeScope(allKnowledge(), bases).label, '全部（2 个）')
  assert.equal(describeScope(allKnowledge(), []).label, '还没有知识库')
  assert.equal(describeScope({ mode: 'off', base_ids: [] }, bases).label, '不使用')
  assert.equal(describeScope({ mode: 'selected', base_ids: ['a', 'gone'] }, bases).label, '制度')
  assert.equal(describeScope({ mode: 'selected', base_ids: ['a', 'b'] }, bases).label, '2 个知识库')
  assert.equal(describeScope({ mode: 'selected', base_ids: ['gone'] }, bases).label, '选中的已删除')
})

test('勾选知识库时去掉已经删除的', () => {
  assert.deepEqual(toggleBase(allKnowledge(), bases, 'a'), { mode: 'selected', base_ids: ['a'] })
  assert.deepEqual(toggleBase({ mode: 'selected', base_ids: ['a', 'gone'] }, bases, 'b').base_ids, ['a', 'b'])
  assert.deepEqual(toggleBase({ mode: 'selected', base_ids: ['a', 'b'] }, bases, 'a').base_ids, ['b'])
})

test('段落位置和找到的方式', () => {
  assert.equal(chunkPlace({ heading: '差旅 / 住宿', page: 3 }), '差旅 / 住宿 · 第 3 页')
  assert.equal(chunkPlace({ heading: '', page: 0 }), '')
  assert.equal(hitReason({ by_keyword: true, by_vector: true }), '关键词和向量都找到')
  assert.equal(hitReason({ by_vector: true }), '向量找到')
})
