<script setup>
import { computed, ref, watch } from 'vue'
import { DeleteOutlined, EditOutlined, FileTextOutlined } from '@ant-design/icons-vue'
import { artifactApi } from '@/api/im'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { useAuthStore } from '@/stores/auth'
import { useChatStore } from '@/stores/chat'
import { clip, formatDateTime } from '@/utils/messages'
import { runStatusLabel, statusColor } from '@/utils/runs'

const props = defineProps({ settings: { type: Object, required: true } })
const open = defineModel('open', { type: Boolean, default: false })
defineEmits(['edit-agent'])
const agents = useAgentStore()
const auth = useAuthStore()
const chat = useChatStore()
const title = ref('')
const artifacts = ref([])

const lead = computed(() => agents.byId.get(chat.settings.lead_agent_id || 'default_executor'))
const option = agent => ({ value: agent.agent_id, label: agent.agent_type === 'planner' ? `${agent.name}（规划）` : agent.name })
const leads = computed(() => agents.items.map(option))
const members = computed(() => agents.executors.filter(agent => agent.agent_id !== lead.value?.agent_id).map(option))
const recent = computed(() => Object.values(chat.runs).sort((a, b) => b.created_at - a.created_at).slice(0, 6))
const saving = computed(() => props.settings.saving.value)
const editable = computed(() => lead.value && !lead.value.builtin && lead.value.owner_user_id === auth.user?.user_id)

watch(open, value => {
  if (!value) return
  title.value = chat.conversation?.title || ''
  artifactApi.list().then(({ items }) => { artifacts.value = items }).catch(() => {})
})
function saveTitle() {
  const value = title.value.trim()
  if (value && value !== chat.conversation.title) props.settings.save({ title: value })
  else title.value = chat.conversation.title
}
function ignore(promise) { promise.catch(() => {}) /* 请求层已经提示错误。 */ }
</script>

<template>
  <a-drawer v-model:open="open" title="对话设置" width="520">
    <a-form layout="vertical">
      <a-form-item v-if="chat.conversation" label="标题">
        <a-input v-model:value="title" :maxlength="120" :disabled="saving" @blur="saveTitle" @press-enter="$event.target.blur()" />
      </a-form-item>
      <a-form-item label="主智能体" extra="消息先交给它，由它决定自己处理还是请其他智能体参与">
        <div class="lead-row">
          <a-select :value="lead?.agent_id" :options="leads" show-search option-filter-prop="label" :disabled="saving" aria-label="主智能体" @change="id => settings.save({ lead_agent_id: id })" />
          <a-button v-if="editable" @click="$emit('edit-agent', lead)"><template #icon><EditOutlined /></template>编辑</a-button>
        </div>
      </a-form-item>
      <a-form-item label="可以参与的智能体" extra="留空时可以请任意智能体参与">
        <a-select :value="chat.settings.member_agent_ids" mode="multiple" :options="members" option-filter-prop="label" placeholder="不限制" :disabled="saving"
          aria-label="可以参与的智能体" @change="ids => settings.save({ member_agent_ids: ids })" />
      </a-form-item>
    </a-form>

    <section v-if="chat.conversation" class="drawer-section">
      <h3>收藏的消息</h3>
      <p class="drawer-hint">收藏的内容会作为固定上下文提供给智能体。</p>
      <a-empty v-if="!chat.favorites.length" description="暂无收藏" />
      <a-list v-else :data-source="chat.favorites">
        <template #renderItem="{ item }">
          <a-list-item>
            <a-list-item-meta :title="item.title || '收藏的消息'" :description="clip(item.content, 120)" />
            <template #actions>
              <a-switch size="small" :checked="item.enabled" :title="item.enabled ? '生效中，点击停用' : '已停用，点击启用'" aria-label="启用收藏"
                @change="enabled => ignore(chat.updateFavorite(item.favorite_id, { enabled }))" />
              <a-button type="text" size="small" danger aria-label="取消收藏" @click="ignore(chat.removeFavorite(item.favorite_id))"><template #icon><DeleteOutlined /></template></a-button>
            </template>
          </a-list-item>
        </template>
      </a-list>
    </section>

    <section v-if="recent.length" class="drawer-section">
      <h3>最近的任务</h3>
      <a-list :data-source="recent" size="small">
        <template #renderItem="{ item }">
          <a-list-item>
            <a-list-item-meta :title="clip(item.prompt || '任务', 60)" :description="formatDateTime(item.created_at)">
              <template #avatar><UserAvatar :size="28" :src="agents.avatar(item.lead_agent_id)" :name="agents.name(item.lead_agent_id)" /></template>
            </a-list-item-meta>
            <a-tag :color="statusColor(item.status)">{{ runStatusLabel(item.status) }}</a-tag>
          </a-list-item>
        </template>
      </a-list>
    </section>

    <section v-if="artifacts.length" class="drawer-section">
      <h3>上传的图片和产物</h3>
      <a-list :data-source="artifacts" size="small">
        <template #renderItem="{ item }">
          <a-list-item>
            <a-list-item-meta :title="item.filename" :description="`${item.content_type || '文件'} · ${item.size} 字节`">
              <template #avatar><FileTextOutlined /></template>
            </a-list-item-meta>
          </a-list-item>
        </template>
      </a-list>
    </section>
  </a-drawer>
</template>

<style scoped>
.lead-row { display: flex; gap: 8px; }
.lead-row > :first-child { flex: 1; min-width: 0; }
.drawer-hint { margin: -4px 0 8px; color: var(--muted); font-size: 12px; }
</style>
