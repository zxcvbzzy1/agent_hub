// 创建智能体和会话的方案。卡片用这里的函数准备表单和提交的内容。

const copy = value => value ? JSON.parse(JSON.stringify(value)) : null

/** 用户改过的内容优先于智能体提出的内容。keep 表示是否同时创建会话。 */
export function creationForm(creation) {
  const source = creation.draft || creation.proposal
  return { agent: copy(source.agent), conversation: copy(source.conversation), keep: Boolean(source.conversation) }
}

/** 已经创建的部分。上次只成功了一半时，重试不会再改变它。 */
export function createdParts(creation) {
  return { agent: Boolean(creation.result?.agent), conversation: Boolean(creation.result?.conversation) }
}

/** 检查表单，返回错误说明，没有问题时返回空字符串。 */
export function creationError(form) {
  if (form.agent && !form.agent.name.trim()) return '请填写智能体名称'
  if (form.conversation && form.keep && !form.agent && !form.conversation.lead_agent_id) return '请选择主智能体'
  return ''
}

export function creationPayload(form) {
  return { agent: form.agent, conversation: form.keep ? form.conversation : null }
}

/** 卡片上显示的结果，例如“已创建智能体和会话”。 */
export function creationTitle(creation) {
  if (creation.status === 'rejected') return '没有创建'
  const { agent, conversation } = creation.status === 'created' ? creation.result : creation.proposal
  const parts = [agent && '智能体', conversation && '会话'].filter(Boolean).join('和')
  return creation.status === 'created' ? `已创建${parts}` : `确认创建${parts}`
}

/** 确认按钮的文字，说明按下以后会发生什么。 */
export function creationAction(form) {
  return form.conversation && form.keep && form.conversation.message.trim() ? '创建并开始' : '创建'
}
