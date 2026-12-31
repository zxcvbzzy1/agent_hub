import test from 'node:test'
import assert from 'node:assert/strict'
import {
  NO_DATA, bucketLabels, formatMetric, formatTick, metricLines, modelColors, visibleModels,
} from './modelPerformance.js'

const start = new Date(2026, 11, 30, 0, 0).getTime() / 1000
const report = {
  start, end: start + 3 * 3600, bucket_seconds: 3600,
  models: [{ model: 'a' }, { model: 'b' }, { model: 'c' }],
  series: [{ metric: 'ttft', model: 'a', points: [
    { start, value: 1200, samples: 3 }, { start: start + 7200, value: 800, samples: 1 }] }],
}

test('formats values by unit and keeps zero apart from missing', () => {
  assert.equal(formatMetric('percent', 0.7123), '71.2%')
  assert.equal(formatMetric('percent', 0), '0.0%')
  assert.equal(formatMetric('ms', 820.4), '820 毫秒')
  assert.equal(formatMetric('ms', 3840), '3.8 秒')
  assert.equal(formatMetric('ms', undefined), NO_DATA)
  assert.equal(formatTick('ms', 500), '0.5 秒')
  assert.equal(formatTick('percent', 0.5), '50%')
})

test('fills empty buckets with null so the line breaks', () => {
  const lines = metricLines(report, 'ttft', report.models)
  assert.equal(lines.length, 1)
  assert.deepEqual(lines[0].points.map((point) => point?.value ?? null), [1200, null, 800])
  assert.deepEqual(metricLines(report, 'cache_hit_rate', report.models), [])
})

test('labels use hours within a day and dates beyond it', () => {
  assert.deepEqual(bucketLabels(report), ['00:00', '01:00', '02:00'])
  assert.equal(bucketLabels({ start, end: start + 7 * 86400, bucket_seconds: 21600 })[1], '12-30 06:00')
  assert.equal(bucketLabels({ start, end: start + 30 * 86400, bucket_seconds: 86400 })[1], '12-31')
})

test('colors stay with the model when the order changes', () => {
  const previous = { a: 'red', b: 'blue', c: 'gray' }
  const reordered = [{ model: 'c' }, { model: 'a' }, { model: 'b' }]
  assert.deepEqual(modelColors(reordered, ['red', 'blue'], 'gray', previous), { c: 'blue', a: 'red', b: 'gray' })
})

test('colors stay with the model when filtering', () => {
  const colors = modelColors(report.models, ['red', 'blue'], 'gray')
  assert.deepEqual(colors, { a: 'red', b: 'blue', c: 'gray' })
  assert.deepEqual(visibleModels(report.models, '', 2).map((item) => item.model), ['a', 'b'])
  assert.deepEqual(visibleModels(report.models, 'c', 2).map((item) => item.model), ['c'])
})
