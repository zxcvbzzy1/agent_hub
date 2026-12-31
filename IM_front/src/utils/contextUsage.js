// Merge independently timestamped input and compaction snapshots per agent.
export function mergeContextUsage(items, event) {
  const payload = event.payload || {}
  if (!payload.agent_id) return items
  const map = new Map(items.map(item => [item.agent_id, item]))
  const old = map.get(payload.agent_id) || { agent_id: payload.agent_id }
  const at = value => value?.updated_at || value?.created_at || 0
  if (event.name === 'context.usage.updated' && at(payload) >= at(old)) {
    map.set(payload.agent_id, { ...payload, compaction: old.compaction })
  } else if (event.name.startsWith('context.compaction.') && at(payload) >= at(old.compaction)) {
    map.set(payload.agent_id, { ...old, agent_name: old.agent_name || payload.agent_name, compaction: payload })
  }
  return [...map.values()]
}

export function preferredContextAgent(items, current = '') {
  if (items.some(item => item.agent_id === current)) return current
  return (items.find(item => item.agent_type === 'planner') || items[0])?.agent_id || ''
}

const names = {
  system_prompt: '系统指令', available_tools: '工具定义', pinned_context: '固定上下文',
  long_term_memory: '长期记忆', skill: '技能', knowledge: '知识库', history: '对话历史', user_prompt: '当前任务', guidance: '运行中收到的消息',
  tool_output: '工具反馈', tool_feedback: '工具反馈', plan_observations: '计划观察',
  user: '当前任务', task: '当前状态', executors: '执行者状态', delegates: '可以委派的智能体',
  executor_status: '执行者状态', available_executors: '执行者定义', state: '当前状态',
  error: '错误反馈', run_workspace: '工作目录', message_format: '消息格式开销', other_input: '其他输入',
  images: '图像输入（估算）',
}
export const contextName = name => names[name] || name

/** 同名的部分合并成一类，按发送顺序排列。用量最多的几类使用分类色，其余使用 other。 */
export function groupModules(components, colors, other) {
  const groups = new Map()
  for (const { name, tokens } of components) groups.set(name, (groups.get(name) || 0) + tokens)
  const items = [...groups].filter(([, tokens]) => tokens > 0).map(([name, tokens]) => ({ name, tokens, label: contextName(name) }))
  const top = new Set([...items].sort((a, b) => b.tokens - a.tokens).slice(0, colors.length))
  let index = 0
  return items.map(item => ({ ...item, grouped: !top.has(item), color: top.has(item) ? colors[index++] : other }))
}

/** 图表里的分段：没有分类色的几类合并成“其他”，放在最后。 */
export function chartSegments(modules) {
  const rest = modules.filter(item => item.grouped)
  if (!rest.length) return modules
  const tokens = rest.reduce((sum, item) => sum + item.tokens, 0)
  return [...modules.filter(item => !item.grouped), { name: 'rest', label: '其他', tokens, color: rest[0].color }]
}
