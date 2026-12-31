<script setup>
import { computed, ref, watch } from 'vue'
import { Modal, message } from 'ant-design-vue'
import {
  DeleteOutlined, EditOutlined, InboxOutlined, MessageOutlined, PushpinOutlined,
  RightOutlined, SearchOutlined, UserAddOutlined,
} from '@ant-design/icons-vue'
import { useAgentStore } from '@/stores/agents'
import { useAuthStore } from '@/stores/auth'
import { ASSISTANT_ID, useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'
import { useLayoutStore } from '@/stores/layout'
import { nestConversations } from '@/utils/dispatch'
import { plainText } from '@/utils/messages'
import SubSidebar from '@/components/layout/SubSidebar.vue'
import UserAvatar from '@/components/UserAvatar.vue'
import ConversationItem from './ConversationItem.vue'

defineEmits(['create-agent', 'edit-agent'])
const agents = useAgentStore()
const auth = useAuthStore()
const chat = useChatStore()
const conversations = useConversationStore()
const layout = useLayoutStore()

function useSection(name) {
  const key = `im:sidebar:${name}-open`
  const open = ref(localStorage.getItem(key) !== 'false')
  watch(open, value => localStorage.setItem(key, value))
  return open
}
const agentsOpen = useSection('agents')
const feedOpen = useSection('feed')
const archivedOpen = ref(false)
const query = ref('')
const folded = ref(new Set()) // 收起子会话的来源会话
function toggleChildren(id) {
  const next = new Set(folded.value)
  if (!next.delete(id)) next.add(id)
  folded.value = next
}

const sections = computed(() => {
  const text = query.value.trim().toLowerCase()
  const matches = item => !text || `${item.title}\n${plainText(item.last_message)}`.toLowerCase().includes(text)
  const { pinned, normal, archived } = conversations.groups
  return [
    { key: 'pinned', title: '置顶', icon: PushpinOutlined, items: pinned.filter(matches), open: true },
    { key: 'normal', title: '全部对话', icon: MessageOutlined, items: normal.filter(matches), open: true },
    { key: 'archived', title: '已归档', icon: InboxOutlined, items: archived.filter(matches), open: archivedOpen.value },
  ].filter(section => section.items.length).map(section => ({ ...section,
    // 搜索时逐条显示匹配的会话，不分层级。
    rows: text ? section.items.map(item => ({ item, children: [] })) : nestConversations(section.items) }))
})
// 内置助手能处理所有事情，放在最前面。
const agentList = computed(() => [...agents.items].sort((a, b) => (b.agent_id === ASSISTANT_ID) - (a.agent_id === ASSISTANT_ID)))
const draftAgentId = computed(() => chat.conversation ? '' : chat.draft.lead_agent_id)
const editable = agent => !agent.builtin && agent.owner_user_id === auth.user?.user_id

function startWith(agent) {
  layout.setDrawer(false)
  chat.openDraft(agent.agent_id)
}
function confirmRemove(agent) {
  Modal.confirm({
    title: `删除智能体「${agent.name}」？`,
    content: '会停止它正在执行的任务，并把它从对话的成员里移除。已有的对话和消息会保留。',
    okText: '删除', okType: 'danger', cancelText: '取消',
    async onOk() {
      await agents.remove(agent.agent_id)
      await conversations.fetch()
      if (chat.draft.lead_agent_id === agent.agent_id) chat.draft.lead_agent_id = ASSISTANT_ID
      message.success('智能体已删除')
    },
  })
}
</script>

<template>
  <SubSidebar title="会话" :note="`${agents.items.length} 个智能体 · ${conversations.items.length} 个对话`">
    <template #actions>
      <a-tooltip title="手动创建智能体">
        <a-button shape="circle" aria-label="手动创建智能体" @click="$emit('create-agent')"><template #icon><UserAddOutlined /></template></a-button>
      </a-tooltip>
    </template>
    <div class="sidebar-sections">
      <section class="nav-section">
        <button class="section-title section-title-toggle" :aria-expanded="agentsOpen" @click="agentsOpen = !agentsOpen">
          <span>智能体</span><RightOutlined class="feed-group-chevron" :class="{ open: agentsOpen }" />
        </button>
        <template v-if="agentsOpen">
          <button v-for="agent in agentList" :key="agent.agent_id" class="nav-card" :class="{ active: draftAgentId === agent.agent_id }"
            :title="`和「${agent.name}」新建会话`" @click="startWith(agent)">
            <UserAvatar :src="agent.metadata?.avatar_url" :name="agent.name" />
            <div>
              <strong>{{ agent.name }}</strong>
              <div class="agent-tags">
                <span v-if="agent.agent_type === 'planner'" class="agent-tag">规划</span>
                <span v-for="tag in (agent.metadata?.tags || []).slice(0, 2)" :key="tag" class="agent-tag">{{ tag }}</span>
              </div>
            </div>
            <div v-if="editable(agent)" class="nav-actions" @click.stop>
              <a-button class="nav-edit" type="text" size="small" aria-label="编辑智能体" @click="$emit('edit-agent', agent)"><template #icon><EditOutlined /></template></a-button>
              <a-button class="nav-delete" type="text" danger size="small" aria-label="删除智能体" @click="confirmRemove(agent)"><template #icon><DeleteOutlined /></template></a-button>
            </div>
          </button>
        </template>
      </section>

      <section class="side-feed">
        <div class="side-feed-head">
          <button class="section-title section-title-toggle" :aria-expanded="feedOpen" @click="feedOpen = !feedOpen">
            <span>对话列表</span><RightOutlined class="feed-group-chevron" :class="{ open: feedOpen }" />
          </button>
        </div>
        <template v-if="feedOpen">
          <a-input v-model:value="query" class="side-search" allow-clear size="small" placeholder="搜索对话标题或内容">
            <template #prefix><SearchOutlined /></template>
          </a-input>
          <a-empty v-if="!sections.length" :description="query ? '没有匹配的对话' : '还没有对话'" />
          <template v-for="section in sections" :key="section.key">
            <button v-if="section.key === 'archived'" class="feed-group-title feed-group-toggle" @click="archivedOpen = !archivedOpen">
              <InboxOutlined /><span>已归档 ({{ section.items.length }})</span>
              <RightOutlined class="feed-group-chevron" :class="{ open: archivedOpen }" />
            </button>
            <div v-else-if="sections.length > 1" class="feed-group-title"><component :is="section.icon" /><span>{{ section.title }}</span></div>
            <template v-if="section.open">
              <template v-for="{ item, children } in section.rows" :key="item.conversation_id">
                <ConversationItem :item="item" />
                <button v-if="children.length" class="children-toggle" :aria-expanded="!folded.has(item.conversation_id)" @click="toggleChildren(item.conversation_id)">
                  <RightOutlined class="children-chevron" :class="{ open: !folded.has(item.conversation_id) }" />{{ children.length }} 个子会话
                </button>
                <template v-if="!folded.has(item.conversation_id)"><ConversationItem v-for="child in children" :key="child.conversation_id" :item="child" nested /></template>
              </template>
            </template>
          </template>
        </template>
      </section>
    </div>
  </SubSidebar>
</template>

<style scoped>
.sidebar-sections { display: grid; gap: 12px; }
.children-toggle { display: flex; gap: 6px; align-items: center; margin: 0 0 2px 16px; padding: 2px 8px; color: var(--muted); font-size: 12px; background: none; border: 0; border-radius: var(--radius-sm); cursor: pointer; }
.children-toggle:hover { background: var(--hover); }
.children-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.children-chevron { font-size: 10px; transition: transform 0.18s ease; }
.children-chevron.open { transform: rotate(90deg); }
.agent-tags { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 2px; }
.agent-tag { padding: 0 6px; border-radius: 4px; background: var(--accent-soft); color: var(--muted); font-size: 11px; line-height: 1.5; white-space: nowrap; }
</style>
