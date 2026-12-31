import { defineStore } from 'pinia'
import { markRaw } from 'vue'
import { API_BASE_URL } from '@/api/http'
import { conversationApi, favoriteApi, messageApi, runApi } from '@/api/im'
import { useAgentStore } from '@/stores/agents'
import { useConversationStore } from '@/stores/conversations'
import { handleChatEvent } from '@/stores/chatEvents'
import { dispatchCard } from '@/utils/dispatch'
import { EventStream } from '@/utils/eventStream'
import { redirectToLogin, sessionToken } from '@/utils/session'
import { allKnowledge } from '@/utils/knowledge'
import { isStale } from '@/utils/messages'
import { latestRun, mergeRun, pendingConfirmations } from '@/utils/runs'

// 内置助手，新会话默认由它接收消息
export const ASSISTANT_ID = 'agenthub_assistant'
const PAGE_SIZE = 30
const byTime = (a, b) => a.created_at - b.created_at || a.message_id.localeCompare(b.message_id)

// 会话的审批设置：已经允许的操作、完全访问、工具名单
const noAccess = () => ({ items: [], full_access: false, tools: {} })
let accessRequest = 0 // 只采用最后一次请求的结果
let draftAccess = null // 新会话还没有保存成功的审批设置：{ id, changes }

const newDraft = (leadAgentId = ASSISTANT_ID) => ({
  lead_agent_id: leadAgentId, member_agent_ids: [], mode: 'react', memory_write_enabled: false,
  workspace: { path: '' }, knowledge: allKnowledge(), access: noAccess(),
})

const emptyView = () => ({
  messages: [], hasMore: false, loadingOlder: false,
  runs: {}, calls: {}, confirmations: [], favorites: [], savedAccess: noAccess(),
  contextEvent: null, // 最近一条上下文用量事件
  streamStatus: 'closed',
})

// 当前打开的会话：消息、任务和实时事件。还没有创建的会话只有 draft。
export const useChatStore = defineStore('chat', {
  state: () => ({
    draft: newDraft(), draftKey: 0, deletedFileIds: [],
    revision: 0, // 每次切换会话加一，用来丢弃晚到的响应
    opened: 0, // 每次打开会话加一，界面据此滚动到底部
    stream: null,
    ...emptyView(),
  }),
  getters: {
    conversation: () => useConversationStore().current,
    settings() { return this.conversation || this.draft },
    scopeKey() { return this.conversation ? `conversation:${this.conversation.conversation_id}` : `draft:${this.draftKey}` },
    // 任务进行中发送、智能体还没有读到的消息，显示在输入框上方
    queued: state => state.messages.filter(item => item.status === 'queued'),
    history: state => state.messages.filter(item => item.status !== 'queued'),
    run(state) { return latestRun(state.runs, this.conversation?.conversation_id) },
    access() { return this.conversation ? this.savedAccess : this.draft.access },
    // 等待允许的操作，先请求的在前。其他种类的确认在消息里用卡片处理。
    approvals: state => state.confirmations.filter(item => item.kind === 'approval').sort((a, b) => a.created_at - b.created_at),
  },
  actions: {
    reset() {
      this.closeStream()
      this.revision++
      Object.assign(this, emptyView())
    },
    openDraft(leadAgentId = ASSISTANT_ID) {
      this.reset()
      useConversationStore().currentId = ''
      this.draft = newDraft(leadAgentId)
      this.draftKey++
    },
    async open(conversationId) {
      this.reset()
      useConversationStore().currentId = conversationId
      this.connect(conversationId)
      await this.load(conversationId)
      this.opened++
    },
    /** 打开不一定在列表里的会话，例如刚刚由智能体创建的。 */
    async reveal(conversationId) {
      const conversations = useConversationStore()
      if (!conversations.items.some(item => item.conversation_id === conversationId)) await conversations.fetch()
      await this.open(conversationId)
    },
    async load(conversationId) {
      const revision = this.revision
      this.loadAccess().catch(() => {})
      const known = new Set(this.messages.map(item => item.message_id))
      const [page, tasks, favorites] = await Promise.all([
        conversationApi.messages(conversationId, { limit: PAGE_SIZE }),
        conversationApi.runs(conversationId), favoriteApi.list(conversationId),
      ])
      if (revision !== this.revision) return
      if (!known.size) this.hasMore = page.has_more
      this.replaceLatest(page.items, known)
      for (const run of tasks.items) this.runs = mergeRun(this.runs, run)
      this.favorites = favorites.items
      await this.syncConfirmations()
    },
    /** 用最新一页替换对应时间段。更早的已加载内容保留，被删除的回复随之消失。 */
    replaceLatest(items, known) {
      const loaded = new Set(items.map(item => item.message_id))
      const kept = this.messages.filter(item => !loaded.has(item.message_id)
        // 读取期间实时到达的消息不在这一页里，也要保留。
        && (!known.has(item.message_id) || (items.length && byTime(item, items[0]) < 0)))
      this.messages = [...kept, ...items].sort(byTime)
    },
    async refresh() { if (this.conversation) await this.load(this.conversation.conversation_id) },
    async loadOlder() {
      if (this.loadingOlder || !this.hasMore || !this.messages.length) return
      const revision = this.revision
      this.loadingOlder = true
      try {
        const page = await conversationApi.messages(this.conversation.conversation_id,
          { limit: PAGE_SIZE, before_id: this.messages[0].message_id })
        if (revision !== this.revision) return
        const known = new Set(this.messages.map(item => item.message_id))
        this.messages = [...page.items.filter(item => !known.has(item.message_id)), ...this.messages]
        this.hasMore = page.has_more
      } finally {
        if (revision === this.revision) this.loadingOlder = false
      }
    },
    mergeMessage(message) {
      if (isStale(this.messages.find(item => item.message_id === message.message_id), message)) return
      const others = this.messages.filter(item => item.message_id !== message.message_id)
      this.messages = [...others, message].sort(byTime)
      const conversations = useConversationStore()
      conversations.touch(message)
      // 主智能体刚刚派发的子会话还不在列表里。
      const child = dispatchCard(message)?.conversation_id
      if (child && !conversations.items.some(item => item.conversation_id === child)) conversations.fetch().catch(() => {})
    },
    removeMessage(messageId) { this.messages = this.messages.filter(item => item.message_id !== messageId) },
    setMetadata(messageId, metadata) {
      this.messages = this.messages.map(item => item.message_id === messageId ? { ...item, metadata } : item)
    },
    /** 再点一次相同的评价表示取消。 */
    async rate(message, rating) {
      const { item } = await messageApi.rate(message.message_id, message.metadata.rating === rating ? '' : rating)
      this.setMetadata(item.message_id, item.metadata)
    },
    applyRun(run) {
      const before = pendingConfirmations(this.runs[run.run_id]).join()
      this.runs = mergeRun(this.runs, run)
      const saved = this.runs[run.run_id]
      this.messages = this.messages.map(item => item.message_id === run.message_id
        ? { ...item, run_id: run.run_id, status: saved.status } : item)
      if (before !== pendingConfirmations(saved).join()) this.syncConfirmations().catch(() => {})
    },
    async refreshRun(runId) {
      const revision = this.revision
      const { item } = await runApi.get(runId)
      if (revision === this.revision) this.applyRun(item)
    },
    /** 审批内容不在事件里，按任务卡片上的编号查询。 */
    async syncConfirmations() {
      const revision = this.revision
      const waiting = Object.values(this.runs).filter(run => pendingConfirmations(run).length)
      const responses = await Promise.all(waiting.map(run => runApi.confirmations(run.run_id)))
      if (revision !== this.revision) return
      this.confirmations = responses.flatMap(response => response.items).filter(item => item.status === 'pending')
    },
    loadAccess() { return this.receiveAccess(conversationApi.permissions(this.conversation.conversation_id)) },
    async receiveAccess(request) {
      const [revision, sequence] = [this.revision, ++accessRequest]
      const { items, full_access, tools } = await request
      if (revision === this.revision && sequence === accessRequest) this.savedAccess = { items, full_access, tools }
    },
    /** changes: { full_access, tools }，只修改给出的部分。现在已经允许的等待项由后端一起通过。 */
    async updateAccess(changes) {
      if (!this.conversation) {
        const tools = Object.entries({ ...this.draft.access.tools, ...changes.tools }).filter(([, rule]) => rule)
        Object.assign(this.draft.access, changes, { tools: Object.fromEntries(tools) })
        return
      }
      await this.receiveAccess(conversationApi.updatePermissions(this.conversation.conversation_id, changes))
      await this.syncConfirmations()
    },
    /** 保存新会话在创建之前选好的设置。失败时抛出错误，调用方不能接着发送消息，否则任务会按默认规则执行。 */
    async saveDraftAccess() {
      if (draftAccess?.id !== this.conversation?.conversation_id) return
      await this.updateAccess(draftAccess.changes)
      draftAccess = null
    },
    async revokePermission(permissionId) {
      await conversationApi.revokePermission(this.conversation.conversation_id, permissionId)
      await this.loadAccess()
    },
    connect(conversationId) {
      const revision = this.revision
      const guard = work => (...args) => { if (revision === this.revision) work(...args) }
      let replaying = false
      const url = new URL(API_BASE_URL + conversationApi.eventsPath(conversationId), window.location.href)
      this.stream = markRaw(new EventStream(url.toString(), {
        onReset: guard(() => { replaying = true }),
        onReady: guard(() => {
          // 重放的历史不处理，缺少的内容直接从接口读取。
          if (replaying) this.refresh().catch(() => {})
          replaying = false
        }),
        onEvent: guard(event => { if (!replaying) handleChatEvent(this, event) }),
        onStatus: guard((status, code) => {
          this.streamStatus = status
          if (code === 401) redirectToLogin()
        }),
      }, { token: sessionToken }))
    },
    closeStream() {
      this.stream?.close()
      this.stream = null
    },
    reconnect() {
      this.closeStream()
      this.connect(this.conversation.conversation_id)
    },
    async updateSettings(changes) {
      if (this.conversation) return useConversationStore().update(this.conversation.conversation_id, changes)
      const { workspace_path: path, ...rest } = changes
      Object.assign(this.draft, rest, path === undefined ? {} : { workspace: { path } })
      return this.draft
    },
    /** 用草稿里的设置创建会话并打开。审批设置由 saveDraftAccess 保存。 */
    async create(title) {
      const { workspace, access: { full_access, tools }, ...draft } = this.draft
      const item = await useConversationStore().create({ ...draft, title, workspace_path: workspace.path })
      if (full_access || Object.keys(tools).length) draftAccess = { id: item.conversation_id, changes: { full_access, tools } }
      await this.open(item.conversation_id)
      return item.conversation_id
    },
    /** 发送消息并启动任务，任务进行中时排队。相同的 client_message_id 重复提交时不会产生第二条消息。 */
    async send(conversationId, payload) {
      const { item, message } = await conversationApi.startTask(conversationId, payload)
      if (this.conversation?.conversation_id !== conversationId) return
      this.mergeMessage(message)
      this.applyRun(item)
    },
    /** 重新发送没有送达的消息。 */
    resend(messageId) { return this.send(this.conversation.conversation_id, { message_id: messageId }) },
    /** 撤回还没有送达的消息，返回它的内容。智能体刚好读到时会失败，再刷新一次状态。 */
    async withdraw(messageId) {
      try {
        const { item } = await messageApi.withdraw(messageId)
        this.removeMessage(messageId)
        return item
      } catch (error) {
        this.refresh().catch(() => {})
        throw error
      }
    },
    async regenerate(messageId) {
      const { item } = await conversationApi.regenerate(this.conversation.conversation_id, messageId)
      this.applyRun(item)
      await this.refresh()
    },
    async cancel(runId) {
      const { item } = await runApi.cancel(runId)
      this.applyRun(item)
    },
    /** 停止子会话的任务。它属于另一个会话，状态通过卡片更新。 */
    async stopChild(runId) { await runApi.cancel(runId) },
    /** decision: { approved, reason, remember }。remember 表示会话里的同类操作不再询问。 */
    async resolveApproval(item, decision) {
      try {
        await runApi.resolve(item.run_id, item.confirmation_id, decision)
      } finally {
        await this.syncConfirmations()
      }
      if (decision.remember) this.loadAccess().catch(() => {})
    },
    async answerQuestion(runId, confirmationId, payload) {
      const { item, message } = await runApi.answer(runId, confirmationId, payload)
      if (this.conversation?.conversation_id !== message.conversation_id) return
      this.messages = this.messages.map(entry => entry.metadata?.question?.confirmation_id === confirmationId
        ? { ...entry, metadata: { ...entry.metadata, question: item } } : entry)
      this.mergeMessage(message)
    },
    /** 按用户确认的内容创建。只成功一部分时抛出错误，已经创建的内容仍然显示在列表里。 */
    async confirmCreation(creation, payload) {
      try {
        const { item } = await runApi.create(creation.run_id, creation.confirmation_id, payload)
        this.mergeCreation(item)
      } finally {
        await Promise.all([useAgentStore().fetch(), useConversationStore().fetch()]).catch(() => {})
      }
    },
    async rejectCreation(creation) {
      await runApi.resolve(creation.run_id, creation.confirmation_id, { approved: false, reason: '用户选择不创建' })
      this.mergeCreation({ ...creation, status: 'rejected', reason: '你选择了不创建' })
    },
    mergeCreation(creation) {
      this.messages = this.messages.map(entry => entry.metadata?.creation?.confirmation_id === creation.confirmation_id
        ? { ...entry, metadata: { ...entry.metadata, creation } } : entry)
    },
    async loadFavorites() {
      const revision = this.revision
      const { items } = await favoriteApi.list(this.conversation.conversation_id)
      if (revision === this.revision) this.favorites = items
    },
    async toggleFavorite(messageId) {
      const saved = this.favorites.find(item => item.source_message_id === messageId)
      if (saved) await favoriteApi.remove(saved.favorite_id)
      else await favoriteApi.addMessage(messageId)
      await this.loadFavorites()
      return !saved
    },
    async updateFavorite(favoriteId, changes) {
      await favoriteApi.update(favoriteId, changes)
      await this.loadFavorites()
    },
    async removeFavorite(favoriteId) {
      await favoriteApi.remove(favoriteId)
      await this.loadFavorites()
    },
    markFileDeleted(fileId) {
      if (!this.deletedFileIds.includes(fileId)) this.deletedFileIds.push(fileId)
      this.messages = this.messages.map(item => ({ ...item, content_parts: item.content_parts.map(part =>
        part.file_id === fileId ? { ...part, metadata: { ...part.metadata, file_status: 'delete' } } : part) }))
    },
  },
})
