<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { axisTicks, clamp, clock, duration, stackItems } from '@/utils/traceScale'

// 横向时间线。每行是一类事件或一个智能体，拖动可以选中一段时间。
const props = defineProps({
  trace: { type: Object, required: true }, lanes: { type: Array, required: true },
  scale: { type: Object, required: true }, folds: { type: Array, required: true }, range: { type: Object, required: true },
  visible: { type: Function, required: true }, hovered: { type: String, default: '' }, live: Boolean,
})
const emit = defineEmits(['toggle-lane', 'hover'])

const TOP = 16
const AXIS = 22
const ROW = 34
const plot = ref(null)
const width = ref(900)
let observer
onMounted(() => {
  observer = new ResizeObserver(([entry]) => { width.value = entry.contentRect.width || width.value })
  observer.observe(plot.value)
})
onBeforeUnmount(() => observer?.disconnect())

const percent = value => `${(value * 100).toFixed(3)}%`
const textWidth = text => [...text].reduce((sum, char) => sum + (char > '~' ? 11 : 6.8), 12)

const rows = computed(() => {
  let top = TOP
  return props.lanes.map(lane => {
    const stacked = stackItems(props.trace.items.filter(item => item[lane.field] === lane.id))
    const levels = Math.max(1, ...stacked.map(entry => entry.levels))
    const row = { lane, stacked, top, height: levels < 3 ? ROW : 12 + levels * 11 }
    top += row.height
    return row
  })
})
const height = computed(() => rows.value.reduce((sum, row) => sum + row.height, TOP + AXIS))

function bar(item, level, levels, top) {
  const left = props.scale.position(item.start)
  if (item.point) return { left: percent(left), top: `${top + 12}px` }
  const size = props.scale.position(item.end) - left
  const thin = levels > 1
  return { left: `min(${percent(left)}, calc(100% - 3px))`, width: `max(3px, calc(${percent(size)} - 2px))`, top: `${top + 7 + (thin ? level * 11 : 0)}px`, height: thin ? '9px' : '20px' }
}
const bars = computed(() => rows.value.flatMap(row => row.stacked.map(({ item, level, levels }) => {
  const text = item.failed ? `× ${item.title}` : item.title
  const room = (props.scale.position(item.end) - props.scale.position(item.start)) * width.value - 2
  return { item, style: bar(item, level, levels, row.top), label: levels === 1 && !item.point && room > textWidth(text) ? text : '' }
})))
const ticks = computed(() => axisTicks(props.scale, props.trace, props.folds, width.value))
const bands = computed(() => props.folds.map(fold => {
  const left = props.scale.position(fold.from)
  const right = props.scale.position(fold.to)
  const time = duration(fold.to - fold.from)
  const text = `${fold.waiting ? '等待' : '空闲'} ${time}`
  // 旁边的刻度会让开，文字可以比压缩段宽一点。两端的刻度不会让开，要避开它们。
  const from = Math.max(left * width.value - 24, textWidth(clock(props.trace.start)) - 8)
  const to = Math.min(right * width.value + 24, width.value - textWidth(props.live ? '现在' : clock(props.trace.end)) + 8)
  const label = [`${text}，已压缩`, text, time].find(value => to - from > textWidth(value)) || ''
  return { left, width: right - left, title: `${text}，已压缩`, label, center: (from + to) / 2 - left * width.value }
}))
const tip = computed(() => {
  const row = rows.value.find(value => value.stacked.some(entry => entry.item.id === props.hovered))
  const item = row?.stacked.find(entry => entry.item.id === props.hovered).item
  if (!item) return null
  const middle = (props.scale.position(item.start) + props.scale.position(item.end)) / 2
  const time = item.point ? clock(item.start) : item.live ? `${clock(item.start)} 开始，已 ${duration(item.end - item.start)}`
    : `${clock(item.start)} – ${clock(item.end)}，${duration(item.end - item.start)}`
  return { title: [item.title, item.brief].filter(Boolean).join(' · '), time,
    style: { left: percent(middle), top: `${row.top + row.height}px`, transform: `translateX(-${clamp(middle * 100, 6, 94)}%)` } }
})
function hover(event) {
  if (!event.buttons) emit('hover', event.target.closest('[data-item]')?.dataset.item || '')
}
</script>

<template>
  <div class="trace-chart">
    <div class="trace-lanes" :style="{ paddingTop: `${TOP}px` }">
      <button v-for="row in rows" :key="row.lane.id" type="button" class="trace-lane" :class="{ off: row.lane.on === false }"
        :style="{ height: `${row.height}px` }" :aria-pressed="row.lane.on" :title="row.lane.hint" @click="$emit('toggle-lane', row.lane.id)">
        <span>{{ row.lane.name }}</span>
      </button>
    </div>
    <div ref="plot" class="trace-plot" :style="{ height: `${height}px` }" @pointerdown="range.press($event, plot)" @pointermove="hover" @pointerleave="$emit('hover', '')">
      <div v-for="row in rows" :key="row.lane.id" class="trace-row" :style="{ top: `${row.top}px`, height: `${row.height}px` }" />
      <div v-for="band in bands" :key="band.left" class="trace-band" :title="band.title" :style="{ left: percent(band.left), width: percent(band.width) }"><span :style="{ left: `${band.center}px` }">{{ band.label }}</span></div>
      <div v-for="(tick, index) in ticks" :key="tick.time" class="trace-tick" :class="{ first: !index, last: index === ticks.length - 1 }" :style="{ left: percent(tick.left) }">
        <span>{{ live && index === ticks.length - 1 ? '现在' : clock(tick.time) }}</span>
      </div>
      <div v-for="entry in bars" :key="entry.item.id" class="trace-bar" :data-item="entry.item.id" :style="entry.style"
        :class="[`trace-${entry.item.failed ? 'failed' : entry.item.kind}`, { point: entry.item.point, labelled: entry.label, faded: !visible(entry.item), hovered: hovered === entry.item.id }]">{{ entry.label }}</div>
      <div class="trace-veil" :style="{ left: 0, width: percent(range.left.value) }" />
      <div class="trace-veil" :style="{ left: percent(range.right.value), right: 0 }" />
      <div class="trace-selection" :style="{ left: percent(range.left.value), width: percent(range.right.value - range.left.value) }">
        <div class="trace-move" data-grip="move" title="拖动可以平移选中的时间"><span /></div>
      </div>
      <button v-for="side in ['left', 'right']" :key="side" type="button" class="trace-grip" :data-grip="side" :style="{ left: percent(range[side].value) }"
        :aria-label="`选中的${side === 'left' ? '开始' : '结束'}时间 ${clock(side === 'left' ? range.from.value : range.to.value)}，按左右方向键调整`"
        @keydown="range.nudge(side, $event)"><span /></button>
      <div v-if="tip" class="trace-tip" :style="tip.style"><strong>{{ tip.title }}</strong><span>{{ tip.time }}</span></div>
    </div>
  </div>
</template>

<style scoped>
.trace-chart { display: flex; flex: none; max-height: 42vh; overflow-x: hidden; overflow-y: auto; padding: 12px 32px 10px 24px; background: var(--panel-soft); }
.trace-lanes { flex: none; width: 96px; }
.trace-lane { display: flex; align-items: center; width: 100%; padding: 0 10px 0 0; border: 0; background: transparent; color: var(--text); font-size: 12px; text-align: left; cursor: pointer; }
.trace-lane span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.trace-lane:hover { text-decoration: underline; text-underline-offset: 3px; }
.trace-lane.off { color: var(--muted); }
.trace-plot { position: relative; flex: 1; min-width: 0; cursor: crosshair; touch-action: pan-y; user-select: none; }
.trace-row { position: absolute; right: 0; left: 0; border-bottom: 1px solid var(--line); }
.trace-band { position: absolute; top: 16px; bottom: 22px; background: var(--hover); }
.trace-band span, .trace-tick span { position: absolute; top: calc(100% + 4px); left: 50%; transform: translateX(-50%); color: var(--muted); font-size: 11px; line-height: 16px; white-space: nowrap; font-variant-numeric: tabular-nums; }
.trace-tick { position: absolute; top: 16px; bottom: 22px; width: 1px; background: var(--line); }
.trace-tick.first span { left: 0; transform: none; }
.trace-tick.last span { left: 0; transform: translateX(-100%); }
.trace-bar { position: absolute; overflow: hidden; border-radius: 4px; background: var(--trace-color); color: var(--trace-ink); font-size: 11px; font-weight: 500; line-height: 20px; white-space: nowrap; cursor: pointer; }
.trace-bar.labelled { padding: 0 5px; }
.trace-bar.point { width: 10px; height: 10px; margin-left: -5px; border-radius: 50%; }
.trace-bar.faded { opacity: 0.18; }
.trace-bar.hovered { box-shadow: 0 0 0 2px var(--panel), 0 0 0 3.5px var(--accent); }
.trace-veil { position: absolute; top: 16px; bottom: 22px; background: var(--panel-soft); opacity: 0.72; pointer-events: none; }
.trace-selection { position: absolute; top: 15px; bottom: 21px; border: 1px solid var(--accent); border-radius: 4px; pointer-events: none; }
.trace-move { position: absolute; right: 0; bottom: 100%; left: 0; display: grid; place-items: center; height: 15px; cursor: grab; pointer-events: auto; touch-action: none; }
.trace-move span { width: 28px; max-width: 80%; height: 4px; border-radius: 2px; background: var(--chart-other); }
.trace-grip { position: absolute; top: 15px; bottom: 21px; width: 16px; margin-left: -8px; padding: 0; border: 0; background: transparent; cursor: ew-resize; touch-action: none; }
.trace-grip span { display: block; width: 8px; height: 26px; margin: 0 auto; border: 1.5px solid var(--panel); border-radius: 4px; background: var(--accent); }
.trace-grip:focus-visible { outline: none; }
.trace-grip:focus-visible span { outline: 2px solid var(--accent); outline-offset: 2px; }
.trace-tip { position: absolute; z-index: 2; max-width: min(320px, 90%); padding: 7px 10px; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); background: var(--panel); box-shadow: var(--shadow-sm); font-size: 12px; white-space: nowrap; pointer-events: none; }
.trace-tip strong { display: block; overflow: hidden; font-weight: 600; text-overflow: ellipsis; }
.trace-tip span { color: var(--muted); font-variant-numeric: tabular-nums; }
@media (max-width: 760px) {
  .trace-chart { padding: 10px 20px 8px 16px; }
  .trace-lanes { width: 60px; }
}
</style>
