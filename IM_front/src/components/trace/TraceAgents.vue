<script setup>
import { ref, watch } from 'vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'

// 切换查看全部智能体，或只看其中一个。picked 为空表示全部。
defineProps({ tabs: { type: Array, required: true } })
const picked = defineModel('picked', { type: String, default: '' })
const agents = useAgentStore()
const bar = ref(null)
// 智能体很多时可以横向滚动，选中的要露出来。
watch([picked, bar], () => bar.value?.querySelector('[aria-pressed="true"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }), { flush: 'post' })
</script>

<template>
  <div ref="bar" class="trace-agents" role="group" aria-label="查看哪个智能体的轨迹">
    <button type="button" class="trace-agent" :aria-pressed="!picked" @click="picked = ''">全部智能体</button>
    <button v-for="tab in tabs" :key="tab.id" type="button" class="trace-agent" :aria-pressed="picked === tab.id" :title="tab.hint" @click="picked = tab.id">
      <UserAvatar :src="agents.avatar(tab.id)" :name="tab.name" :size="20" />
      <span>{{ tab.name }}</span>
      <small :aria-label="`${tab.count} 个事件`">{{ tab.count }}</small>
    </button>
  </div>
</template>

<style scoped>
.trace-agents { display: flex; flex: none; gap: 6px; overflow-x: auto; padding: 10px 24px; border-bottom: 1px solid var(--line); }
.trace-agent { display: inline-flex; flex: none; align-items: center; gap: 8px; max-width: 220px; height: 32px; padding: 0 12px; border: 1px solid transparent; border-radius: var(--radius-sm); background: transparent; color: var(--muted); font-size: 13px; cursor: pointer; }
.trace-agent:hover { background: var(--hover); }
.trace-agent[aria-pressed='true'] { background: var(--accent-soft); color: var(--text); font-weight: 600; }
.trace-agent:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
.trace-agent :deep(.ant-avatar) { flex: none; margin-left: -4px; }
.trace-agent span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.trace-agent small { color: var(--muted); font-size: 12px; font-weight: 400; font-variant-numeric: tabular-nums; }
@media (max-width: 760px) { .trace-agents { padding: 8px 16px; } }
</style>
