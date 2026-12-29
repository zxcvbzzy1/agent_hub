<script setup>
import { computed } from 'vue'
import { Modal } from 'ant-design-vue'
import { RightOutlined, SettingOutlined, StopOutlined } from '@ant-design/icons-vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { isActive } from '@/utils/runs'

defineEmits(['settings'])
const agents = useAgentStore()
const chat = useChatStore()
const leadId = computed(() => chat.settings.lead_agent_id || 'default_executor')
const title = computed(() => chat.conversation?.title || '新对话')
const subtitle = computed(() => {
  const members = chat.settings.member_agent_ids.length
  return `由「${agents.name(leadId.value)}」接收消息 · ${members ? `可以请 ${members} 个指定的智能体参与` : '可以请任意智能体参与'}`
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
      <UserAvatar :size="44" :src="chat.conversation?.avatar_url || agents.avatar(leadId)" :name="agents.name(leadId)" />
      <div><h1>{{ title }}</h1><p>{{ subtitle }}</p></div>
    </div>
    <div class="hero-actions">
      <span v-if="running && chat.run.cancel_requested" role="status">正在停止…</span>
      <a-button v-else-if="running" danger class="hero-stop" @click="confirmCancel(chat.run)"><template #icon><StopOutlined /></template>停止任务</a-button>
      <button type="button" class="hero-info-chip" @click="$emit('settings')"><SettingOutlined />对话设置<RightOutlined /></button>
    </div>
  </header>
</template>

<style scoped>
.chat-hero { cursor: default; }
button.hero-info-chip { font: inherit; cursor: pointer; }
</style>
