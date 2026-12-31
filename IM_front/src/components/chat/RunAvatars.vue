<script setup>
import { computed } from 'vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { leadCard } from '@/utils/runs'

// 参与任务的智能体头像，主智能体在最前面，最多显示三个。
const props = defineProps({ run: { type: Object, required: true }, size: { type: Number, default: 32 } })
const agents = useAgentStore()
const cards = computed(() => {
  const lead = leadCard(props.run)
  return [lead, ...(props.run.agents || []).filter(card => card.agent_id !== lead.agent_id)].slice(0, 3)
})
</script>

<template>
  <span class="run-avatars" aria-hidden="true">
    <UserAvatar v-for="card in cards" :key="card.agent_id" :src="agents.avatar(card.agent_id)" :name="agents.name(card.agent_id, card.agent_name)" :size="size" />
  </span>
</template>

<style scoped>
.run-avatars { display: inline-flex; flex: none; }
.run-avatars > * + * { margin-left: -12px; box-shadow: 0 0 0 2px var(--panel); }
</style>
