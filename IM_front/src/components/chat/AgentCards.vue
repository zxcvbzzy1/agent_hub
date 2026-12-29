<script setup>
import { nextTick, onMounted, ref, watch } from 'vue'
import { CrownOutlined, ExclamationCircleOutlined } from '@ant-design/icons-vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { callKey } from '@/utils/llmCalls'
import { runStatusLabel, statusColor } from '@/utils/runs'

// 参与任务的智能体。点击卡片查看这个智能体的流程。
const props = defineProps({ run: { type: Object, required: true }, selected: { type: String, default: '' }, compact: Boolean })
defineEmits(['select'])
const agents = useAgentStore()
const chat = useChatStore()
const list = ref(null)
function showSelected() { list.value?.querySelector('.agent-card.active')?.scrollIntoView({ block: 'nearest', inline: 'nearest' }) }
onMounted(() => nextTick(showSelected))
watch(() => props.selected, showSelected, { flush: 'post' })

const name = card => agents.name(card.agent_id, card.agent_name)
function step(card) {
  if (card.status === 'failed') return card.error || '执行失败'
  const call = chat.calls[callKey(props.run.run_id, card.agent_id)]
  return (card.status === 'running' && call?.label) || card.step || runStatusLabel(card.status)
}
</script>

<template>
  <div ref="list" class="agent-cards" :class="{ compact }" role="list" aria-label="参与的智能体">
    <button v-for="card in run.agents" :key="card.agent_id" type="button" class="agent-card" role="listitem"
      :class="{ active: selected === card.agent_id, waiting: card.pending_confirmation_ids.length }"
      :aria-label="`查看${name(card)}的流程`" @click="$emit('select', card)">
      <UserAvatar :src="agents.avatar(card.agent_id)" :name="name(card)" :size="compact ? 26 : 32" />
      <span class="agent-card-main">
        <span class="agent-card-name">
          <strong>{{ name(card) }}</strong>
          <CrownOutlined v-if="card.lead" title="主智能体" /><small v-if="card.temporary">临时</small>
        </span>
        <span class="agent-card-step" :title="step(card)">{{ step(card) }}</span>
      </span>
      <span class="agent-card-side">
        <a-tag :color="statusColor(card.status)">{{ runStatusLabel(card.status) }}</a-tag>
        <span v-if="card.pending_confirmation_ids.length" class="agent-card-pending">
          <ExclamationCircleOutlined /> {{ card.pending_confirmation_ids.length }} 项待处理
        </span>
      </span>
    </button>
  </div>
</template>

<style scoped>
.agent-cards { display: grid; grid-template-columns: repeat(auto-fill, minmax(230px, 1fr)); gap: 8px; }
.agent-cards.compact { display: flex; overflow-x: auto; padding: 2px; }
.agent-card { display: flex; align-items: center; gap: 10px; min-width: 0; padding: 10px 12px; border: 1px solid var(--border-color, #e3e7ee); border-radius: 12px; background: var(--surface, rgba(255, 255, 255, 0.92)); color: inherit; font: inherit; text-align: left; cursor: pointer; transition: border-color 0.18s ease, box-shadow 0.18s ease; }
.agent-cards.compact .agent-card { flex: 1 0 210px; max-width: 320px; padding: 8px 10px; }
.agent-card:hover, .agent-card.active { border-color: rgba(53, 120, 255, 0.5); box-shadow: 0 6px 18px rgba(53, 120, 255, 0.1); }
.agent-card:focus-visible { outline: 2px solid var(--accent, #3578ff); outline-offset: 2px; }
.agent-card.waiting { border-color: #f5a524; }
.agent-card-main { display: grid; flex: 1; min-width: 0; gap: 2px; }
.agent-card-name { display: flex; align-items: center; gap: 6px; min-width: 0; }
.agent-card-name strong { overflow: hidden; font-size: 13px; text-overflow: ellipsis; white-space: nowrap; }
.agent-card-name :deep(.anticon) { color: #f5a524; }
.agent-card-name small, .agent-card-step { color: var(--muted, #707782); font-size: 12px; }
.agent-card-step { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.agent-card-side { display: grid; justify-items: end; gap: 4px; }
.agent-card-side :deep(.ant-tag) { margin: 0; }
.agent-card-pending { color: #b45309; font-size: 11px; white-space: nowrap; }
</style>
