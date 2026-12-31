<script setup>
import { computed, ref, watch } from 'vue'
import { ASSISTANT_ID, useChatStore } from '@/stores/chat'
import { useAgentStore } from '@/stores/agents'
import { formatDateTime } from '@/utils/messages'
import AssistantRules from './AssistantRules.vue'
import ToolRules from './ToolRules.vue'

// 会话里已经允许的操作可以逐项撤销，每个工具可以设置要不要审批。主智能体是内置助手时，再说明它的规则。
defineProps({ settings: { type: Object, required: true } })
const open = defineModel('open', { type: Boolean, default: false })
const agents = useAgentStore()
const chat = useChatStore()
const items = computed(() => chat.access.items)
const state = ref('loading')
const revoking = ref('')
let sequence = 0

async function load() {
  const current = ++sequence
  state.value = chat.conversation ? 'loading' : 'ready'
  if (!chat.conversation) return
  try {
    await chat.loadAccess()
    if (current === sequence) state.value = 'ready'
  } catch { if (current === sequence) state.value = 'failed' }
}
async function revoke(item) {
  revoking.value = item.id
  try {
    await chat.revokePermission(item.id)
  } catch { /* 请求层已经提示错误。 */ } finally { revoking.value = '' }
}
watch(() => [open.value, chat.scopeKey], () => { if (open.value) load() })
</script>

<template>
  <a-modal v-model:open="open" title="会话权限" :footer="null" :width="560">
    <section class="granted">
      <h3>本会话已经允许</h3>
      <p>对会话里的所有智能体有效，不再逐次询问。设置为“直接拒绝”高危命令的智能体除外。</p>
      <p v-if="chat.access.full_access" class="granted-full">已经打开完全访问，其他操作和创建智能体也直接执行，设为“每次审批”的工具除外。在输入框的“+”里可以关闭。</p>
      <a-skeleton v-if="state === 'loading'" active :title="false" :paragraph="{ rows: 2 }" />
      <div v-else-if="state === 'failed'" class="granted-empty">没有读取成功。<a-button size="small" @click="load">重试</a-button></div>
      <div v-else-if="!items.length" class="granted-empty">还没有。审批时选择“本会话都允许”，就会出现在这里。</div>
      <ul v-else>
        <li v-for="item in items" :key="item.id">
          <div>
            <strong>{{ item.label }}</strong>
            <code v-if="item.kind === 'script'">{{ item.value }}</code>
            <span>{{ formatDateTime(item.created_at) }} 允许，由 {{ agents.name(item.agent_id, item.agent_name) }} 请求</span>
          </div>
          <a-button size="small" danger :loading="revoking === item.id" :disabled="Boolean(revoking)" :aria-label="`撤销${item.label}`" @click="revoke(item)">撤销</a-button>
        </li>
      </ul>
    </section>
    <ToolRules v-if="state === 'ready'" :rules="chat.access.tools" :disabled="settings.saving.value" @change="tools => settings.saveAccess({ tools })" />
    <AssistantRules v-if="(chat.settings.lead_agent_id || '') === ASSISTANT_ID" />
  </a-modal>
</template>

<style scoped>
h3 { margin: 0; font-size: 14px; font-weight: 600; }
p { margin: 2px 0 8px; color: var(--muted); font-size: 12px; }
.granted-full { color: var(--warning); }
.granted ul, .granted-empty { margin: 0; border: 1px solid var(--line); border-radius: var(--radius-md); }
.granted ul { max-height: 280px; padding: 0; overflow: auto; list-style: none; }
.granted-empty { padding: 12px 14px; color: var(--muted); font-size: 12px; }
li { display: flex; align-items: center; gap: 12px; padding: 9px 14px; }
li + li { border-top: 1px solid var(--line); }
li > div { display: grid; flex: 1; gap: 2px; min-width: 0; }
li strong { font-weight: 500; overflow-wrap: anywhere; }
li code { max-height: 60px; overflow: auto; font-size: 12px; white-space: pre-wrap; overflow-wrap: anywhere; }
li span { color: var(--muted); font-size: 12px; }
</style>
