<script setup>
import { computed } from 'vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'

// 新会话的第一条消息交给谁。
const props = defineProps({ settings: { type: Object, required: true } })
const agents = useAgentStore()
const chat = useChatStore()
const options = computed(() => agents.items.map(agent => ({ value: agent.agent_id,
  label: agent.agent_type === 'planner' ? `${agent.name}（规划）` : agent.name })))
</script>

<template>
  <label class="lead-select">
    <span>交给</span>
    <a-select :value="chat.settings.lead_agent_id" :options="options" :disabled="props.settings.saving.value" show-search option-filter-prop="label"
      :dropdown-match-select-width="false" aria-label="交给哪个智能体" @change="id => props.settings.save({ lead_agent_id: id })" />
  </label>
</template>

<style scoped>
.lead-select { display: flex; align-items: center; gap: 8px; min-width: 0; margin-left: auto; color: var(--muted); font-size: 12px; white-space: nowrap; }
.lead-select .ant-select { width: 168px; min-width: 0; }
@media (max-width: 760px) {
  .lead-select span:first-child { display: none; }
  .lead-select .ant-select { width: 132px; }
}
</style>
