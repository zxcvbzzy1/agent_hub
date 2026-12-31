<script setup>
import { computed } from 'vue'
import { ExportOutlined, StopOutlined } from '@ant-design/icons-vue'
import RunAvatars from '@/components/chat/RunAvatars.vue'
import { exportTarget } from '@/composables/useTrainingExport'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { formatDateTime } from '@/utils/messages'
import { isActive, runElapsed, runStatusLabel, runTitle, statusColor } from '@/utils/runs'
import { duration } from '@/utils/traceScale'
import TraceView from './TraceView.vue'

// target: { runId, agentId }。带 agentId 时先只看这个智能体。
const target = defineModel('target', { type: Object, default: null })
defineEmits(['cancel'])
const agents = useAgentStore()
const chat = useChatStore()
const run = computed(() => chat.runs[target.value?.runId] || null)
const elapsed = computed(() => runElapsed(run.value))
function openExport() { exportTarget.value = { runId: run.value.run_id, title: `任务：${run.value.prompt || '未命名'}` } }
</script>

<template>
  <a-modal :open="Boolean(run)" width="1080px" wrap-class-name="trace-modal" :footer="null" centered destroy-on-close @cancel="target = null">
    <template #title>
      <div v-if="run" class="trace-title">
        <RunAvatars :run="run" :size="36" />
        <div class="trace-title-text">
          <div><strong>{{ runTitle(run, agents.name) }}</strong><a-tag :color="statusColor(run.status)">{{ runStatusLabel(run.status) }}</a-tag></div>
          <span>{{ formatDateTime(run.created_at) }} 开始{{ elapsed ? ` · 用时 ${duration(elapsed)}` : '' }}</span>
        </div>
        <a-button v-if="!isActive(run)" aria-label="导出训练数据" @click="openExport"><template #icon><ExportOutlined /></template>导出训练数据</a-button>
        <a-button v-if="isActive(run) && !run.cancel_requested" danger aria-label="停止任务" @click="$emit('cancel', run)"><template #icon><StopOutlined /></template>停止任务</a-button>
      </div>
    </template>
    <TraceView v-if="run" :key="`${target.runId}:${target.agentId}`" :run="run" :agent-id="target.agentId" />
  </a-modal>
</template>

<style scoped>
.trace-title { display: flex; align-items: center; gap: 12px; font-weight: 400; }
.trace-title-text { flex: 1; min-width: 0; }
.trace-title-text > div { display: flex; align-items: center; gap: 8px; min-width: 0; }
.trace-title-text strong { min-width: 0; overflow: hidden; font-size: 16px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.trace-title-text :deep(.ant-tag) { flex: none; margin: 0; }
.trace-title-text > span { display: block; overflow: hidden; color: var(--muted); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
@media (max-width: 760px) { .trace-title > :deep(.ant-btn > span:last-child) { display: none; } }
</style>
