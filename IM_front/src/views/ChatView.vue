<script setup>
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { MenuUnfoldOutlined } from '@ant-design/icons-vue'
import { deploymentApi } from '@/api/im'
import ChatTimeline from '@/components/ChatTimeline.vue'
import AgentFormModal from '@/components/agents/AgentFormModal.vue'
import ContextDrawer from '@/components/context/ContextDrawer.vue'
import ApprovalModal from '@/components/chat/ApprovalModal.vue'
import ChatComposer from '@/components/chat/ChatComposer.vue'
import ChatHeader from '@/components/chat/ChatHeader.vue'
import ChatSidebar from '@/components/chat/ChatSidebar.vue'
import FileEditModal from '@/components/chat/FileEditModal.vue'
import MessagePreview from '@/components/chat/MessagePreview.vue'
import MessageRow from '@/components/chat/MessageRow.vue'
import RunPanel from '@/components/chat/RunPanel.vue'
import SettingsDrawer from '@/components/chat/SettingsDrawer.vue'
import TraceModal from '@/components/trace/TraceModal.vue'
import TrainingExportModal from '@/components/training/TrainingExportModal.vue'
import { useChatFiles } from '@/composables/useChatFiles'
import { useChatPage } from '@/composables/useChatPage'
import { useComposer } from '@/composables/useComposer'
import { useContextUsage } from '@/composables/useContextUsage'
import { useConversationSettings } from '@/composables/useConversationSettings'
import { useElementHeight } from '@/composables/useElementHeight'
import { useRunRefresh } from '@/composables/useRunRefresh'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'
import { buildTimeline } from '@/utils/runs'
import { artifactTitle } from '@/utils/artifacts'

const agents = useAgentStore()
const chat = useChatStore()
const conversations = useConversationStore()
const scopeKey = computed(() => chat.scopeKey)
const page = useChatPage(scopeKey, deploymentApi)
const files = useChatFiles(scopeKey)
const composer = useComposer(chat, files)
const settings = useConversationSettings(chat, composer.ensureConversation)
const usage = useContextUsage(chat)
useRunRefresh(chat)

const items = computed(() => buildTimeline(chat.messages, chat.runs))
watch(items, value => page.syncDeployments(value), { immediate: true })
watch(() => [...chat.deletedFileIds], ids => ids.forEach(files.markDeleted))

const timeline = ref(null)
const header = ref(null)
const dock = ref(null)
const headerHeight = useElementHeight(header)
const dockHeight = useElementHeight(dock)
const collapsed = ref(false)
watch(collapsed, value => window.dispatchEvent(new CustomEvent('im-sidebar-collapse', { detail: { collapsed: value } })))
watch(() => chat.opened, () => timeline.value?.scrollToBottom())

const settingsOpen = ref(false)
const traceTarget = ref(null)
const editTarget = ref(null)
const context = reactive({ open: false, agentId: '' })
const preview = reactive({ message: null, title: '' })
const agentForm = reactive({ open: false, agent: null })
watch(scopeKey, () => { traceTarget.value = editTarget.value = preview.message = null; context.open = false })

function openAgentForm(agent = null) { Object.assign(agentForm, { open: true, agent }) }
function openTrace(run, card) { traceTarget.value = { runId: run.run_id, agentId: card?.agent_id || '' } }
function inspectContext(agentId) { Object.assign(context, { open: true, agentId }) }
function previewMessage(message) { Object.assign(preview, { message, title: message.sender_type === 'user' ? '你' : agents.name(message.sender_id) }) }
function previewArtifact(message, artifact) {
  const part = message.content_parts.find(item => (item.metadata?.artifact || item) === artifact) || artifact
  Object.assign(preview, { message: { ...message, content_parts: [part] }, title: artifactTitle(artifact) })
}
/** 回复、引用和选区修改都只保留最近一次选择的那一种。 */
function refer(kind, value) {
  Object.assign(files.draft.value, { reply: null, quote: null, selection: null, [kind]: value })
  preview.message = null
  dock.value?.focus()
}

onMounted(() => {
  agents.fetch().catch(() => {})
  conversations.fetch().catch(() => {})
  conversations.startPolling()
  // 从其他页面回来时，接上原来打开的对话。
  if (chat.conversation) chat.open(chat.conversation.conversation_id).catch(() => {})
})
onUnmounted(() => {
  conversations.stopPolling()
  chat.closeStream()
  window.dispatchEvent(new CustomEvent('im-sidebar-collapse', { detail: { collapsed: false } }))
})
</script>

<template>
  <main class="im-workspace" :class="{ 'sidebar-collapsed': collapsed }">
    <ChatSidebar @collapse="collapsed = true" @create-agent="openAgentForm()" @edit-agent="openAgentForm" />
    <section class="chat-main">
      <a-alert v-if="chat.streamStatus === 'failed'" type="error" show-icon message="实时连接已断开">
        <template #action><a-button size="small" @click="chat.reconnect()">重新连接</a-button></template>
      </a-alert>
      <div v-if="collapsed" class="chat-sticky-tools">
        <a-button class="sidebar-expand" shape="circle" title="展开侧栏" aria-label="展开侧栏" @click="collapsed = false"><template #icon><MenuUnfoldOutlined /></template></a-button>
      </div>
      <ChatHeader ref="header" :hidden="collapsed" @settings="settingsOpen = true" />
      <div class="chat-body">
        <ChatTimeline ref="timeline" :items="items" :scope-key="chat.scopeKey" :has-more="chat.hasMore" :loading-older="chat.loadingOlder"
          :load-older="chat.loadOlder" :top-padding="collapsed ? 32 : headerHeight + 40" :bottom-padding="dockHeight + 24">
          <template #empty><a-empty :description="chat.conversation ? '暂无消息' : '发送第一条消息，开始新的对话'" /></template>
          <template #default="{ entry }">
            <MessageRow v-if="entry.kind === 'message'" :message="entry.message" @reply="refer('reply', $event)" @quote="refer('quote', $event)"
              @selection-edit="refer('selection', $event)" @preview="previewMessage" @edit-file="editTarget = $event" @expand="previewArtifact(entry.message, $event)" />
            <RunPanel v-else :run="entry.run" @open="openTrace($event)" @cancel="header.confirmCancel($event)" />
          </template>
        </ChatTimeline>
        <ChatComposer ref="dock" :composer="composer" :files="files" :settings="settings" :usage="usage" @select-agent="openTrace" @sent="timeline?.scrollToBottom()" @inspect-context="inspectContext" />
      </div>
    </section>

    <SettingsDrawer v-model:open="settingsOpen" :settings="settings" @edit-agent="openAgentForm" />
    <ContextDrawer v-model:open="context.open" v-model:agent-id="context.agentId" :usage="usage.items.value" @edit-agent="openAgentForm" />
    <TraceModal v-model:target="traceTarget" @cancel="header.confirmCancel($event)" />
    <AgentFormModal v-model:open="agentForm.open" :agent="agentForm.agent" />
    <MessagePreview v-model:message="preview.message" :title="preview.title" @selection-edit="refer('selection', $event)" @file-deleted="chat.markFileDeleted" />
    <TrainingExportModal />
    <FileEditModal v-model:target="editTarget" />
    <ApprovalModal />
  </main>
</template>
