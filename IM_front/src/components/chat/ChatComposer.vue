<script setup>
import { computed, nextTick, ref, watch } from 'vue'
import { ExpandAltOutlined, SendOutlined } from '@ant-design/icons-vue'
import ComposerPlan from '@/components/ComposerPlan.vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { hasTeam, isActive, planView } from '@/utils/runs'
import AgentCards from './AgentCards.vue'
import ComposerRefs from './ComposerRefs.vue'
import ComposerTools from './ComposerTools.vue'

const props = defineProps({
  composer: { type: Object, required: true }, files: { type: Object, required: true },
  settings: { type: Object, required: true }, usage: { type: Object, required: true },
})
const emit = defineEmits(['select-agent', 'sent'])
const agents = useAgentStore()
const chat = useChatStore()
const input = ref(null)
const editor = ref(null)
const expanded = ref(false)

const { draft, sending, candidates } = props.composer
const plan = computed(() => planView(chat.run))
const team = computed(() => isActive(chat.run) && hasTeam(chat.run))
const blocked = computed(() => props.files.busy.value || props.settings.saving.value || props.settings.importing.value)
const placeholder = '输入消息。输入 @ 可以指定智能体，Ctrl / ⌘ + Enter 发送'
const agentName = id => id ? agents.name(id, chat.run?.agents?.find(card => card.agent_id === id)?.agent_name) : '未指定'

function focus() { nextTick(() => input.value?.focus()) }
function choose(agent) { props.composer.mention(agent); focus() }
async function send() {
  if (blocked.value || !await props.composer.send()) return
  expanded.value = false
  emit('sent')
}
function keydown(event) {
  if (event.key !== 'Enter' || !(event.ctrlKey || event.metaKey)) return
  event.preventDefault()
  send()
}
watch(expanded, open => { if (open) nextTick(() => editor.value?.focus({ cursor: 'end' })) })
defineExpose({ focus })
</script>

<template>
  <div class="composer-dock">
    <AgentCards v-if="team" :run="chat.run" compact @select="card => $emit('select-agent', chat.run, card)" />
    <ComposerPlan :plan="plan" :target-key="chat.scopeKey" :agent-name="agentName" />
    <footer class="composer">
      <ComposerRefs :draft="draft" @remove="key => { draft[key] = null }" />
      <div class="mention-wrap">
        <div v-if="candidates.length" class="mention-popover">
          <button v-for="agent in candidates" :key="agent.agent_id" @click="choose(agent)">
            <UserAvatar :size="24" :src="agent.metadata?.avatar_url" :name="agent.name" /><span>{{ agent.name }}</span>
          </button>
        </div>
        <a-textarea ref="input" :disabled="sending" :value="draft.text" :auto-size="{ minRows: 2, maxRows: 6 }" :placeholder="placeholder"
          aria-label="消息" @input="event => composer.input(event.target.value)" @keydown="keydown" />
        <a-button class="composer-expand-btn" type="text" size="small" title="展开输入" aria-label="展开输入" @click="expanded = true"><template #icon><ExpandAltOutlined /></template></a-button>
      </div>
      <div class="composer-actions">
        <div class="composer-tools"><ComposerTools :composer="composer" :files="files" :settings="settings" :usage="usage" :active="!expanded" /></div>
        <a-button type="primary" :loading="sending" :disabled="blocked" @click="send"><template #icon><SendOutlined /></template>发送</a-button>
      </div>
    </footer>

    <a-modal v-model:open="expanded" title="编辑消息" wrap-class-name="composer-expand-modal" :footer="null" destroy-on-close>
      <div class="expanded-composer-input">
        <ComposerRefs :draft="draft" @remove="key => { draft[key] = null }" />
        <a-textarea ref="editor" v-model:value="draft.text" :disabled="sending" class="composer-expand-editor" :placeholder="placeholder" aria-label="消息" @keydown="keydown" />
      </div>
      <div class="composer-expand-foot">
        <div class="composer-tools"><ComposerTools :composer="composer" :files="files" :settings="settings" :usage="usage" :active="expanded" /></div>
        <a-space>
          <a-button @click="expanded = false">收起</a-button>
          <a-button type="primary" :loading="sending" :disabled="blocked" @click="send"><template #icon><SendOutlined /></template>发送</a-button>
        </a-space>
      </div>
    </a-modal>
  </div>
</template>

<style scoped>
.composer-dock { position: absolute; right: 16px; bottom: 16px; left: 16px; z-index: 11; display: grid; gap: 8px; max-width: max(55vw, 640px); margin: auto; }
.composer-dock > .composer-plan { padding: 0 12px; }
.composer { position: static; width: 100%; margin: 0; }
.expanded-composer-input { display: flex; flex: 1 1 auto; flex-direction: column; gap: 12px; min-height: 0; }
.composer-actions { flex-direction: row; align-items: center; }
.composer-expand-foot { gap: 12px; }
.composer-tools { display: flex; align-items: center; gap: 8px; min-width: 0; }
@media (max-width: 760px) {
  .composer-dock { max-width: none; }
  .composer-tools { flex-wrap: wrap; }
}
</style>
