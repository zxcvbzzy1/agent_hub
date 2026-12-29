<script setup>
import { computed } from 'vue'
import { RightOutlined, StopOutlined } from '@ant-design/icons-vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useChatItemState, useTimelineActivity } from '@/composables/useChatPage'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { callKey } from '@/utils/llmCalls'
import { formatTime } from '@/utils/messages'
import { hasTeam, isActive, leadCard, runStatusLabel, runSummary, statusColor } from '@/utils/runs'
import AgentCards from './AgentCards.vue'
import AgentFlow from './AgentFlow.vue'

// 一次任务。只有主智能体工作时展开就是它的流程；其他智能体参与后展开是卡片。
const props = defineProps({ run: { type: Object, required: true } })
defineEmits(['select-agent', 'cancel'])
const agents = useAgentStore()
const chat = useChatStore()
const { state } = useChatItemState('run', () => ({ open: false }))
useTimelineActivity(() => state.open)
const id = `run-${props.run.run_id}`

const active = computed(() => isActive(props.run))
const lead = computed(() => leadCard(props.run))
const team = computed(() => hasTeam(props.run))
const name = computed(() => agents.name(lead.value.agent_id, lead.value.agent_name))
const summary = computed(() => {
  const call = !team.value && active.value && chat.calls[callKey(props.run.run_id, lead.value.agent_id)]
  return (!props.run.cancel_requested && call?.label) || runSummary(props.run)
})
</script>

<template>
  <article class="trace-card" :class="{ open: state.open }">
    <div class="trace-summary-wrap">
      <button class="trace-summary" :aria-expanded="state.open" :aria-controls="id" @click="state.open = !state.open">
        <span class="trace-rail"></span>
        <UserAvatar class="trace-avatar" :src="agents.avatar(lead.agent_id)" :name="name" :size="34" />
        <div class="trace-main">
          <strong>{{ name }}{{ team ? ` 和另外 ${run.agents.length - 1} 个智能体` : '' }}</strong>
          <span role="status" aria-live="polite" :title="summary">{{ summary }}</span>
        </div>
        <div class="trace-stats">
          <a-tag v-if="run.mode === 'plan'" color="purple">计划</a-tag>
          <a-tag :color="statusColor(run.status)">{{ runStatusLabel(run.status) }}</a-tag>
          <small>{{ formatTime(run.created_at) }}</small>
        </div>
        <span aria-hidden="true"></span>
        <RightOutlined class="trace-chevron" />
      </button>
      <a-button v-if="active && !run.cancel_requested" class="trace-stop" danger type="text" size="small" aria-label="取消任务" title="取消任务" @click="$emit('cancel', run)">
        <template #icon><StopOutlined /></template>
      </a-button>
    </div>
    <div v-if="state.open" :id="id" class="trace-expanded">
      <AgentCards v-if="team" :run="run" @select="card => $emit('select-agent', run, card)" />
      <AgentFlow v-else :run-id="run.run_id" :agent-id="lead.agent_id" :active="active" />
    </div>
  </article>
</template>

<style scoped>
.trace-summary-wrap { position: relative; }
.trace-stop { position: absolute; right: 40px; top: 50%; transform: translateY(-50%); }
@media (max-width: 760px) { .trace-stop { right: 38px; top: 27px; } }
</style>
