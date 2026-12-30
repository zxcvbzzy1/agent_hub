<script setup>
import { computed, reactive, ref } from 'vue'
import { LoadingOutlined } from '@ant-design/icons-vue'
import { useRunTrace } from '@/composables/useRunTrace'
import { useTraceRange } from '@/composables/useTraceRange'
import { useAgentStore } from '@/stores/agents'
import { isActive } from '@/utils/runs'
import { traceKinds } from '@/utils/runTrace'
import { clock, createScale, duration, findFolds, inRange } from '@/utils/traceScale'
import TraceChart from './TraceChart.vue'
import TraceEvents from './TraceEvents.vue'

// 一次任务的轨迹：上面选时间，下面看这段时间里的事件。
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

const folds = computed(() => findFolds(trace.value.items, trace.value.end))
const scale = computed(() => createScale(trace.value.end, folds.value))
const range = useTraceRange(scale, computed(() => trace.value.end), pick)

const team = computed(() => trace.value.agents.length > 1)
const agentNames = computed(() => new Map(trace.value.agents.map(agent => {
  const card = props.run.agents?.find(item => item.agent_id === agent.id)
  return [agent.id, agents.name(agent.id, card?.agent_name || agent.name)]
})))
const lanes = computed(() => team.value
  ? trace.value.agents.map(agent => ({ id: agent.id, field: 'agentId', name: agentNames.value.get(agent.id),
    on: !pickedAgent.value || pickedAgent.value === agent.id, picked: pickedAgent.value === agent.id,
    hint: `${agentNames.value.has(agent.parentId) ? `由 ${agentNames.value.get(agent.parentId)} 请来参与。` : ''}点击只看这个智能体，再点一次取消` }))
  : traceKinds.map(kind => ({ id: kind, field: 'kind', name: kindNames[kind], on: !hidden.has(kind), hint: '显示或隐藏这一类' })))

function visible(item) {
  return !hidden.has(item.kind) && (!onlyFailed.value || item.failed) && (!team.value || !pickedAgent.value || item.agentId === pickedAgent.value)
}
const shown = computed(() => trace.value.items.filter(item => visible(item) && inRange(item, range.from.value, range.to.value)))
const chips = computed(() => traceKinds.map(kind => ({ kind, name: kindNames[kind], count: trace.value.items.filter(item => item.kind === kind).length })).filter(chip => chip.count))
const failures = computed(() => trace.value.items.filter(item => item.failed).length)

function toggleKind(kind) { if (!hidden.delete(kind)) hidden.add(kind) }
function toggleLane(id) {
  if (team.value) pickedAgent.value = pickedAgent.value === id ? '' : id
  else toggleKind(id)
}
function pick(id) {
  range.select(trace.value.items.find(item => item.id === id))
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
      <TraceChart :trace="trace" :lanes="lanes" :scale="scale" :folds="folds" :range="range" :visible="visible" :hovered="hovered" :active="active"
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
      <TraceEvents ref="events" :items="shown" :origin="trace.origin" :agent-name="team && !pickedAgent ? id => agentNames.get(id) : null" :hovered="hovered" @hover="hovered = $event" />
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
