<script setup>
import { CloseOutlined, ExpandAltOutlined } from '@ant-design/icons-vue'
import { formatTime } from '@/utils/messages'
import MessageParts from './MessageParts.vue'

// 全屏查看一条消息，或者一个产物。
const message = defineModel('message', { type: Object, default: null })
defineProps({ title: { type: String, default: '' } })
defineEmits(['selection-edit', 'file-deleted'])
</script>

<template>
  <a-modal :open="Boolean(message)" wrap-class-name="message-preview-modal" :footer="null" :closable="false" width="100vw" centered destroy-on-close @cancel="message = null">
    <template v-if="message">
      <div class="preview-head">
        <div class="preview-title">
          <ExpandAltOutlined />
          <div><strong>{{ title }}</strong><small>{{ formatTime(message.created_at) }}</small></div>
        </div>
        <a-button type="text" size="small" aria-label="关闭" @click="message = null"><template #icon><CloseOutlined /></template></a-button>
      </div>
      <div class="preview-body">
        <MessageParts :message="message" :expandable="false" @selection-edit="$emit('selection-edit', $event)" @file-deleted="$emit('file-deleted', $event)" />
      </div>
    </template>
  </a-modal>
</template>
