<script setup>
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { init, use } from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { GridComponent, TooltipComponent } from 'echarts/components'
import { SVGRenderer } from 'echarts/renderers'
import { formatMetric, formatTick } from '@/utils/modelPerformance'
import { cssColor } from '@/utils/theme'

use([LineChart, GridComponent, TooltipComponent, SVGRenderer])
const props = defineProps({
  metric: { type: Object, required: true },
  labels: { type: Array, required: true },
  lines: { type: Array, required: true },
  colors: { type: Object, required: true },
})
const element = ref(null)
let chart, observer

function tooltip(items) {
  const rows = items.filter((item) => item.data?.samples)
    .map((item) => `${item.marker} ${item.seriesName}  ${formatMetric(props.metric.unit, item.data.value)}（${item.data.samples} 次）`)
  return rows.length ? [items[0].axisValueLabel, ...rows].join('\n') : ''
}

function option() {
  const muted = cssColor('muted')
  const percent = props.metric.unit === 'percent'
  return {
    animation: false,
    grid: { left: 4, right: 12, top: 12, bottom: 4, containLabel: true },
    tooltip: { trigger: 'axis', confine: true, renderMode: 'richText', formatter: tooltip,
      backgroundColor: cssColor('panel'), borderColor: cssColor('line-strong'),
      textStyle: { color: cssColor('text'), fontSize: 12 }, axisPointer: { lineStyle: { color: cssColor('line-strong') } } },
    xAxis: { type: 'category', data: props.labels, boundaryGap: false, axisTick: { show: false },
      axisLine: { lineStyle: { color: cssColor('line-strong') } }, axisLabel: { color: muted, fontSize: 11, hideOverlap: true } },
    yAxis: { type: 'value', min: 0, max: percent ? 1 : undefined, interval: percent ? 0.25 : undefined, splitNumber: 4,
      splitLine: { lineStyle: { color: cssColor('line') } },
      axisLabel: { color: muted, fontSize: 11, formatter: (value) => formatTick(props.metric.unit, value) } },
    // 前后都没有数据的点连不成线，所以始终显示圆点。
    series: props.lines.map((line) => ({
      name: line.model, type: 'line', data: line.points.map((point) => point || { value: null }), connectNulls: false,
      symbol: 'circle', symbolSize: 6, lineStyle: { width: 2 }, itemStyle: { color: props.colors[line.model] } })),
  }
}

function render() {
  if (!element.value?.clientWidth) return
  chart ||= init(element.value, null, { renderer: 'svg' })
  chart.setOption(option(), true)
}

watch(() => [props.metric, props.labels, props.lines, props.colors], render)
onMounted(() => {
  render()
  observer = new ResizeObserver(() => { if (chart) chart.resize(); else render() })
  observer.observe(element.value)
})
onBeforeUnmount(() => { observer?.disconnect(); chart?.dispose() })
</script>

<template>
  <section class="metric-card">
    <header><h2>{{ metric.label }}</h2><span>{{ metric.better === 'higher' ? '越高越好' : '越低越好' }}</span></header>
    <p>{{ metric.description }}</p>
    <ul v-if="lines.length > 1" class="metric-legend">
      <li v-for="line in lines" :key="line.model"><i :style="{ background: colors[line.model] }" />{{ line.model }}</li>
    </ul>
    <div class="metric-plot">
      <div ref="element" class="metric-canvas" role="img" :aria-label="`${metric.label}趋势，数值见下方表格`" />
      <div v-if="!lines.length" class="metric-empty">这段时间没有这项数据</div>
    </div>
  </section>
</template>

<style scoped>
.metric-card { min-width: 0; padding: 20px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius-md); }
header { display: flex; align-items: baseline; justify-content: space-between; gap: 12px; }
h2 { margin: 0; font-size: 15px; font-weight: 600; }
header span, p { color: var(--muted); font-size: 12px; }
p { margin: 4px 0 12px; line-height: 1.6; }
.metric-legend { display: flex; flex-wrap: wrap; gap: 6px 14px; margin: 0 0 8px; padding: 0; list-style: none; color: var(--text); font-size: 12px; }
.metric-legend li { display: inline-flex; align-items: center; gap: 6px; min-width: 0; overflow-wrap: anywhere; }
.metric-legend i { flex-shrink: 0; width: 10px; height: 10px; border-radius: 3px; }
.metric-plot { position: relative; }
.metric-canvas { width: 100%; height: 240px; }
.metric-empty { position: absolute; inset: 0; display: grid; place-items: center; background: var(--panel); color: var(--muted); font-size: 13px; }
</style>
