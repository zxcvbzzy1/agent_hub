// 把性能接口的结果整理成图表和表格需要的格式。指标由接口给出，这里不写死指标名称。
export const RANGE_OPTIONS = [
  { value: '24h', label: '24 小时' }, { value: '7d', label: '7 天' }, { value: '30d', label: '30 天' },
]
export const NO_DATA = '无数据'
const DAY = 24 * 3600

export function formatMetric(unit, value) {
  if (!Number.isFinite(value)) return NO_DATA
  if (unit === 'percent') return `${(value * 100).toFixed(1)}%`
  return value < 1000 ? `${Math.round(value)} 毫秒` : `${(value / 1000).toFixed(1)} 秒`
}

/** 坐标轴的刻度比表格简短。 */
export function formatTick(unit, value) {
  if (unit === 'percent') return `${Math.round(value * 100)}%`
  return value === 0 ? '0' : `${Number((value / 1000).toFixed(2))} 秒`
}

const pad = (value) => String(value).padStart(2, '0')

export function formatBucket(seconds, bucketSeconds, span) {
  const time = new Date(seconds * 1000)
  const date = `${pad(time.getMonth() + 1)}-${pad(time.getDate())}`
  const clock = `${pad(time.getHours())}:${pad(time.getMinutes())}`
  if (bucketSeconds >= DAY) return date
  return span <= DAY ? clock : `${date} ${clock}`
}

function buckets(report) {
  const count = Math.round((report.end - report.start) / report.bucket_seconds)
  return Array.from({ length: count }, (_, index) => report.start + index * report.bucket_seconds)
}

export function bucketLabels(report) {
  return buckets(report).map((start) => formatBucket(start, report.bucket_seconds, report.end - report.start))
}

/**
 * 颜色跟着模型走，筛选、刷新和切换时间范围后不变，previous 是上一次的结果。
 * 调用最多的几个模型使用分类色，其余的统一使用 other。
 */
export function modelColors(models, palette, other, previous = {}) {
  const colors = Object.fromEntries(models.map(({ model }) => [model, other]))
  const charted = models.slice(0, palette.length).map(({ model }) => model)
  const kept = charted.filter((model) => palette.includes(previous[model]))
  for (const model of kept) colors[model] = previous[model]
  const free = palette.filter((color) => !kept.some((model) => colors[model] === color))
  for (const model of charted) if (!kept.includes(model)) colors[model] = free.shift()
  return colors
}

/** 没有筛选时只画调用最多的几个模型，其余的仍在表格里。 */
export function visibleModels(models, selected, limit) {
  if (selected) return models.filter((item) => item.model === selected)
  return models.slice(0, limit)
}

/** 每个模型一条线。没有样本的时间段为 null，图上断开，不当作 0。 */
export function metricLines(report, metricKey, models) {
  const starts = buckets(report)
  return models.flatMap(({ model }) => {
    const series = report.series.find((item) => item.metric === metricKey && item.model === model)
    if (!series) return []
    const points = new Map(series.points.map((point) => [point.start, point]))
    return [{ model, points: starts.map((start) => points.get(start) || null) }]
  })
}
