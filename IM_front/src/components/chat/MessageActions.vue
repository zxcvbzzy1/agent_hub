<script setup>
import { computed } from 'vue'
import { message as toast } from 'ant-design-vue'
import {
  BranchesOutlined, CopyOutlined, DownloadOutlined, EditOutlined, ExpandAltOutlined, MessageOutlined,
  DeleteOutlined, ReloadOutlined, SendOutlined, StarFilled, StarOutlined,
} from '@ant-design/icons-vue'
import { useClipboard } from '@/composables/useClipboard'
import { useChatStore } from '@/stores/chat'
import { downloadArtifacts, editableFile } from '@/utils/artifacts'
import { artifactRunId, partArtifact, plainText, regenerateTarget } from '@/utils/messages'

// 一条消息的操作。鼠标移到消息上或键盘选中时显示。
const props = defineProps({ message: { type: Object, required: true } })
defineEmits(['reply', 'quote', 'preview', 'edit-file'])
const chat = useChatStore()
const { copy } = useClipboard()

const mine = computed(() => props.message.sender_type === 'user')
const retryTarget = computed(() => regenerateTarget(props.message))
const undelivered = computed(() => props.message.status === 'undelivered')
const retryLabel = computed(() => mine.value ? '重试' : '重新生成')
const artifacts = computed(() => props.message.content_parts.filter(part => part.type === 'artifact'))
const editable = computed(() => artifacts.value
  .map(part => editableFile(partArtifact(part), artifactRunId(part, props.message))).find(Boolean))
const favorite = computed(() => chat.favorites.some(item => item.source_message_id === props.message.message_id))

async function attempt(work, done) {
  try { toast.success(done(await work())) } catch { /* 请求层已经提示错误。 */ }
}
const retry = () => attempt(() => chat.regenerate(retryTarget.value), () => mine.value ? '已重新发起' : '已开始重新生成')
const resend = () => attempt(() => chat.resend(props.message.message_id), () => '已重新发送')
const discard = () => attempt(() => chat.withdraw(props.message.message_id), () => '已删除')
const toggleFavorite = () => attempt(() => chat.toggleFavorite(props.message.message_id),
  added => added ? '已加入固定上下文' : '已取消收藏')
function download() { downloadArtifacts(artifacts.value.map(partArtifact)).catch(() => {}) }
</script>

<template>
  <div class="message-actions">
    <a-button type="text" size="small" title="复制" aria-label="复制" @click="copy(plainText(message))"><template #icon><CopyOutlined /></template></a-button>
    <a-button type="text" size="small" title="回复" aria-label="回复" @click="$emit('reply')"><template #icon><MessageOutlined /></template></a-button>
    <a-button type="text" size="small" title="引用" aria-label="引用" @click="$emit('quote')"><template #icon><BranchesOutlined /></template></a-button>
    <template v-if="undelivered">
      <a-button type="text" size="small" title="重新发送" aria-label="重新发送" @click="resend"><template #icon><SendOutlined /></template></a-button>
      <a-button type="text" size="small" title="删除" aria-label="删除" @click="discard"><template #icon><DeleteOutlined /></template></a-button>
    </template>
    <a-button v-if="retryTarget" type="text" size="small" :title="retryLabel" :aria-label="retryLabel" @click="retry"><template #icon><ReloadOutlined /></template></a-button>
    <a-button type="text" size="small" title="展开预览" aria-label="展开预览" @click="$emit('preview')"><template #icon><ExpandAltOutlined /></template></a-button>
    <a-button v-if="editable" type="text" size="small" title="编辑文件并写回" aria-label="编辑文件并写回" @click="$emit('edit-file', editable)"><template #icon><EditOutlined /></template></a-button>
    <a-button v-if="artifacts.length" type="text" size="small" title="下载产物" aria-label="下载产物" @click="download"><template #icon><DownloadOutlined /></template></a-button>
    <a-button type="text" size="small" :class="{ 'is-favorited': favorite }" :title="favorite ? '取消收藏' : '收藏到固定上下文'"
      :aria-label="favorite ? '取消收藏' : '收藏到固定上下文'" @click="toggleFavorite">
      <template #icon><StarFilled v-if="favorite" /><StarOutlined v-else /></template>
    </a-button>
  </div>
</template>

<style scoped>
.message-actions .is-favorited { color: var(--warning); }
</style>
