// 时间线的坐标换算。位置用 0 到 1 表示，时间是距离任务开始的秒数。
// span 是显示的时间范围 { start, end }，只看一个智能体时不从 0 开始。
import { isDelegating, isWorking } from './runTrace.js'

const FOLD_SECONDS = 30 // 空档短于这个时间不压缩
const FOLD_WIDTH = 0.12
const FOLD_LIMIT = 0.4 // 所有压缩段加起来的最大宽度
const STEPS = [1, 2, 5, 10, 15, 20, 30, 60, 120, 300, 600, 900, 1800, 3600, 7200, 14400, 28800, 86400]

export const clamp = (value, min, max) => Math.min(max, Math.max(min, value))

export function clock(seconds) {
  const total = Math.round(seconds)
  const pad = value => String(value).padStart(2, '0')
  const rest = `${pad(Math.floor(total / 60) % 60)}:${pad(total % 60)}`
  return total >= 3600 ? `${Math.floor(total / 3600)}:${rest}` : rest
}

export function duration(seconds) {
  if (seconds < 9.95) return `${seconds.toFixed(1)} 秒`
  const total = Math.round(seconds)
  if (total < 60) return `${total} 秒`
  if (total < 3600) return `${Math.floor(total / 60)} 分${total % 60 ? ` ${total % 60} 秒` : '钟'}`
  const minutes = Math.floor(total / 60) % 60
  return `${Math.floor(total / 3600)} 小时${minutes ? ` ${minutes} 分` : ''}`
}

/** 找出没有智能体在工作的空档，例如等待审批。按真实比例会挤掉其他步骤的才压缩。 */
export function findFolds(items, { start, end }) {
  const gaps = []
  let busy = start
  const working = items.filter(isWorking)
  const add = (from, to) => {
    if (to - from < FOLD_SECONDS) return
    const waiting = items.some(item => (item.kind === 'wait' || isDelegating(item)) && item.start < to && item.end > from)
    gaps.push({ from, to, waiting })
  }
  for (const item of working) {
    if (item.start > busy) add(busy, item.start)
    busy = Math.max(busy, item.end)
  }
  if (working.length) add(busy, end)
  return chooseFolds(gaps, end - start)
}

const foldWidth = count => Math.min(FOLD_WIDTH, FOLD_LIMIT / count)

/** 从最长的空档开始，压缩后确实会变窄的才压缩。 */
function chooseFolds(gaps, total) {
  const sizes = gaps.map(gap => ({ gap, size: gap.to - gap.from })).sort((a, b) => b.size - a.size)
  let rest = total
  let count = 0
  sizes.forEach(({ size }, index) => {
    if (size / rest * (1 - foldWidth(index + 1) * index) > foldWidth(index + 1)) count = index + 1
    rest -= size
  })
  return sizes.slice(0, count).map(item => item.gap).sort((a, b) => a.from - b.from)
}

/** 压缩段宽度固定，其余部分按真实时间等比例显示。 */
export function createScale({ start, end }, folds) {
  const width = folds.length ? foldWidth(folds.length) : 0
  const active = end - start - folds.reduce((sum, fold) => sum + fold.to - fold.from, 0)
  const room = 1 - width * folds.length
  const parts = []
  let time = start
  let place = 0
  const add = (to, size) => {
    if (to > time) parts.push({ from: time, to, left: place, right: place + size })
    time = to
    place += size
  }
  for (const fold of folds) {
    add(fold.from, (fold.from - time) / active * room)
    add(fold.to, width)
  }
  add(end, 1 - place)
  const last = parts[parts.length - 1]
  return {
    position(value) {
      const part = parts.find(item => value <= item.to) || last
      return clamp(part.left + (value - part.from) / (part.to - part.from) * (part.right - part.left), 0, 1)
    },
    time(value) {
      const part = parts.find(item => value <= item.right) || last
      const size = part.right - part.left
      return clamp(size ? part.from + (value - part.left) / size * (part.to - part.from) : part.to, start, end)
    },
  }
}

/** 刻度之间至少留出一个标签的宽度，压缩段里不放刻度。 */
export function axisTicks(scale, { start, end }, folds, width) {
  const near = 64 / Math.max(width, 200)
  const active = end - start - folds.reduce((sum, fold) => sum + fold.to - fold.from, 0)
  const step = STEPS.find(value => value / active >= near) || STEPS[STEPS.length - 1]
  const blocked = folds.map(fold => [scale.position(fold.from), scale.position(fold.to)])
  const ticks = []
  for (let time = start; time < end; time = (Math.floor(time / step) + 1) * step) {
    const fold = folds.find(item => time > item.from && time < item.to)
    if (fold) time = Math.ceil(fold.to / step) * step
    const left = scale.position(time)
    if (time >= end || left > 1 - near * 1.2) break
    const covered = blocked.some(([from, to]) => left > from - near / 2 && left < to + near / 2)
    if (!covered && !(ticks.length && left - ticks[ticks.length - 1].left < near * 0.9)) ticks.push({ time, left })
  }
  return [...ticks, { time: end, left: 1 }]
}

/** 同一行里时间重叠的项分成上下几层，互不重叠的保持一层。 */
export function stackItems(items) {
  const placed = []
  let group = []
  let groupEnd = -Infinity
  let ends = []
  const flush = () => { for (const entry of group) placed.push({ ...entry, levels: ends.length }) }
  for (const item of items) {
    if (item.point) { placed.push({ item, level: 0, levels: 1 }); continue }
    if (item.start >= groupEnd) { flush(); group = []; ends = [] }
    let level = ends.findIndex(value => value <= item.start)
    if (level < 0) level = ends.length
    ends[level] = item.end
    group.push({ item, level })
    groupEnd = Math.max(groupEnd, item.end)
  }
  flush()
  return placed
}

export function inRange(item, from, to) {
  return item.start === item.end ? item.start >= from && item.start <= to : item.start < to && item.end > from
}
