<script setup>
import { computed } from 'vue'
import { message as toast } from 'ant-design-vue'
import {
  BranchesOutlined, CopyOutlined, DislikeFilled, DislikeOutlined, DownloadOutlined, EditOutlined, ExpandAltOutlined,
  LikeFilled, LikeOutlined, MessageOutlined,
  ReloadOutlined, StarFilled, StarOutlined,
} from '@ant-design/icons-vue'
import HumanQuestionCard from '@/components/HumanQuestionCard.vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useClipboard } from '@/composables/useClipboard'
import { useAgentStore } from '@/stores/agents'
import { useAuthStore } from '@/stores/auth'
import { useChatStore } from '@/stores/chat'
import { downloadArtifacts, editableFile } from '@/utils/artifacts'
import { artifactRunId, formatTime, partArtifact, plainText, quoteSummary, regenerateTarget, statusTag } from '@/utils/messages'
import CreationCard from './CreationCard.vue'
import MessageParts from './MessageParts.vue'

const props = defineProps({ message: { type: Object, required: true } })
defineEmits(['reply', 'quote', 'preview', 'edit-file', 'selection-edit', 'expand'])
const agents = useAgentStore()
const auth = useAuthStore()
const chat = useChatStore()
const { copy } = useClipboard()

function senderName(item) {
  if (item.sender_type === 'user') return '你'
  return agents.name(item.sender_id, chat.runs[item.run_id]?.agents?.find(card => card.agent_id === item.sender_id)?.agent_name)
}
const mine = computed(() => props.message.sender_type === 'user')
const name = computed(() => senderName(props.message))
const avatar = computed(() => mine.value ? auth.user?.avatar_url : agents.avatar(props.message.sender_id))
const question = computed(() => props.message.metadata?.source === 'human_question' ? props.message.metadata.question : null)
const creation = computed(() => props.message.metadata?.source === 'creation' ? props.message.metadata.creation : null)
// 助手创建会话时以用户的名义发出的第一条消息
const delegated = computed(() => mine.value && props.message.metadata?.source === 'assistant')
const status = computed(() => mine.value ? statusTag(props.message.status) : null)
const related = computed(() => {
  // 回复总是针对上一条用户消息，不用再显示一次引用。
  if (props.message.metadata?.source) return null
  return chat.messages.find(item => item.message_id === (props.message.reply_to || props.message.quote_of)) || null
})
const retryTarget = computed(() => regenerateTarget(props.message))
const retryLabel = computed(() => mine.value ? '重试' : '重新生成')
const artifacts = computed(() => props.message.content_parts.filter(part => part.type === 'artifact'))
const editable = computed(() => artifacts.value
  .map(part => editableFile(partArtifact(part), artifactRunId(part, props.message))).find(Boolean))
const favorite = computed(() => chat.favorites.some(item => item.source_message_id === props.message.message_id))

const rating = computed(() => props.message.metadata?.source === 'agent_reply' ? props.message.metadata.rating || '' : null)
const rate = value => chat.rate(props.message, value).catch(() => {})

async function attempt(work, done) {
  try { toast.success(done(await work())) } catch { /* 请求层已经提示错误。 */ }
}
const retry = () => attempt(() => chat.regenerate(retryTarget.value), () => mine.value ? '已重新发起' : '已开始重新生成')
const toggleFavorite = () => attempt(() => chat.toggleFavorite(props.message.message_id),
  added => added ? '已加入固定上下文' : '已取消收藏')
function download() { downloadArtifacts(artifacts.value.map(partArtifact)).catch(() => {}) }
</script>

<template>
  <article class="message-row" :class="{ mine }">
    <UserAvatar class="message-avatar" :src="avatar" :name="mine ? auth.user?.display_name : name" />
    <div class="message-bubble" :class="{ 'human-question-bubble': question, 'creation-bubble': creation }">
      <div v-if="related" class="message-quote-ref">
        <span class="quote-ref-tag">{{ message.reply_to ? '回复' : '引用' }}</span>
        <strong>{{ senderName(related) }}</strong>
        <span class="quote-ref-text">{{ quoteSummary(related) }}</span>
      </div>
      <div class="message-meta">
        <strong>{{ name }}</strong>
        <span>{{ formatTime(message.created_at) }}</span>
        <a-tag v-if="delegated" title="由 AgentHub 助手创建会话时发出，内容经过你确认">助手代发</a-tag>
        <a-tag v-if="status" :color="status.color">{{ status.label }}</a-tag>
        <div class="message-actions">
          <a-button type="text" size="small" title="复制" aria-label="复制" @click="copy(plainText(message))"><template #icon><CopyOutlined /></template></a-button>
          <a-button type="text" size="small" title="回复" aria-label="回复" @click="$emit('reply', message)"><template #icon><MessageOutlined /></template></a-button>
          <a-button type="text" size="small" title="引用" aria-label="引用" @click="$emit('quote', message)"><template #icon><BranchesOutlined /></template></a-button>
          <a-button v-if="retryTarget" type="text" size="small" :title="retryLabel" :aria-label="retryLabel" @click="retry"><template #icon><ReloadOutlined /></template></a-button>
          <a-button type="text" size="small" title="展开预览" aria-label="展开预览" @click="$emit('preview', message)"><template #icon><ExpandAltOutlined /></template></a-button>
          <a-button v-if="editable" type="text" size="small" title="编辑文件并写回" aria-label="编辑文件并写回" @click="$emit('edit-file', editable)"><template #icon><EditOutlined /></template></a-button>
          <a-button v-if="artifacts.length" type="text" size="small" title="下载产物" aria-label="下载产物" @click="download"><template #icon><DownloadOutlined /></template></a-button>
          <a-button type="text" size="small" :class="{ 'is-favorited': favorite }" :title="favorite ? '取消收藏' : '收藏到固定上下文'"
            :aria-label="favorite ? '取消收藏' : '收藏到固定上下文'" @click="toggleFavorite">
            <template #icon><StarFilled v-if="favorite" /><StarOutlined v-else /></template>
          </a-button>
        </div>
      </div>
      <HumanQuestionCard v-if="question" :question="question" can-answer
        :submit="payload => chat.answerQuestion(message.run_id, question.confirmation_id, payload)" />
      <CreationCard v-else-if="creation" :creation="creation" />
      <MessageParts v-else :message="message" @selection-edit="$emit('selection-edit', $event)"
        @expand="$emit('expand', $event)" @file-deleted="chat.markFileDeleted" />
      <div v-if="rating !== null" class="message-rating">
        <a-button type="text" size="small" title="好评" aria-label="好评" :aria-pressed="rating === 'good'" @click="rate('good')">
          <template #icon><LikeFilled v-if="rating === 'good'" /><LikeOutlined v-else /></template>
        </a-button>
        <a-button type="text" size="small" title="差评" aria-label="差评" :aria-pressed="rating === 'bad'" @click="rate('bad')">
          <template #icon><DislikeFilled v-if="rating === 'bad'" /><DislikeOutlined v-else /></template>
        </a-button>
      </div>
    </div>
  </article>
</template>

<style scoped>
.human-question-bubble { width: fit-content; max-width: 100%; }
.message-rating { display: flex; gap: 2px; margin: 6px 0 -4px -6px; }
.message-rating .ant-btn { color: var(--muted); }
.message-rating .ant-btn[aria-pressed='true'] { color: var(--accent); }
/* 创建方案自己就是卡片，外面不再加边框。 */
.creation-bubble { width: 640px; padding: 0; background: none; border: 0; }
.message-actions .is-favorited { color: var(--warning); }
</style>
