import { defineStore } from 'pinia'
import { conversationApi } from '@/api/im'

const SEEN_KEY = 'im-unread-lastseen-v1'
const POLL_INTERVAL = 10000

function loadSeen() {
  try { return JSON.parse(localStorage.getItem(SEEN_KEY)) || {} } catch { return {} }
}

export const useConversationStore = defineStore('conversations', {
  state: () => ({
    items: [],
    counts: {}, // 会话编号 -> 消息数
    seen: loadSeen(),
    currentId: '',
    timer: null,
  }),
  getters: {
    current: state => state.items.find(item => item.conversation_id === state.currentId) || null,
    groups: state => {
      const sorted = [...state.items].sort((a, b) => b.updated_at - a.updated_at)
      return {
        pinned: sorted.filter(item => item.pinned && !item.archived),
        normal: sorted.filter(item => !item.pinned && !item.archived),
        archived: sorted.filter(item => item.archived),
      }
    },
  },
  actions: {
    async fetch() {
      const { items } = await conversationApi.list()
      this.items = items
      return items
    },
    /** 合并一个会话的新内容。列表里没有时放进去。 */
    apply(conversation) {
      const index = this.items.findIndex(item => item.conversation_id === conversation.conversation_id)
      if (index < 0) this.items.push(conversation)
      else this.items[index] = { ...this.items[index], ...conversation }
    },
    async create(payload) {
      const { item } = await conversationApi.create(payload)
      this.apply(item)
      return item
    },
    async update(conversationId, changes) {
      const { item } = await conversationApi.update(conversationId, changes)
      this.apply(item)
      return item
    },
    async remove(conversationId) {
      await conversationApi.remove(conversationId)
      this.items = this.items.filter(item => item.conversation_id !== conversationId)
      if (this.currentId === conversationId) this.currentId = ''
    },
    touch(message) {
      const item = this.items.find(entry => entry.conversation_id === message.conversation_id)
      if (item && message.created_at >= (item.last_message?.created_at || 0)) {
        this.apply({ ...item, last_message: message, updated_at: Math.max(item.updated_at, message.created_at) })
      }
    },
    unread(conversationId) {
      if (conversationId === this.currentId) return 0
      return Math.max(0, (this.counts[conversationId] || 0) - (this.seen[conversationId] ?? Infinity))
    },
    async fetchActivity() {
      const { items } = await conversationApi.activity()
      this.counts = Object.fromEntries(items.map(item => [item.conversation_id, item.message_count]))
      const seen = {}
      for (const [id, count] of Object.entries(this.counts)) {
        // 第一次见到的会话以当前数量为准，历史消息不算未读。
        seen[id] = id === this.currentId ? count : this.seen[id] ?? count
      }
      this.seen = seen
      try { localStorage.setItem(SEEN_KEY, JSON.stringify(seen)) } catch { /* 存储不可用时只在本页有效。 */ }
    },
    startPolling() {
      this.stopPolling()
      const poll = () => { if (document.visibilityState === 'visible') this.fetchActivity().catch(() => {}) }
      poll()
      this.timer = setInterval(poll, POLL_INTERVAL)
    },
    stopPolling() {
      clearInterval(this.timer)
      this.timer = null
    },
  },
})
