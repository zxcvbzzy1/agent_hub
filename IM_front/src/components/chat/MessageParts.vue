<script setup>
import { BranchesOutlined, CopyOutlined } from '@ant-design/icons-vue'
import ArtifactCard from '@/components/ArtifactCard.vue'
import AuthImage from '@/components/AuthImage.vue'
import ChatFileCard from '@/components/ChatFileCard.vue'
import MarkdownContent from '@/components/MarkdownContent.vue'
import { useClipboard } from '@/composables/useClipboard'
import { artifactRunId, partArtifact } from '@/utils/messages'

defineProps({ message: { type: Object, required: true }, expandable: { type: Boolean, default: true } })
defineEmits(['selection-edit', 'expand', 'file-deleted'])
const { copy } = useClipboard()
</script>

<template>
  <div v-for="(part, index) in message.content_parts" :key="`${message.message_id}-${index}`" class="part">
    <MarkdownContent v-if="part.type === 'text'" class="text-part" :text="part.text" />
    <pre v-else-if="part.type === 'code'" class="code-part"><code>{{ part.text }}</code></pre>
    <AuthImage v-else-if="part.type === 'image'" class="image-part" :src="part.url" :alt="part.name || '图片'" />
    <ChatFileCard v-else-if="part.type === 'file'" :part="part" @deleted="$emit('file-deleted', $event)" />
    <div v-else-if="part.type === 'diff'" class="diff-card">
      <div class="card-title">
        <BranchesOutlined /><span>{{ part.title || 'Diff' }}</span>
        <a-button size="small" type="text" aria-label="复制" @click="copy(part.diff)"><template #icon><CopyOutlined /></template></a-button>
      </div>
      <pre><code>{{ part.diff }}</code></pre>
    </div>
    <ArtifactCard v-else-if="part.type === 'artifact'" :artifact="partArtifact(part)" :run-id="artifactRunId(part, message)"
      :state-key="`part:${index}`" :expandable="expandable"
      @selection-edit="$emit('selection-edit', $event)" @expand="$emit('expand', $event)" />
    <a-tag v-else>{{ part.type }}</a-tag>
  </div>
</template>

<style scoped>
/* 正文渲染成块级结构，块之间的换行不应再显示成空行。 */
.text-part.md-body { white-space: normal; }
</style>
