// 内置工具的中文名称。没有登记的工具直接显示原名。
const labels = {
  create_agent: '创建智能体', create_conversation: '派发子会话', bash: '执行命令', file: '读写文件',
  recall_skill: '召回技能', diff_editor: '协同修改文件', deploy: '部署网页或服务', inline_artifact: '展示产物',
  load_images: '查看图片', ask_user: '向用户提问', send_message: '给用户发消息', manage_memory: '管理长期记忆', delegate_agent: '请其他智能体参与',
  wait_agents: '等待其他智能体', stop_agent: '停掉其他智能体',
  send_conversation_message: '给其他会话发消息', read_conversation: '查看其他会话',
  search_knowledge: '查找知识库', read_knowledge: '阅读知识库资料',
}

// 这些工具本来就要用户填写或确认内容，或者只是给用户发消息、等待和停止自己请来的智能体，不能设置审批。和 agent_flow 的 FIXED_TOOLS 一致。
export const FIXED_TOOLS = ['ask_user', 'send_message', 'create_agent', 'wait_agents', 'stop_agent']

export function toolLabel(name) { return labels[name] || name }

// 由系统决定是否提供的工具，不能分配给新智能体。和 agent_flow 的 MANAGED_TOOLS 一致。
export const MANAGED_TOOLS = ['ask_user', 'send_message', 'delegate_agent', 'wait_agents', 'stop_agent', 'load_images', 'manage_memory',
  'create_agent', 'create_conversation',
  'send_conversation_message', 'read_conversation',
  'search_knowledge', 'read_knowledge']
