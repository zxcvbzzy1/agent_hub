<script setup>
import { computed } from 'vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { isActive } from '@/utils/runs'
import AgentCards from './AgentCards.vue'
import AgentFlow from './AgentFlow.vue'

// target: { runId, agentId }。打开后可以在同一个任务的智能体之间切换。
const target = defineModel('target', { type: Object, default: null })
const agents = useAgentStore()
const chat = useChatStore()
const run = computed(() => chat.runs[target.value?.runId] || null)
const card = computed(() => run.value?.agents.find(item => item.agent_id === target.value.agentId) || null)
const parent = computed(() => run.value?.agents.find(item => item.agent_id === card.value?.parent_agent_id) || null)
const name = item => agents.name(item.agent_id, item.agent_name)
</script>

<template>
  <a-drawer :open="Boolean(card)" :title="card ? `${name(card)}的流程` : ''" width="560" @close="target = null">
    <template v-if="card">
      <AgentCards class="flow-switch" :run="run" :selected="card.agent_id" compact @select="item => { target = { runId: run.run_id, agentId: item.agent_id } }" />
      <p v-if="parent" class="flow-parent">由 {{ name(parent) }} 请来参与</p>
      <AgentFlow :key="`${run.run_id}:${card.agent_id}`" :run-id="run.run_id" :agent-id="card.agent_id" :active="isActive(run)" />
    </template>
  </a-drawer>
</template>

<style scoped>
.flow-switch { margin-bottom: 12px; }
.flow-parent { color: var(--muted, #707782); font-size: 12px; }
</style>
