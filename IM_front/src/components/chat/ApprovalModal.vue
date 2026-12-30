<script setup>
import { computed, ref } from 'vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { approvalRows } from '@/utils/approvals'
import { toolLabel } from '@/utils/toolNames'

// 智能体执行需要允许的操作前的确认。有多项时逐个处理。
const agents = useAgentStore()
const chat = useChatStore()
const saving = ref(false)
const item = computed(() => chat.approval)
const card = computed(() => chat.runs[item.value?.run_id]?.agents?.find(entry => entry.agent_id === item.value.agent_id))
const rows = computed(() => item.value ? approvalRows(item.value) : [])

async function resolve(approved) {
  if (saving.value) return
  saving.value = true
  try { await chat.resolveApproval(item.value, approved) } catch { /* 请求层已经提示错误。 */ } finally { saving.value = false }
}
</script>

<template>
  <a-modal :open="Boolean(item)" title="需要你确认" :closable="false" :keyboard="false" :mask-closable="false" :width="560">
    <template v-if="item">
      <p class="approval-tip">{{ agents.name(item.agent_id, card?.agent_name) }} 请求{{ toolLabel(item.tool_name) }}，允许后才会执行。</p>
      <p v-if="item.review_reason" class="approval-reason">{{ item.review_reason }}</p>
      <dl class="approval-content">
        <template v-for="row in rows" :key="row.label"><dt>{{ row.label }}</dt><dd>{{ row.value }}</dd></template>
      </dl>
    </template>
    <template #footer>
      <a-button :disabled="saving" @click="resolve(false)">拒绝</a-button>
      <a-button type="primary" danger :loading="saving" @click="resolve(true)">允许执行</a-button>
    </template>
  </a-modal>
</template>

<style scoped>
.approval-tip { margin: 0 0 8px; color: var(--muted); font-size: 13px; }
.approval-reason { margin: 0 0 8px; color: var(--danger); font-size: 13px; overflow-wrap: anywhere; }
.approval-content { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 6px 14px; max-height: 320px; margin: 0; padding: 12px 14px; overflow: auto; border: 1px solid var(--danger-soft); border-radius: 8px; background: var(--danger-soft); font-size: 12.5px; }
.approval-content dt { color: var(--muted); }
.approval-content dd { margin: 0; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
