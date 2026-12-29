<script setup>
import { computed, ref } from 'vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'

// 智能体执行高危操作前的确认。有多项时逐个处理。
const agents = useAgentStore()
const chat = useChatStore()
const saving = ref(false)
const item = computed(() => chat.approval)
const card = computed(() => chat.runs[item.value?.run_id]?.agents?.find(entry => entry.agent_id === item.value.agent_id))
const content = computed(() => item.value?.arguments?.command ?? JSON.stringify(item.value?.arguments || {}, null, 2))

async function resolve(approved) {
  if (saving.value) return
  saving.value = true
  try { await chat.resolveApproval(item.value, approved) } catch { /* 请求层已经提示错误。 */ } finally { saving.value = false }
}
</script>

<template>
  <a-modal :open="Boolean(item)" title="需要你确认" :closable="false" :keyboard="false" :mask-closable="false" :width="560">
    <template v-if="item">
      <p class="approval-tip">{{ agents.name(item.agent_id, card?.agent_name) }} 请求执行下面的操作，允许后才会执行：</p>
      <pre class="approval-content">{{ content }}</pre>
    </template>
    <template #footer>
      <a-button :disabled="saving" @click="resolve(false)">拒绝</a-button>
      <a-button type="primary" danger :loading="saving" @click="resolve(true)">允许执行</a-button>
    </template>
  </a-modal>
</template>

<style scoped>
.approval-tip { margin: 0 0 8px; color: #6b7280; font-size: 13px; }
.approval-content { max-height: 240px; margin: 0; padding: 12px 14px; overflow: auto; border: 1px solid rgba(239, 68, 68, 0.2); border-radius: 8px; background: rgba(239, 68, 68, 0.06); font-size: 12.5px; white-space: pre-wrap; word-break: break-word; }
</style>
