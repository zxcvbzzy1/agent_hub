<script setup>
import { computed } from 'vue'
import { AlignLeftOutlined, StopOutlined } from '@ant-design/icons-vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { callKey } from '@/utils/llmCalls'
import { formatTime } from '@/utils/messages'
import { hasTeam, isActive, leadCard, runElapsed, runStatusLabel, runSummary, runTitle, statusColor } from '@/utils/runs'
import { duration } from '@/utils/traceScale'
import RunAvatars from './RunAvatars.vue'

// 一次任务。点击后在弹窗里查看轨迹。
const props = defineProps({ run: { type: Object, required: true } })
defineEmits(['open', 'cancel'])
const agents = useAgentStore()
const chat = useChatStore()

const active = computed(() => isActive(props.run))
const summary = computed(() => {
  const elapsed = runElapsed(props.run)
  if (props.run.status === 'finished' && elapsed) return `用时 ${duration(elapsed)}`
  const call = !hasTeam(props.run) && active.value && chat.calls[callKey(props.run.run_id, leadCard(props.run).agent_id)]
  return (!props.run.cancel_requested && call?.label) || runSummary(props.run)
})
</script>

<template>
  <article class="trace-card">
    <button type="button" class="trace-summary" aria-haspopup="dialog" @click="$emit('open', run)">
      <RunAvatars :run="run" />
      <span class="trace-main">
        <strong>{{ runTitle(run, agents.name) }}</strong>
        <span><span role="status" aria-live="polite" :title="summary">{{ summary }}</span> · {{ formatTime(run.created_at) }}</span>
      </span>
      <a-tag v-if="run.mode === 'plan'">计划</a-tag>
      <a-tag :color="statusColor(run.status)">{{ runStatusLabel(run.status) }}</a-tag>
      <span class="trace-open">查看轨迹 <AlignLeftOutlined /></span>
    </button>
    <a-button v-if="active && !run.cancel_requested" danger type="text" aria-label="取消任务" title="取消任务" @click="$emit('cancel', run)">
      <template #icon><StopOutlined /></template>
    </a-button>
  </article>
</template>
