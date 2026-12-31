<script setup>
import { computed, toRef, watch } from 'vue'
import { message as notice } from 'ant-design-vue'
import { CheckOutlined, CloseOutlined, UserAddOutlined } from '@ant-design/icons-vue'
import { useChatItemState, useTimelineActivity } from '@/composables/useChatPage'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { createdParts, creationAction, creationError, creationForm, creationPayload, creationTitle } from '@/utils/creation'
import { MANAGED_TOOLS, toolLabel } from '@/utils/toolNames'

// 智能体提出的创建方案。用户可以先修改，确认后才会创建。
const props = defineProps({ creation: { type: Object, required: true } })
const agents = useAgentStore()
const chat = useChatStore()
const { state: ui } = useChatItemState(`creation:${props.creation.confirmation_id}`, () => ({
  form: creationForm(props.creation), sending: '',
}))
const form = toRef(ui, 'form')
const sending = toRef(ui, 'sending')
useTimelineActivity(() => Boolean(sending.value))

const pending = computed(() => props.creation.status === 'pending')
const created = computed(() => props.creation.status === 'created')
const parts = computed(() => createdParts(props.creation))
const title = computed(() => creationTitle(props.creation))
const agent = computed(() => props.creation.result?.agent)
const conversation = computed(() => props.creation.result?.conversation)
const names = computed(() => [agent.value?.name, conversation.value?.title].filter(Boolean).join(' · '))
// 方案里的智能体可能刚刚被删除，也要列出来，让用户可以去掉。
const hasMembers = computed(() => Boolean(creationForm(props.creation).conversation?.member_agent_ids?.length))
const memberOptions = computed(() => [...new Set([...agents.executors.map(item => item.agent_id), ...form.value.conversation.member_agent_ids])]
  .map(id => ({ value: id, label: agents.name(id, '已删除的智能体') })))
const leads = computed(() => agents.items.map(item => ({ value: item.agent_id, label: item.name })))
const executor = computed(() => form.value.agent?.agent_type !== 'planner')
// 提问工具始终可用，不用选，提交时仍然保留。
const tools = computed({
  get: () => (form.value.agent?.tool_names || []).filter(name => !MANAGED_TOOLS.includes(name)),
  set: names => { form.value.agent.tool_names = [...form.value.agent.tool_names.filter(name => MANAGED_TOOLS.includes(name)), ...names] },
})
const toolOptions = computed(() => [...new Set([...agents.tools.map(tool => tool.name), ...tools.value])]
  .filter(name => !MANAGED_TOOLS.includes(name)).map(name => ({ value: name, label: toolLabel(name) })))

// 只创建了一半时，已经创建的部分以服务器保存的内容为准。
watch(() => props.creation.draft, draft => { if (draft) form.value = creationForm(props.creation) })
watch(() => props.creation.status, () => { if (pending.value) agents.fetchTools().catch(() => {}) }, { immediate: true })

async function run(kind, work) {
  if (sending.value) return
  sending.value = kind
  try { await work() } catch { /* 请求层已经提示错误，卡片保留填写的内容。 */ } finally { sending.value = '' }
}
function create() {
  const error = creationError(form.value)
  if (error) { notice.warning(error); return }
  run('create', () => chat.confirmCreation(props.creation, creationPayload(form.value)))
}
function reject() { run('reject', () => chat.rejectCreation(props.creation)) }
function openConversation() { chat.reveal(conversation.value.conversation_id).catch(() => {}) }
</script>

<template>
  <section class="creation-card" :aria-label="title">
    <header>
      <span class="creation-icon" :class="{ done: created }">
        <CheckOutlined v-if="created" /><CloseOutlined v-else-if="!pending" /><UserAddOutlined v-else />
      </span>
      <div class="creation-title">
        <strong>{{ title }}</strong>
        <span v-if="pending">创建前可以直接修改下面的内容</span>
        <span v-else>{{ created ? names : creation.reason }}</span>
      </div>
      <a-tag v-if="pending" color="warning">等你确认</a-tag>
      <a-button v-else-if="conversation" type="primary" @click="openConversation">打开会话</a-button>
      <a-button v-else-if="agent" @click="chat.openDraft(agent.agent_id)">和它对话</a-button>
    </header>

    <template v-if="pending">
      <a-alert v-if="creation.error" type="error" show-icon :message="creation.error" />
      <fieldset v-if="form.agent" :disabled="Boolean(sending) || parts.agent">
        <legend>{{ executor ? '智能体' : '规划智能体' }}<small v-if="parts.agent">已创建</small></legend>
        <label class="creation-row"><span>名称</span><a-input v-model:value="form.agent.name" :maxlength="60" :disabled="parts.agent" /></label>
        <label class="creation-row"><span>能力</span><a-input v-model:value="form.agent.description" :disabled="parts.agent" /></label>
        <label class="creation-row" v-if="executor">
          <span>工具</span>
          <a-select v-model:value="tools" mode="multiple" :options="toolOptions" option-filter-prop="label" placeholder="不使用工具" :disabled="parts.agent" aria-label="工具" />
        </label>
        <details>
          <summary>提示词<span>查看并修改</span></summary>
          <a-textarea v-model:value="form.agent.role_prompt" :auto-size="{ minRows: 4, maxRows: 14 }" :disabled="parts.agent" aria-label="提示词" />
        </details>
      </fieldset>
      <fieldset v-if="form.conversation" :disabled="Boolean(sending) || parts.conversation">
        <legend>
          会话<a-checkbox v-if="form.agent" v-model:checked="form.keep" :disabled="parts.conversation">同时创建会话</a-checkbox>
        </legend>
        <template v-if="form.keep">
          <label class="creation-row"><span>标题</span><a-input v-model:value="form.conversation.title" :maxlength="120" /></label>
          <div v-if="form.agent" class="creation-row"><span>主智能体</span><strong>{{ form.agent.name || '新建的智能体' }}</strong></div>
          <label class="creation-row" v-else><span>主智能体</span><a-select v-model:value="form.conversation.lead_agent_id" :options="leads" show-search option-filter-prop="label" aria-label="主智能体" /></label>
          <label v-if="hasMembers" class="creation-row">
            <span>可以参与</span>
            <a-select v-model:value="form.conversation.member_agent_ids" mode="multiple" :options="memberOptions" option-filter-prop="label" placeholder="不限制" aria-label="可以参与的智能体" />
          </label>
          <div v-if="form.conversation.mode === 'plan'" class="creation-row"><span>执行方式</span><strong>先做计划</strong></div>
          <label class="creation-row"><span>第一条消息</span><a-textarea v-model:value="form.conversation.message" :auto-size="{ minRows: 2, maxRows: 8 }" placeholder="不填时只创建会话" /></label>
        </template>
      </fieldset>
      <footer>
        <span>{{ creationAction(form) === '创建并开始' ? '确认后创建并开始，完成后结果会送回这里' : '确认后才会创建' }}</span>
        <div>
          <a-button :loading="sending === 'reject'" :disabled="Boolean(sending) || parts.agent" @click="reject">不创建</a-button>
          <a-button type="primary" :loading="sending === 'create'" :disabled="Boolean(sending)" @click="create">{{ creation.error ? '重试' : creationAction(form) }}</a-button>
        </div>
      </footer>
    </template>
  </section>
</template>

<style scoped>
.creation-card { width: 640px; max-width: 100%; overflow: hidden; background: var(--panel); border: 1px solid var(--line); border-radius: 16px; }
header { display: flex; align-items: center; gap: 12px; padding: 14px 18px; }
header .ant-tag { margin: 0; }
.creation-icon { display: grid; flex: 0 0 auto; place-items: center; width: 36px; height: 36px; border-radius: 11px; color: var(--accent); background: var(--accent-soft); font-size: 17px; }
.creation-icon.done { color: var(--success); background: var(--success-soft); }
.creation-title { flex: 1; min-width: 0; }
.creation-title strong { display: block; font-weight: 600; }
.creation-title span { display: block; color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
.ant-alert { margin: 0 18px 14px; }
fieldset { display: grid; gap: 12px; min-width: 0; margin: 0; padding: 14px 18px; border: 0; border-top: 1px solid var(--line); }
legend { display: flex; float: left; align-items: center; gap: 12px; width: 100%; margin: 0; padding: 0; font-size: 13px; font-weight: 600; }
legend small { color: var(--success); font-size: 12px; font-weight: 400; }
legend .ant-checkbox-wrapper { font-size: 12px; font-weight: 400; }
.creation-row { display: grid; grid-template-columns: 76px minmax(0, 1fr); gap: 12px; align-items: center; }
.creation-row > span { color: var(--muted); font-size: 12px; }
.creation-row strong { font-weight: 500; overflow-wrap: anywhere; }
.creation-row:has(textarea) { align-items: start; }
.creation-row:has(textarea) > span { padding-top: 7px; }
details { min-width: 0; }
summary { display: flex; gap: 12px; align-items: center; color: var(--muted); font-size: 12px; cursor: pointer; }
summary span { color: var(--accent); text-decoration: underline; text-underline-offset: 2px; }
summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
details[open] summary { margin-bottom: 8px; }
footer { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; padding: 12px 18px; border-top: 1px solid var(--line); background: var(--panel-soft); }
footer > span { color: var(--muted); font-size: 12px; }
footer > div { display: flex; gap: 8px; margin-left: auto; }
@media (max-width: 760px) {
  header, fieldset, footer { padding-inline: 14px; }
  .ant-alert { margin-inline: 14px; }
  .creation-row { grid-template-columns: minmax(0, 1fr); gap: 4px; }
  .creation-row:has(textarea) > span { padding-top: 0; }
}
</style>
