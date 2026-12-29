import { reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import { useAgentStore } from '@/stores/agents'

const emptyForm = () => ({ name: '', agent_type: 'executor', model_kind: 'llm', description: '', role_prompt: '', avatar_url: '',
  tags: [], tool_names: [], tool_fields: [], bash: { danger_policy: 'reject', auto_confirm: 'ask' } })

/** 创建和编辑智能体的表单。 */
export function useAgentForm() {
  const agents = useAgentStore()
  const form = reactive(emptyForm())
  const saving = ref(false)
  const uploading = ref(false)

  function reset(agent) {
    const { model_kind, description, avatar_url, tags, tool_settings: settings } = agent?.metadata || {}
    Object.assign(form, emptyForm())
    if (!agent) return
    fill({ ...agent, model_kind, description, avatar_url, tags })
    form.bash = { ...form.bash, ...settings?.bash }
  }
  /** 用已有的值填表单，没有给出的字段保持不变。 */
  function fill(values) {
    for (const key of Object.keys(emptyForm())) if (values[key] != null) form[key] = JSON.parse(JSON.stringify(values[key]))
    if (form.agent_type === 'planner') form.model_kind = 'llm'
  }
  function payload() {
    const executor = form.agent_type === 'executor'
    return {
      name: form.name.trim(), role_prompt: form.role_prompt,
      tool_names: executor ? form.tool_names : [], tool_fields: executor ? form.tool_fields : [],
      metadata: { model_kind: executor ? form.model_kind : 'llm', description: form.description,
        tags: form.tags, avatar_url: form.avatar_url, tool_settings: { bash: form.bash } },
    }
  }

  async function submit(agentId) {
    if (!form.name.trim()) { message.warning('请输入名称'); return false }
    saving.value = true
    try {
      if (agentId) await agents.update(agentId, payload())
      else await agents.create({ ...payload(), agent_type: form.agent_type })
      message.success(agentId ? '智能体已更新' : '智能体已创建')
      return true
    } catch { return false /* 请求层已经提示错误，表单内容仍然保留。 */ } finally { saving.value = false }
  }

  // 返回 false，阻止上传组件自己发请求。
  function uploadAvatar(file) {
    uploading.value = true
    agents.uploadAvatar(file).then(url => { form.avatar_url = url }).catch(() => {}).finally(() => { uploading.value = false })
    return false
  }
  return { form, saving, uploading, reset, fill, submit, uploadAvatar }
}
