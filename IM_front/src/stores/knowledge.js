import { defineStore } from 'pinia'
import { knowledgeApi } from '@/api/knowledge'

// 知识库列表。知识库页面和输入框里的范围选择共用。
export const useKnowledgeStore = defineStore('knowledge', {
  state: () => ({ items: [], loaded: false }),
  getters: { byId: state => new Map(state.items.map(item => [item.base_id, item])) },
  actions: {
    async fetch() {
      const { items } = await knowledgeApi.list()
      this.items = items
      this.loaded = true
    },
    async create(payload) {
      const { item } = await knowledgeApi.create(payload)
      await this.fetch()
      return item
    },
    async update(baseId, payload) {
      await knowledgeApi.update(baseId, payload)
      await this.fetch()
    },
    async remove(baseId) {
      await knowledgeApi.remove(baseId)
      this.items = this.items.filter(item => item.base_id !== baseId)
    },
  },
})
