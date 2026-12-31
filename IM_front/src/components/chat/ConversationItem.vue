<script setup>
import { computed } from 'vue'
import { Modal, message } from 'ant-design-vue'
import { EllipsisOutlined } from '@ant-design/icons-vue'
import { exportTarget } from '@/composables/useTrainingExport'
import { useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'
import { useLayoutStore } from '@/stores/layout'
import { formatTime, plainText } from '@/utils/messages'

const props = defineProps({ item: { type: Object, required: true }, nested: { type: Boolean, default: false } })
const chat = useChatStore()
const conversations = useConversationStore()
const layout = useLayoutStore()
const conversationId = computed(() => props.item.conversation_id)
const origin = computed(() => {
  if (props.nested || !props.item.origin_conversation_id) return ''
  return props.item.dispatched ? ' · 子会话' : ' · 助手创建'
})
const preview = computed(() => plainText(props.item.last_message) || '暂无内容')

function open() {
  layout.setDrawer(false)
  chat.open(conversationId.value).catch(() => {})
}
function update(changes) { conversations.update(conversationId.value, changes).catch(() => {}) }
function openExport() { exportTarget.value = { conversationId: conversationId.value, title: `对话：${props.item.title}` } }
function confirmRemove() {
  Modal.confirm({
    title: `删除对话「${props.item.title}」？`,
    content: '该对话的消息和执行记录会被删除，不能恢复。',
    okText: '删除', okType: 'danger', cancelText: '取消',
    async onOk() {
      const current = conversations.currentId === conversationId.value
      await conversations.remove(conversationId.value)
      if (current) chat.openDraft()
      message.success('对话已删除')
    },
  })
}
</script>

<template>
  <button class="feed-item" :class="{ active: conversations.currentId === item.conversation_id, 'feed-item-archived': item.archived, nested }"
    @click="open">
    <strong>{{ item.title }}</strong>
    <span>{{ preview }}</span>
    <small>{{ formatTime(item.updated_at) }}{{ origin }}</small>
    <a-badge class="feed-unread" :count="conversations.unread(item.conversation_id)" :overflow-count="99" />
    <div class="feed-actions" @click.stop>
      <a-dropdown :trigger="['click']" placement="bottomRight">
        <a-button class="feed-menu" type="text" size="small" aria-label="对话操作"><template #icon><EllipsisOutlined /></template></a-button>
        <template #overlay>
          <a-menu>
            <a-menu-item v-if="!item.archived" @click="update({ pinned: !item.pinned })">{{ item.pinned ? '取消置顶' : '置顶' }}</a-menu-item>
            <a-menu-item @click="update({ archived: !item.archived })">{{ item.archived ? '取消归档' : '归档' }}</a-menu-item>
            <a-menu-item @click="openExport">导出训练数据</a-menu-item>
            <a-menu-item danger @click="confirmRemove">删除</a-menu-item>
          </a-menu>
        </template>
      </a-dropdown>
    </div>
  </button>
</template>

<style scoped>
.nested { width: calc(100% - 16px); margin-left: 16px; }
/* 未读数放在右上角，给悬停菜单留出位置。 */
.feed-unread { position: absolute; top: 8px; right: 30px; pointer-events: none; }
</style>
