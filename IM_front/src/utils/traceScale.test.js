import test from 'node:test'
import assert from 'node:assert/strict'
import { axisTicks, clock, createScale, duration, findFolds, inRange, stackItems } from './traceScale.js'

const item = (kind, start, end, extra = {}) => ({ kind, start, end, point: false, ...extra })
const near = (actual, expected) => assert.ok(Math.abs(actual - expected) < 1e-6, `${actual} 应为 ${expected}`)

test('长时间等待压缩成固定宽度，位置和时间可以互相换算', () => {
  const folds = findFolds([item('model', 0, 50), item('wait', 50, 850), item('tool', 850, 900)], 900)
  assert.deepEqual(folds, [{ from: 50, to: 850, waiting: true }])
  const scale = createScale(900, folds)
  near(scale.position(50), 0.44)
  near(scale.position(850), 0.56)
  for (const time of [0, 20, 50, 400, 850, 875, 900]) near(scale.time(scale.position(time)), time)
})

test('短的空档、占比小的空档和有智能体在工作的时间不压缩', () => {
  assert.deepEqual(findFolds([item('model', 0, 10), item('model', 35, 40)], 40), [])
  assert.deepEqual(findFolds([item('model', 0, 1000), item('model', 1040, 2000)], 2000), [])
  assert.deepEqual(findFolds([item('model', 0, 500), item('wait', 100, 400)], 500), [])
})

test('请其他智能体参与不算工作，等待仍然压缩', () => {
  const items = [item('model', 0, 5), item('tool', 5, 1000, { tool: 'delegate_agent' }), item('model', 6, 20), item('wait', 20, 900), item('tool', 900, 1000, { tool: 'bash' })]
  assert.deepEqual(findFolds(items, 1000).map(fold => [fold.from, fold.to]), [[20, 900]])
})

test('压缩段很多时仍然给其他步骤留出位置', () => {
  const items = Array.from({ length: 10 }, (_, index) => item('model', index * 1000, index * 1000 + 5))
  const folds = findFolds(items, 9005)
  const scale = createScale(9005, folds)
  assert.equal(folds.length, 9)
  assert.ok(scale.position(5) > 0.05)
})

test('刻度避开压缩段，相邻刻度不重叠', () => {
  const folds = [{ from: 66, to: 812 }]
  const scale = createScale(845, folds)
  const ticks = axisTicks(scale, 845, folds, 900)
  assert.equal(ticks[0].time, 0)
  assert.equal(ticks[ticks.length - 1].time, 845)
  assert.ok(ticks.every(tick => tick.time <= 66 || tick.time >= 812))
  assert.ok(ticks.slice(1).every((tick, index) => tick.left - ticks[index].left > 0.06))
})

test('重叠的项分层，不重叠的保持一层', () => {
  const stacked = stackItems([item('tool', 0, 5), item('tool', 1, 3), item('tool', 3, 4), item('tool', 6, 7)])
  assert.deepEqual(stacked.map(({ level, levels }) => [level, levels]), [[0, 2], [1, 2], [1, 2], [0, 1]])
})

test('选中的时间段包含有重叠的项和落在里面的瞬时事件', () => {
  assert.equal(inRange(item('tool', 0, 5), 5, 9), false)
  assert.equal(inRange(item('tool', 0, 6), 5, 9), true)
  assert.equal(inRange(item('other', 5, 5), 5, 9), true)
})

test('时间文字', () => {
  assert.deepEqual([clock(5), clock(845), clock(3725)], ['00:05', '14:05', '1:02:05'])
  assert.deepEqual([duration(0.84), duration(9.97), duration(60), duration(845), duration(7260)], ['0.8 秒', '10 秒', '1 分钟', '14 分 5 秒', '2 小时 1 分'])
})
