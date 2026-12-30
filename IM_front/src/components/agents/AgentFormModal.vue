<script setup>
import { computed, ref, watch } from 'vue'
import { CloudUploadOutlined } from '@ant-design/icons-vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAgentForm } from '@/composables/useAgentForm'
import { useAgentStore } from '@/stores/agents'
import AgentBuilder from './AgentBuilder.vue'
import BashPolicy from './BashPolicy.vue'
import ToolPicker from './ToolPicker.vue'

const props = defineProps({ agent: { type: Object, default: null } })
const open = defineModel('open', { type: Boolean, default: false })
const agents = useAgentStore()
const { form, saving, uploading, reset, fill, submit, uploadAvatar } = useAgentForm()
const tab = ref('form')
const usesBash = computed(() => form.tool_names.includes('bash')
  || agents.tools.some(tool => tool.name === 'bash' && form.tool_fields.includes(tool.field)))

watch(open, value => {
  if (!value) return
  tab.value = 'form'
  reset(props.agent)
  agents.fetchTools().catch(() => {})
})
function changeType(type) {
  form.agent_type = type
  if (type === 'planner') form.model_kind = 'llm'
}
function applyDraft(draft) {
  fill(draft)
  tab.value = 'form'
}
async function save() { if (await submit(props.agent?.agent_id)) open.value = false }
</script>

<template>
  <a-modal v-model:open="open" :title="agent ? '编辑智能体' : '创建智能体'" :footer="null" destroy-on-close>
    <a-tabs v-model:active-key="tab">
      <a-tab-pane key="form" :tab="agent ? '配置' : '表单创建'">
        <a-form layout="vertical" @submit.prevent="save">
          <a-form-item label="头像">
            <div class="agent-avatar-upload">
              <UserAvatar :size="56" :src="form.avatar_url" :name="form.name" />
              <a-upload :show-upload-list="false" :before-upload="uploadAvatar" accept="image/*">
                <a-button :loading="uploading"><template #icon><CloudUploadOutlined /></template>上传头像</a-button>
              </a-upload>
              <a-button v-if="form.avatar_url" type="text" size="small" @click="form.avatar_url = ''">清除</a-button>
            </div>
          </a-form-item>
          <a-form-item label="名称" required><a-input v-model:value="form.name" placeholder="例如：前端组件工程师" /></a-form-item>
          <a-form-item label="类型">
            <a-segmented :value="form.agent_type" :options="[{ label: '执行', value: 'executor' }, { label: '规划', value: 'planner' }]"
              :disabled="Boolean(agent)" @change="changeType" />
            <small class="form-hint">{{ agent ? '创建后不能更改类型' : '执行智能体使用工具完成工作，规划智能体拆分步骤并分配' }}</small>
          </a-form-item>
          <a-form-item v-if="form.agent_type === 'executor'" label="模型能力">
            <a-segmented v-model:value="form.model_kind" :options="[{ label: '文字', value: 'llm' }, { label: '文字和图片', value: 'vlm' }]" />
          </a-form-item>
          <a-form-item label="能力描述" extra="其他智能体根据这段描述决定是否请它参与">
            <a-input v-model:value="form.description" placeholder="擅长方向、可以承担的任务" />
          </a-form-item>
          <a-form-item label="能力标签">
            <a-select v-model:value="form.tags" mode="tags" :token-separators="[',', '，']" placeholder="1～2 个标签，如 前端、测试" />
          </a-form-item>
          <a-form-item label="角色提示词"><a-textarea v-model:value="form.role_prompt" :auto-size="{ minRows: 4, maxRows: 8 }" /></a-form-item>
          <template v-if="form.agent_type === 'executor'">
            <a-form-item label="可用工具"><ToolPicker v-model:selected="form.tool_names" :tools="agents.tools" /></a-form-item>
            <a-form-item v-if="usesBash" label="命令安全"><BashPolicy v-model:policy="form.bash" /></a-form-item>
          </template>
          <a-button type="primary" html-type="submit" block :loading="saving" :disabled="uploading">{{ agent ? '保存修改' : '创建' }}</a-button>
        </a-form>
      </a-tab-pane>
      <a-tab-pane v-if="!agent" key="chat" tab="对话式创建"><AgentBuilder @apply="applyDraft" /></a-tab-pane>
    </a-tabs>
  </a-modal>
</template>

<style scoped>
.form-hint { display: block; margin-top: 4px; color: var(--muted); font-size: 12px; }
</style>
