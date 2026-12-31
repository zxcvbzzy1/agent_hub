<script setup>
import { computed, ref } from 'vue'
import { MessageOutlined } from '@ant-design/icons-vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'
import { canStop, dispatchStatus } from '@/utils/dispatch'

// 主智能体派发的子会话。状态由后台更新，点击可以进入子会话继续对话。
const props = defineProps({ card: { type: Object, required: true } })
const agents = useAgentStore()
const chat = useChatStore()
const conversations = useConversationStore()
const stopping = ref(false)
const status = computed(() => dispatchStatus(props.card.status))
const conversation = computed(() => conversations.items.find(item => item.conversation_id === props.card.conversation_id))
const title = computed(() => conversation.value?.title || props.card.title)

function open() { chat.reveal(props.card.conversation_id).catch(() => {}) }
async function stop() {
  stopping.value = true
  try { await chat.stopChild(props.card.run_id) } catch { /* 请求层已经提示错误。 */ } finally { stopping.value = false }
}
</script>

<template>
  <section class="dispatch-card" :aria-label="`子会话：${title}`">
    <span class="dispatch-icon"><MessageOutlined /></span>
    <div class="dispatch-main">
      <strong :title="title">{{ title }}</strong>
      <span>子会话 · {{ agents.name(card.agent_id) }}</span>
    </div>
    <a-tag :color="status.color" role="status">{{ status.label }}</a-tag>
    <a-button v-if="canStop(card)" type="text" danger size="small" :loading="stopping" @click="stop">停止</a-button>
    <a-button size="small" :type="card.status === 'waiting' ? 'primary' : 'default'" @click="open">{{ card.status === 'waiting' ? '去处理' : '打开' }}</a-button>
  </section>
</template>

<style scoped>
.dispatch-card { display: flex; gap: 12px; align-items: center; width: 640px; max-width: 100%; padding: 12px 14px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius-md); }
.dispatch-icon { display: grid; flex: 0 0 auto; place-items: center; width: 32px; height: 32px; border-radius: var(--radius-sm); color: var(--accent); background: var(--accent-soft); }
.dispatch-main { flex: 1; min-width: 0; }
.dispatch-main strong, .dispatch-main span { display: block; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.dispatch-main strong { font-weight: 500; }
.dispatch-main span { color: var(--muted); font-size: 12px; }
.dispatch-card .ant-tag { margin: 0; }
@media (max-width: 760px) {
  .dispatch-card { flex-wrap: wrap; justify-content: flex-end; }
  .dispatch-main { flex-basis: calc(100% - 44px); }
}
</style>
