<script setup>
import { computed } from 'vue'
import { useAgentStore } from '@/stores/agents'
import { ASSISTANT_ID, useChatStore } from '@/stores/chat'

// 还没有创建会话时的页面。输入框由 ChatView 放进来，和会话里用的是同一个。
const agents = useAgentStore()
const chat = useChatStore()
const hint = computed(() => {
  if (chat.settings.mode === 'plan') return '先列出步骤，再交给各个智能体执行。这种方式不会创建新的智能体。'
  if (chat.settings.lead_agent_id === ASSISTANT_ID) return '助手会直接处理，或者先建好合适的智能体和会话，再开始工作。'
  return `消息直接交给「${agents.name(chat.settings.lead_agent_id || 'default_executor')}」，不经过助手。`
})
</script>

<template>
  <div class="new-chat">
    <div class="new-chat-body">
      <h2>想做什么？</h2>
      <p>{{ hint }}</p>
      <slot />
    </div>
  </div>
</template>

<style scoped>
.new-chat { display: flex; flex: 1; min-width: 0; padding: calc(var(--header-height) + 24px) 24px 24px; overflow: auto; }
.new-chat-body { width: 100%; max-width: 720px; margin: auto; }
.new-chat h2 { margin: 0; font-size: 24px; font-weight: 600; }
.new-chat p { margin: 8px 0 20px; color: var(--muted); }
/* 这里的输入框跟着内容居中，不停靠在底部。 */
.new-chat :deep(.composer-dock) { position: static; padding: 0; }
@media (max-width: 760px) {
  .new-chat { padding: calc(var(--header-height) + 24px) 12px 12px; }
}
</style>
