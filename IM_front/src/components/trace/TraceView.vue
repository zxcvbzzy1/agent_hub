<script setup>
import { computed, reactive, ref, watch } from 'vue'
import { LoadingOutlined } from '@ant-design/icons-vue'
import { useRunTrace } from '@/composables/useRunTrace'
import { useTraceRange } from '@/composables/useTraceRange'
import { useAgentStore } from '@/stores/agents'
import { isActive } from '@/utils/runs'
import { agentTrace, traceKinds } from '@/utils/runTrace'
import { clock, createScale, duration, findFolds, inRange } from '@/utils/traceScale'
import TraceAgents from './TraceAgents.vue'
import TraceChart from './TraceChart.vue'
import TraceEvents from './TraceEvents.vue'

// 一次任务的轨迹：先选智能体，再在时间线上选时间，下面是这段时间里的事件。
const props = defineProps({ run: { type: Object, required: true }, agentId: { type: String, default: '' } })
const agents = useAgentStore()
const active = computed(() => isActive(props.run))
const { trace, status, loading, reload } = useRunTrace(() => props.run.run_id, () => props.run.lead_agent_id, () => active.value)

const kindNames = { model: '模型', tool: '工具', wait: '等你处理', other: '产物和其他' }
const hidden = reactive(new Set())
const onlyFailed = ref(false)
const pickedAgent = ref(props.agentId)
const hovered = ref('')
const events = ref(null)

// 从智能体卡片打开时，它可能还没有步骤，也要能选中。
const members = computed(() => {
  const list = trace.value.agents
  return !pickedAgent.value || list.some(agent => agent.id === pickedAgent.value) ? list : [...list, { id: pickedAgent.value, name: '', parentId: '' }]
})
const team = computed(() => members.value.length > 1)
const single = computed(() => !team.value || Boolean(pickedAgent.value))
const names = computed(() => new Map(members.value.map(agent => {
  const card = props.run.agents?.find(item => item.agent_id === agent.id)
  return [agent.id, agents.name(agent.id, card?.agent_name || agent.name)]
})))
const tabs = computed(() => members.value.map(agent => ({ id: agent.id, name: names.value.get(agent.id),
  count: trace.value.items.filter(item => item.agentId === agent.id).length,
  hint: names.value.has(agent.parentId) ? `由 ${names.value.get(agent.parentId)} 请来参与` : '' })))

const view = computed(() => team.value && pickedAgent.value ? agentTrace(trace.value, pickedAgent.value) : trace.value)
const folds = computed(() => findFolds(view.value.items, view.value))
const scale = computed(() => createScale(view.value, folds.value))
const range = useTraceRange(scale, view, pick)
watch(pickedAgent, () => { range.reset(); hovered.value = ''; onlyFailed.value = false })

// 看全部时每行是一个智能体，只看一个时每行是一类事件。
const lanes = computed(() => single.value
  ? traceKinds.map(kind => ({ id: kind, field: 'kind', name: kindNames[kind], on: !hidden.has(kind), hint: '显示或隐藏这一类' }))
  : tabs.value.map(tab => ({ id: tab.id, field: 'agentId', name: tab.name, hint: `只看 ${tab.name} 的轨迹` })))

const visible = item => !hidden.has(item.kind) && (!onlyFailed.value || item.failed)
const shown = computed(() => view.value.items.filter(item => visible(item) && inRange(item, range.from.value, range.to.value)))
const chips = computed(() => traceKinds.map(kind => ({ kind, name: kindNames[kind], count: view.value.items.filter(item => item.kind === kind).length })).filter(chip => chip.count))
const failures = computed(() => view.value.items.filter(item => item.failed).length)

function toggleKind(kind) { if (!hidden.delete(kind)) hidden.add(kind) }
function toggleLane(id) {
  if (single.value) toggleKind(id)
  else pickedAgent.value = id
}
function pick(id) {
  range.select(view.value.items.find(item => item.id === id))
  events.value?.reveal(id)
}
</script>

<template>
  <div class="trace-view">
    <div v-if="status === 'reconnecting'" class="trace-note" role="status">连接已断开，正在重新连接…</div>
    <div v-if="status === 'failed'" class="trace-empty"><a-button @click="reload">轨迹加载失败，重试</a-button></div>
    <div v-else-if="!trace.items.length" class="trace-empty" role="status">
      <template v-if="loading"><LoadingOutlined spin /> 正在加载轨迹…</template>
      <template v-else>{{ active ? '等待开始…' : '没有可显示的步骤' }}</template>
    </div>
    <template v-else>
      <TraceAgents v-if="team" v-model:picked="pickedAgent" :tabs="tabs" />
      <div v-if="!view.items.length" class="trace-empty" role="status">{{ active ? '这个智能体还没有开始' : '这个智能体没有可显示的步骤' }}</div>
      <template v-else>
        <TraceChart :trace="view" :lanes="lanes" :scale="scale" :folds="folds" :range="range" :visible="visible" :hovered="hovered" :live="active && view.end === trace.end"
          @toggle-lane="toggleLane" @hover="hovered = $event" />
        <div class="trace-filters">
          <p role="status"><strong>{{ range.full.value ? '全部时间' : `${clock(range.from.value)} – ${clock(range.to.value)}` }}</strong>
            <span v-if="!range.full.value"> · {{ duration(range.to.value - range.from.value) }}</span><span> · {{ shown.length }} 个事件</span></p>
          <a-button v-if="!range.full.value" size="small" @click="range.reset()">显示全部时间</a-button>
          <div class="trace-chips">
            <button v-for="chip in chips" :key="chip.kind" type="button" class="trace-chip" :class="{ on: !hidden.has(chip.kind) }" :aria-pressed="!hidden.has(chip.kind)" @click="toggleKind(chip.kind)">
              <i class="trace-mark" :class="`trace-${chip.kind}`" />{{ chip.name }} {{ chip.count }}
            </button>
            <button v-if="failures" type="button" class="trace-chip" :class="{ on: onlyFailed }" :aria-pressed="onlyFailed" @click="onlyFailed = !onlyFailed">
              <i class="trace-mark trace-failed" />只看失败 {{ failures }}
            </button>
          </div>
        </div>
        <TraceEvents ref="events" :key="pickedAgent" :items="shown" :origin="trace.origin" :agent-name="single ? null : id => names.get(id)" :hovered="hovered" @hover="hovered = $event" />
      </template>
    </template>
  </div>
</template>

<style scoped>
.trace-view { display: flex; flex: 1; flex-direction: column; min-height: 0; }
.trace-note { padding: 8px 24px; background: var(--warning-soft); color: var(--warning); font-size: 12px; }
.trace-empty { display: grid; flex: 1; grid-auto-flow: column; place-content: center; gap: 8px; color: var(--muted); }
.trace-filters { display: flex; flex: none; flex-wrap: wrap; gap: 8px 12px; align-items: center; padding: 10px 24px; border-top: 1px solid var(--line); border-bottom: 1px solid var(--line); }
.trace-filters p { margin: 0; font-variant-numeric: tabular-nums; }
.trace-filters strong { font-weight: 600; }
.trace-filters p span { color: var(--muted); }
.trace-filters :deep(.ant-btn) { font-size: 12px; }
.trace-chips { display: flex; flex-wrap: wrap; gap: 6px; margin-left: auto; }
.trace-chip { display: inline-flex; align-items: center; gap: 6px; height: 28px; padding: 0 10px; border: 1px solid var(--line-strong); border-radius: var(--radius-sm); background: var(--panel); color: var(--muted); font-size: 12px; cursor: pointer; }
.trace-chip.on { border-color: transparent; background: var(--accent-soft); color: var(--text); }
.trace-chip:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
@media (max-width: 760px) {
  .trace-filters { padding: 10px 16px; }
  .trace-chips { margin-left: 0; }
}
</style>
