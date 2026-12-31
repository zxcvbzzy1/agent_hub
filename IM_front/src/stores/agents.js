import { defineStore } from 'pinia'
import { agentApi } from '@/api/agents'
import { artifactApi } from '@/api/im'
import { fileToBase64 } from '@/utils/download'

export const useAgentStore = defineStore('agents', {
  state: () => ({ items: [], tools: [] }),
  getters: {
    byId: state => new Map(state.items.map(agent => [agent.agent_id, agent])),
    executors: state => state.items.filter(agent => agent.agent_type === 'executor'),
  },
  actions: {
    async fetch() {
      const { items } = await agentApi.list()
      this.items = items
    },
    async fetchTools() {
      if (this.tools.length) return
      const { items } = await agentApi.tools()
      this.tools = items
    },
    // 任务里的临时智能体不在列表中，用卡片上的名称代替。
    name(agentId, fallback = '') { return this.byId.get(agentId)?.name || fallback || '智能体' },
    avatar(agentId) { return this.byId.get(agentId)?.metadata?.avatar_url || '' },
    async create(payload) {
      const { item } = await agentApi.create(payload)
      await this.fetch()
      return item
    },
    async update(agentId, payload) {
      await agentApi.update(agentId, payload)
      await this.fetch()
    },
    async remove(agentId) {
      await agentApi.remove(agentId)
      await this.fetch()
    },
    async uploadAvatar(file) {
      const { item } = await artifactApi.upload({
        filename: file.name, content_base64: await fileToBase64(file), content_type: file.type,
      })
      return item.url
    },
  },
})
