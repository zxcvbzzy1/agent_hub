<script setup>
import { computed, ref, toRef } from 'vue'
import { RightOutlined } from '@ant-design/icons-vue'
import MarkdownContent from '@/components/MarkdownContent.vue'
import { useChatItemState } from '@/composables/useChatPage'
import { useChatStore } from '@/stores/chat'
import { conversationResult, dispatchStatus } from '@/utils/dispatch'
import { formatTime, regenerateTarget } from '@/utils/messages'

// 其他会话送回的结果，由当前会话的主智能体处理，默认只显示一行。
const props = defineProps({ message: { type: Object, required: true } })
const chat = useChatStore()
const { state } = useChatItemState('conversation-result', () => ({ open: false }))
const open = toRef(state, 'open')
const sending = ref(false)
const result = computed(() => conversationResult(props.message))
const status = computed(() => dispatchStatus(result.value.status))
// 用户停止过任务，或者连续自动执行太多轮以后，结果只保存，不会自动交给主智能体。
const held = computed(() => ['sent', 'undelivered'].includes(props.message.status) && !props.message.run_id)
const undelivered = computed(() => props.message.status === 'undelivered')
const retry = computed(() => undelivered.value ? props.message.message_id : regenerateTarget(props.message))

async function send() {
  sending.value = true
  try { await (undelivered.value ? chat.resend(retry.value) : chat.regenerate(retry.value)) } catch { /* 请求层已经提示错误。 */ } finally { sending.value = false }
}
</script>

<template>
  <article class="result-row">
    <div class="result-head">
      <button type="button" class="result-toggle" :aria-expanded="open" @click="open = !open">
        <RightOutlined class="result-chevron" :class="{ open }" />
        <strong>{{ result.name }}</strong>
        <a-tag :color="status.color">{{ status.label }}</a-tag>
        <span>{{ held ? '会随下一条消息一起交给智能体' : `${result.lead ? '答复' : '结果'}已交给智能体` }} · {{ formatTime(message.created_at) }}</span>
      </button>
      <a-button v-if="retry" type="link" size="small" :loading="sending" @click="send">{{ held ? '现在处理' : '重试' }}</a-button>
      <a-button type="link" size="small" @click="chat.reveal(result.conversation_id).catch(() => {})">打开</a-button>
    </div>
    <MarkdownContent v-if="open" class="text-part result-text" :text="result.text" />
  </article>
</template>

<style scoped>
.result-row { margin-bottom: 24px; padding-left: 44px; }
.result-head { display: flex; align-items: center; min-width: 0; }
.result-toggle { display: flex; flex: 0 1 auto; gap: 8px; align-items: center; min-width: 0; padding: 4px 0; color: var(--text); background: none; border: 0; cursor: pointer; }
.result-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.result-toggle strong { flex: 0 1 auto; overflow: hidden; font-weight: 500; text-overflow: ellipsis; white-space: nowrap; }
.result-toggle span:last-child { flex: 0 2 auto; overflow: hidden; color: var(--muted); font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }
.result-toggle .ant-tag { flex: 0 0 auto; margin: 0; }
.result-chevron { flex: 0 0 auto; color: var(--muted); font-size: 11px; transition: transform 0.18s ease; }
.result-chevron.open { transform: rotate(90deg); }
.result-text { margin-top: 8px; padding: 4px 14px; white-space: normal; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius-md); }
@media (max-width: 760px) {
  .result-row { padding-left: 0; }
  .result-toggle span:last-child { display: none; }
}
</style>
