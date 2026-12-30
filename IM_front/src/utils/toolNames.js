// 内置工具的中文名称。没有登记的工具直接显示原名。
const labels = {
  create_agent: '创建智能体', create_conversation: '创建会话', bash: '执行命令', file: '读写文件',
  recall_skill: '召回技能', diff_editor: '协同修改文件', deploy: '部署网页或服务', inline_artifact: '展示产物',
  load_images: '查看图片', ask_user: '向用户提问', manage_memory: '管理长期记忆', delegate_agent: '请其他智能体参与',
  search_knowledge: '查找知识库', read_knowledge: '阅读知识库资料',
}

export function toolLabel(name) { return labels[name] || name }

// 由系统决定是否提供的工具，不能分配给新智能体。和 agent_flow 的 MANAGED_TOOLS 一致。
export const MANAGED_TOOLS = ['ask_user', 'delegate_agent', 'load_images', 'manage_memory', 'create_agent', 'create_conversation',
  'search_knowledge', 'read_knowledge']
