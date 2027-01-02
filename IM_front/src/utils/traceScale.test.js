import test from 'node:test'
import assert from 'node:assert/strict'
import { axisTicks, clock, createScale, duration, findFolds, inRange, stackItems } from './traceScale.js'

const item = (kind, start, end, extra = {}) => ({ kind, start, end, point: false, ...extra })
const span = (end, start = 0) => ({ start, end })
const near = (actual, expected) => assert.ok(Math.abs(actual - expected) < 1e-6, `${actual} 应为 ${expected}`)

test('长时间等待压缩成固定宽度，位置和时间可以互相换算', () => {
  const folds = findFolds([item('model', 0, 50), item('wait', 50, 850), item('tool', 850, 900)], span(900))
  assert.deepEqual(folds, [{ from: 50, to: 850, waiting: true }])
  const scale = createScale(span(900), folds)
  near(scale.position(50), 0.44)
  near(scale.position(850), 0.56)
  for (const time of [0, 20, 50, 400, 850, 875, 900]) near(scale.time(scale.position(time)), time)
})

test('短的空档、占比小的空档和有智能体在工作的时间不压缩', () => {
  assert.deepEqual(findFolds([item('model', 0, 10), item('model', 35, 40)], span(40)), [])
  assert.deepEqual(findFolds([item('model', 0, 1000), item('model', 1040, 2000)], span(2000)), [])
  assert.deepEqual(findFolds([item('model', 0, 500), item('wait', 100, 400)], span(500)), [])
})

test('请其他智能体参与不算工作，等待仍然压缩', () => {
  const items = [item('model', 0, 5), item('tool', 5, 1000, { tool: 'delegate_agent' }), item('model', 6, 20), item('wait', 20, 900), item('tool', 900, 1000, { tool: 'bash' })]
  assert.deepEqual(findFolds(items, span(1000)).map(fold => [fold.from, fold.to]), [[20, 900]])
})

test('等待其他智能体的时间可以压缩', () => {
  const items = [item('model', 0, 5), item('tool', 5, 6, { tool: 'delegate_agent' }), item('tool', 10, 900, { tool: 'wait_agents' }), item('model', 900, 910)]
  assert.deepEqual(findFolds(items, span(910)), [{ from: 5, to: 900, waiting: true }])
})

test('压缩段很多时仍然给其他步骤留出位置', () => {
  const items = Array.from({ length: 10 }, (_, index) => item('model', index * 1000, index * 1000 + 5))
  const folds = findFolds(items, span(9005))
  const scale = createScale(span(9005), folds)
  assert.equal(folds.length, 9)
  assert.ok(scale.position(5) > 0.05)
})

test('刻度避开压缩段，相邻刻度不重叠', () => {
  const folds = [{ from: 66, to: 812 }]
  const scale = createScale(span(845), folds)
  const ticks = axisTicks(scale, span(845), folds, 900)
  assert.equal(ticks[0].time, 0)
  assert.equal(ticks[ticks.length - 1].time, 845)
  assert.ok(ticks.every(tick => tick.time <= 66 || tick.time >= 812))
  assert.ok(ticks.slice(1).every((tick, index) => tick.left - ticks[index].left > 0.06))
})

test('只看一个智能体时，时间线从它的第一步开始', () => {
  const items = [item('model', 100, 110), item('tool', 110, 400, { tool: 'delegate_agent' }), item('model', 400, 420)]
  const folds = findFolds(items, span(420, 100))
  assert.deepEqual(folds, [{ from: 110, to: 400, waiting: true }])
  const scale = createScale(span(420, 100), folds)
  assert.deepEqual([scale.position(100), scale.position(420)], [0, 1])
  for (const time of [100, 105, 250, 410, 420]) near(scale.time(scale.position(time)), time)
  assert.equal(axisTicks(scale, span(420, 100), folds, 900)[0].time, 100)
  assert.deepEqual(axisTicks(createScale(span(30, 7), []), span(30, 7), [], 400).map(tick => tick.time), [7, 15, 20, 25, 30])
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
