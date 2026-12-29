<script setup>
import { computed } from 'vue'
import { BranchesOutlined, CloseOutlined, EditOutlined, MessageOutlined } from '@ant-design/icons-vue'
import { clip, quoteSummary } from '@/utils/messages'

const props = defineProps({ draft: { type: Object, required: true } })
const emit = defineEmits(['remove'])
const refs = computed(() => [
  { key: 'selection', icon: EditOutlined, value: props.draft.selection,
    label: `修改 ${props.draft.selection?.file_path || props.draft.selection?.title || '当前文档'} 的选区：`,
    text: clip(props.draft.selection?.text || '', 80) },
  { key: 'reply', icon: MessageOutlined, value: props.draft.reply, label: '回复：', text: quoteSummary(props.draft.reply) },
  { key: 'quote', icon: BranchesOutlined, value: props.draft.quote, label: '引用：', text: quoteSummary(props.draft.quote) },
].filter(item => item.value))
</script>

<template>
  <div v-if="refs.length" class="composer-refs">
    <div v-for="item in refs" :key="item.key" class="composer-ref">
      <component :is="item.icon" />
      <span class="composer-ref-label">{{ item.label }}</span>
      <span class="composer-ref-text">{{ item.text }}</span>
      <a-button type="text" size="small" aria-label="移除" @click="emit('remove', item.key)"><template #icon><CloseOutlined /></template></a-button>
    </div>
  </div>
</template>
