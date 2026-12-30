<script setup>
import { nextTick, ref } from 'vue'
import { RightOutlined } from '@ant-design/icons-vue'
import { formatDateTime } from '@/utils/messages'
import { clock, duration } from '@/utils/traceScale'

// 选中时间段里的事件。点击一行展开完整内容。
defineProps({
  items: { type: Array, required: true }, origin: { type: Number, required: true },
  agentName: { type: Function, default: null }, hovered: { type: String, default: '' },
})
defineEmits(['hover'])
const opened = ref(new Set())
const list = ref(null)
function toggle(id) { if (!opened.value.delete(id)) opened.value.add(id) }
function reveal(id) {
  opened.value.add(id)
  nextTick(() => list.value?.querySelector(`[data-event="${CSS.escape(id)}"]`)?.scrollIntoView({ block: 'nearest' }))
}
defineExpose({ reveal })
</script>

<template>
  <div ref="list" class="trace-events">
    <article v-for="item in items" :key="item.id" class="trace-event" :class="{ open: opened.has(item.id), hovered: hovered === item.id }" :data-event="item.id">
      <button type="button" class="trace-event-head" :aria-expanded="opened.has(item.id)" @click="toggle(item.id)" @mouseenter="$emit('hover', item.id)" @mouseleave="$emit('hover', '')">
        <time :title="formatDateTime(origin + item.start)">{{ clock(item.start) }}</time>
        <i class="trace-mark" :class="[`trace-${item.failed ? 'failed' : item.kind}`, { point: item.point }]" aria-hidden="true" />
        <span class="trace-event-text">
          <strong>{{ item.title }}</strong>
          <a-tag v-if="item.failed" color="error">失败</a-tag>
          <a-tag v-else-if="item.live" color="processing">{{ item.kind === 'wait' ? '等待中' : '执行中' }}</a-tag>
          <span>{{ [agentName?.(item.agentId), item.brief].filter(Boolean).join(' · ') }}</span>
        </span>
        <span class="trace-event-time">{{ item.point ? '' : `${item.live ? '已 ' : ''}${duration(item.end - item.start)}` }}</span>
        <RightOutlined class="trace-event-chevron" />
      </button>
      <div v-if="opened.has(item.id)" class="trace-event-body">
        <div v-for="(part, index) in item.parts" :key="index">
          <small v-if="part.label && (part.code || item.parts.length > 1)">{{ part.label }}</small>
          <pre :class="{ code: part.code }">{{ part.text }}</pre>
        </div>
        <small v-if="!item.parts.length">没有更多内容</small>
      </div>
    </article>
    <p v-if="!items.length" class="trace-events-empty">这段时间没有符合条件的事件</p>
  </div>
</template>

<style scoped>
.trace-events { flex: 1; min-height: 0; overflow-y: auto; padding: 0 16px 20px; }
.trace-event { border-bottom: 1px solid var(--line); content-visibility: auto; contain-intrinsic-size: auto 42px; }
.trace-event.open, .trace-event.hovered { background: var(--panel-soft); }
.trace-event-head { display: grid; grid-template-columns: 56px 10px minmax(0, 1fr) auto 12px; gap: 12px; align-items: center; width: 100%; padding: 10px 8px; border: 0; background: transparent; color: inherit; text-align: left; cursor: pointer; }
.trace-event-head:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.trace-event-head time, .trace-event-time { color: var(--muted); font-size: 12px; white-space: nowrap; font-variant-numeric: tabular-nums; }
.trace-event-text { display: flex; align-items: baseline; gap: 10px; min-width: 0; }
.trace-event-text strong { flex: 0 1 auto; min-width: 0; overflow: hidden; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.trace-event-text :deep(.ant-tag) { flex: none; margin: 0; }
.trace-event-text > span:last-child { flex: 1 1 0; min-width: 0; overflow: hidden; color: var(--muted); text-overflow: ellipsis; white-space: nowrap; }
.trace-event-chevron { color: var(--muted); font-size: 12px; transition: transform 0.18s ease; }
.trace-event.open .trace-event-chevron { transform: rotate(90deg); }
.trace-event-body { display: grid; gap: 10px; padding: 0 32px 16px 98px; }
.trace-event-body small { display: block; margin-bottom: 4px; color: var(--muted); font-size: 12px; }
.trace-event-body pre { max-height: 320px; margin: 0; overflow: auto; color: var(--text); font: inherit; font-size: 13px; line-height: 1.65; white-space: pre-wrap; overflow-wrap: anywhere; }
.trace-event-body pre.code { padding: 10px 12px; border-radius: var(--radius-sm); background: var(--hover); font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 12px; }
.trace-events-empty { margin: 40px 0; color: var(--muted); text-align: center; }
@media (max-width: 760px) {
  .trace-events { padding: 0 8px 16px; }
  .trace-event-head { grid-template-columns: 38px 10px minmax(0, 1fr) auto 12px; gap: 8px; }
  .trace-event-body { padding: 0 8px 14px; }
}
</style>
