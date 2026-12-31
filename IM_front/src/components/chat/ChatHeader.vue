<script setup>
import { computed } from 'vue'
import { Modal } from 'ant-design-vue'
import { SafetyOutlined, SettingOutlined, StopOutlined } from '@ant-design/icons-vue'
import SubSidebarToggle from '@/components/layout/SubSidebarToggle.vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { ASSISTANT_ID, useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'
import { isActive } from '@/utils/runs'

defineEmits(['settings', 'permissions'])
const agents = useAgentStore()
const chat = useChatStore()
const conversations = useConversationStore()
const leadId = computed(() => chat.settings.lead_agent_id || 'default_executor')
const title = computed(() => chat.conversation?.title || '新会话')
// 派发或由助手创建的会话可以回到来源会话，已经删除时不显示链接。
const originId = computed(() => chat.conversation?.origin_conversation_id || '')
const origin = computed(() => conversations.items.find(item => item.conversation_id === originId.value))
const subtitle = computed(() => {
  const members = chat.settings.member_agent_ids.length
  const receiver = `由「${agents.name(leadId.value)}」接收消息`
  if (chat.conversation?.dispatched) return `${receiver} · 由「${origin.value?.title || '来源会话'}」派发`
  if (originId.value) return `${receiver} · 由 AgentHub 助手创建`
  return `${receiver} · ${members ? `可以请 ${members} 个指定的智能体参与` : '可以请任意智能体参与'}`
})
const running = computed(() => isActive(chat.run))

function confirmCancel(run) {
  Modal.confirm({
    title: '停止当前任务？', content: '参与这个任务的所有智能体都会停止，已经完成的内容会保留。',
    okText: '停止', okType: 'danger', cancelText: '继续执行',
    onOk: () => chat.cancel(run.run_id).catch(() => {}),
  })
}
defineExpose({ confirmCancel })
</script>

<template>
  <header class="chat-hero">
    <div class="hero-title">
      <SubSidebarToggle />
      <UserAvatar :size="36" :src="chat.conversation?.avatar_url || agents.avatar(leadId)" :name="agents.name(leadId)" />
      <div>
        <h1>{{ title }}</h1>
        <p><span :title="subtitle">{{ subtitle }}</span><button v-if="origin" type="button" @click="chat.open(originId).catch(() => {})">查看来源会话</button></p>
      </div>
    </div>
    <div class="hero-actions">
      <span v-if="running && chat.run.cancel_requested" role="status">正在停止…</span>
      <a-button v-else-if="running" danger aria-label="停止任务" @click="confirmCancel(chat.run)"><template #icon><StopOutlined /></template><span class="hero-label">停止任务</span></a-button>
      <a-button v-if="chat.conversation || leadId === ASSISTANT_ID" aria-label="权限" @click="$emit('permissions')"><template #icon><SafetyOutlined /></template><span class="hero-label">权限</span></a-button>
      <a-button aria-label="对话设置" @click="$emit('settings')"><template #icon><SettingOutlined /></template><span class="hero-label">对话设置</span></a-button>
    </div>
  </header>
</template>

<style scoped>
.hero-title > .ant-avatar { flex: 0 0 auto; }
.hero-title p { display: flex; gap: 8px; white-space: nowrap; }
.hero-title p span { overflow: hidden; text-overflow: ellipsis; }
.hero-title p button { flex: 0 0 auto; padding: 0; color: var(--accent); text-decoration: underline; text-underline-offset: 2px; background: none; border: 0; cursor: pointer; }
.hero-title p button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
@media (max-width: 991px) {
  .hero-label { display: none; }
  .hero-actions .ant-btn { padding-inline: 10px; }
}
</style>
