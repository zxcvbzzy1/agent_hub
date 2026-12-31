<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { approvalRows, rememberScope } from '@/utils/approvals'
import { toolLabel } from '@/utils/toolNames'

// 智能体执行需要允许的操作前的确认，显示在输入框上方。有多项时逐个处理。
const agents = useAgentStore()
const chat = useChatStore()
const saving = ref('')
const rejecting = ref(false)
const reason = ref('')
const reasonInput = ref(null)
const item = computed(() => chat.approvals[0] || null)
const card = computed(() => chat.runs[item.value?.run_id]?.agents?.find(entry => entry.agent_id === item.value.agent_id))
const name = computed(() => item.value ? agents.name(item.value.agent_id, card.value?.agent_name) : '')
const rows = computed(() => item.value ? approvalRows(item.value) : [])
const scope = computed(() => rememberScope(item.value))

watch(() => item.value?.confirmation_id, () => { rejecting.value = false; reason.value = '' })
function startReject() {
  rejecting.value = true
  nextTick(() => reasonInput.value?.focus())
}
async function resolve(action, decision) {
  if (saving.value) return
  saving.value = action
  try { await chat.resolveApproval(item.value, decision) } catch { /* 请求层已经提示错误。 */ } finally { saving.value = '' }
}
function reject() {
  const text = reason.value.trim()
  resolve('reject', { approved: false, reason: text ? `用户拒绝执行：${text}` : '用户拒绝执行' })
}
</script>

<template>
  <section v-if="item" class="approval-card" role="region" aria-label="等你确认的操作">
    <header>
      <UserAvatar :size="26" :src="agents.avatar(item.agent_id)" :name="name" />
      <p aria-live="polite"><strong>{{ name }}</strong> 请求{{ toolLabel(item.tool_name) }}</p>
      <span v-if="chat.approvals.length > 1">第 1 项，共 {{ chat.approvals.length }} 项</span>
    </header>
    <dl tabindex="0" aria-label="操作内容">
      <template v-for="row in rows" :key="row.label"><dt>{{ row.label }}</dt><dd>{{ row.value }}</dd></template>
    </dl>
    <p v-if="item.review_reason" class="approval-reason">{{ item.review_reason }}</p>
    <form v-if="rejecting" class="approval-reject" @submit.prevent="reject">
      <a-input ref="reasonInput" v-model:value="reason" :maxlength="400" :disabled="Boolean(saving)" placeholder="告诉智能体原因，或者换什么做法。可以不填" aria-label="拒绝的原因"
        @keydown.esc="rejecting = false" />
      <a-button :disabled="Boolean(saving)" @click="rejecting = false">返回</a-button>
      <a-button danger html-type="submit" :loading="saving === 'reject'">拒绝</a-button>
    </form>
    <template v-else>
      <div class="approval-actions">
        <a-button type="primary" :loading="saving === 'once'" :disabled="Boolean(saving)" @click="resolve('once', { approved: true })">允许一次</a-button>
        <a-button v-if="scope" class="approval-remember" :title="scope.label" :loading="saving === 'remember'" :disabled="Boolean(saving)"
          @click="resolve('remember', { approved: true, remember: true })"><span>本会话都允许{{ scope.label }}</span></a-button>
        <a-button danger :disabled="Boolean(saving)" @click="startReject">拒绝</a-button>
      </div>
      <p v-if="scope" class="approval-tip">{{ scope.tip }}</p>
    </template>
  </section>
</template>

<style scoped>
.approval-card { display: grid; gap: 8px; min-width: 0; padding: 12px 14px; background: var(--panel); border: 1px solid var(--warning); border-radius: var(--radius-lg); box-shadow: var(--shadow-sm); }
header { display: flex; align-items: center; gap: 8px; min-width: 0; }
header p { flex: 1; min-width: 0; margin: 0; overflow-wrap: anywhere; }
header strong { font-weight: 600; }
header > span:last-child:not(.ant-avatar) { flex: 0 0 auto; color: var(--muted); font-size: 12px; }
dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: 4px 12px; max-height: min(200px, 28vh); margin: 0; padding: 8px 12px; overflow: auto; background: var(--bg); border: 1px solid var(--line); border-radius: var(--radius-sm); font-size: 12.5px; }
dl:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
dt { color: var(--muted); font-weight: 400; }
dd { margin: 0; font-family: ui-monospace, SFMono-Regular, Menlo, monospace; white-space: pre-wrap; overflow-wrap: anywhere; }
.approval-reason, .approval-tip { margin: 0; font-size: 12px; overflow-wrap: anywhere; }
.approval-reason { color: var(--warning); }
.approval-tip { color: var(--muted); }
.approval-actions, .approval-reject { display: flex; gap: 8px; min-width: 0; }
.approval-actions > :last-child { margin-left: auto; }
.approval-remember { min-width: 0; }
.approval-remember > span { overflow: hidden; text-overflow: ellipsis; }
@media (max-width: 760px) {
  .approval-actions { flex-wrap: wrap; }
  .approval-remember { order: 1; flex: 1 0 100%; }
}
</style>
