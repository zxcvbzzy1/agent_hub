<script setup>
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ArrowLeftOutlined } from '@ant-design/icons-vue'
import { useContextContent } from '@/composables/useContextContent'
import { useContextLayout } from '@/composables/useContextLayout'
import { useAgentStore } from '@/stores/agents'
import { useAuthStore } from '@/stores/auth'
import { useChatStore } from '@/stores/chat'
import ContextFavorites from './ContextFavorites.vue'
import ContextOrder from './ContextOrder.vue'
import ContextSections from './ContextSections.vue'

const props = defineProps({ usage: { type: Array, default: () => [] } })
const open = defineModel('open', { type: Boolean, default: false })
const agentId = defineModel('agentId', { type: String, default: '' })
const emit = defineEmits(['edit-agent'])
const agents = useAgentStore()
const auth = useAuthStore()
const chat = useChatStore()
const router = useRouter()
const tab = ref('content')
const editingFavorites = ref(false)

const leadId = computed(() => chat.settings.lead_agent_id || 'default_executor')
const current = computed(() => agentId.value || leadId.value)
const agent = computed(() => agents.byId.get(current.value))
// 主智能体始终可选，这样发送第一条消息之前也能调整。
const options = computed(() => {
  const names = new Map([[leadId.value, agents.name(leadId.value)]])
  props.usage.forEach(item => names.set(item.agent_id, agents.name(item.agent_id, item.agent_name)))
  return [...names].map(([value, label]) => ({ value, label }))
})
const used = computed(() => props.usage.find(item => item.agent_id === current.value))
const content = useContextContent(() => open.value && used.value && chat.run ? { runId: chat.run.run_id, agentId: current.value } : null)
// 任务里的临时智能体不在列表中，没有可以保存的设置。
const layout = useContextLayout(() => open.value && agent.value ? current.value : '')
const outdated = computed(() => (used.value?.created_at || 0) > (content.content.value?.created_at || 0) && !content.loading.value)

const editable = computed(() => agent.value && !agent.value.builtin && agent.value.owner_user_id === auth.user?.user_id)
const sourceLinks = computed(() => ({
  ...(chat.conversation && { pinned_context: { label: '编辑收藏', run: () => { editingFavorites.value = true } } }),
  ...(editable.value && { system_prompt: { label: '编辑智能体', run: () => emit('edit-agent', agent.value) } }),
  long_term_memory: { label: '管理记忆', run: () => router.push({ name: 'memory' }) },
  skill: { label: '管理技能', run: () => router.push({ name: 'skills' }) },
}))
watch(open, value => {
  if (!value) return
  editingFavorites.value = false
  tab.value = used.value ? 'content' : 'order'
})
</script>

<template>
  <a-drawer v-model:open="open" title="上下文" width="min(620px, 100vw)">
    <template v-if="editingFavorites">
      <a-button type="text" class="back-button" @click="editingFavorites = false"><template #icon><ArrowLeftOutlined /></template>返回</a-button>
      <ContextFavorites />
    </template>
    <template v-else>
      <a-select v-if="options.length > 1" class="agent-select" :value="current" :options="options" aria-label="智能体" @change="id => { agentId = id }" />
      <p v-else class="agent-name">{{ options[0].label }}</p>
      <a-tabs v-model:active-key="tab">
        <a-tab-pane key="content" tab="内容">
          <ContextSections :content="content.content.value" :loading="content.loading.value" :failed="content.failed.value" :outdated="outdated"
            :layout="layout.saved.value" :links="sourceLinks" @refresh="content.refresh" />
        </a-tab-pane>
        <a-tab-pane key="order" tab="顺序和开关">
          <ContextOrder v-if="agent" :key="current" :layout="layout" :links="sourceLinks" />
          <a-empty v-else description="临时智能体使用默认的顺序，不能调整" />
        </a-tab-pane>
      </a-tabs>
    </template>
  </a-drawer>
</template>

<style scoped>
.agent-select { width: 100%; }
.agent-name { margin: 0; font-weight: 600; }
.back-button { margin: -8px 0 12px -12px; }
</style>
