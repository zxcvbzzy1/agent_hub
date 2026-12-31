<script setup>
import { computed, ref } from 'vue'
import { RollbackOutlined } from '@ant-design/icons-vue'
import { useChatStore } from '@/stores/chat'
import { canWithdraw, queueHint, queueSummary } from '@/utils/queue'

// 任务进行中发送、智能体还没有读到的消息，显示在输入框上方。读到以后进入对话。
const emit = defineEmits(['withdrawn'])
const chat = useChatStore()
const withdrawing = ref('')
const hint = computed(() => queueHint(chat.run, chat.confirmations))

async function withdraw(message) {
  if (withdrawing.value) return
  withdrawing.value = message.message_id
  try { emit('withdrawn', await chat.withdraw(message.message_id)) }
  catch { /* 请求层已经提示错误。 */ } finally { withdrawing.value = '' }
}
</script>

<template>
  <section v-if="chat.queued.length" class="queued-messages" aria-label="等待送达的消息">
    <header aria-live="polite"><strong>{{ chat.queued.length }} 条消息等待送达</strong><span>{{ hint }}</span></header>
    <ul>
      <li v-for="message in chat.queued" :key="message.message_id">
        <span :title="queueSummary(message)">{{ queueSummary(message) }}</span>
        <a-button v-if="canWithdraw(message)" type="text" size="small" title="撤回并修改" :aria-label="`撤回：${queueSummary(message)}`"
          :loading="withdrawing === message.message_id" @click="withdraw(message)"><template #icon><RollbackOutlined /></template>撤回</a-button>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.queued-messages { min-width: 0; padding: 8px 8px 8px 14px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius-lg); box-shadow: var(--shadow-sm); }
header { display: flex; flex-wrap: wrap; gap: 0 8px; align-items: baseline; font-size: 12px; color: var(--muted); }
header strong { font-weight: 600; color: var(--text); }
ul { max-height: min(132px, 22vh); margin: 4px 0 0; padding: 0; overflow: auto; list-style: none; }
li { display: flex; gap: 8px; align-items: center; min-width: 0; }
li > span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
li > .ant-btn { flex: 0 0 auto; color: var(--muted); }
</style>
