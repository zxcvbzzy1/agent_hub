import { computed, ref } from 'vue'
import { message } from 'ant-design-vue'
import { useAgentStore } from '@/stores/agents'
import { clip, plainText, selectionPrompt } from '@/utils/messages'
import { createUUID } from '@/utils/uuid'
import { fileItem } from './useChatFiles'

const TITLE_LENGTH = 30

/** 输入框的草稿、点名和发送。底部输入框和放大后的编辑器共用同一份。 */
export function useComposer(chat, files) {
  const agents = useAgentStore()
  const sending = ref(false)
  const mentionOpen = ref(false)
  const draft = files.draft

  // 新会话在第一次发送或导入目录时才创建，草稿随之移到新会话。
  async function ensureConversation() {
    if (!chat.conversation) {
      const current = draft.value
      await chat.create(clip(current.text.trim().replace(/\s+/g, ' '), TITLE_LENGTH))
      files.moveDraft(current, chat.scopeKey)
    }
    await chat.saveDraftAccess()
    return chat.conversation.conversation_id
  }

  const candidates = computed(() => {
    if (!mentionOpen.value) return []
    const query = draft.value.text.slice(draft.value.text.lastIndexOf('@') + 1).trim().toLowerCase()
    const members = chat.settings.member_agent_ids
    return agents.executors.filter(agent => (!members.length || members.includes(agent.agent_id))
      && agent.name.toLowerCase().includes(query))
  })
  function input(value) {
    draft.value.text = value
    const at = value.lastIndexOf('@')
    mentionOpen.value = at >= 0 && !/\s/.test(value.slice(at + 1))
  }
  function mention(agent) {
    draft.value.text = `${draft.value.text.slice(0, draft.value.text.lastIndexOf('@'))}@${agent.name} `
    if (!draft.value.mentions.includes(agent.agent_id)) draft.value.mentions.push(agent.agent_id)
    mentionOpen.value = false
  }

  function payload(value) {
    const request = value.text.trim()
    const text = value.selection ? selectionPrompt(value.selection, request) : request
    return {
      content_parts: [...(text ? [{ type: 'text', text }] : []), ...value.items.map(item => ({ type: 'file', file_id: item.file.file_id }))],
      // 从文字里删掉的点名不再生效。
      mentions: value.mentions.filter(id => value.text.includes(`@${agents.name(id)}`)),
      reply_to: value.reply?.message_id || '', quote_of: value.quote?.message_id || '',
      mode: chat.settings.mode,
    }
  }

  async function send() {
    const current = draft.value
    if (sending.value || (!current.text.trim() && !current.items.length)) return false
    if (files.busy.value) { message.warning('请等待上传完成，或重试／移除失败的附件'); return false }
    sending.value = true
    try {
      const conversationId = await ensureConversation()
      const body = payload(current)
      // 内容不变时重复提交使用同一个编号，不会产生两条消息；改过内容就是新消息。
      const attempt = JSON.stringify(body)
      if (current.attempt && current.attempt !== attempt) current.requestId = createUUID()
      current.attempt = attempt
      await chat.send(conversationId, { ...body, client_message_id: current.requestId })
      files.clearDraft(current)
      mentionOpen.value = false
      return true
    } catch { return false /* 请求层已经提示错误，草稿仍然保留。 */ } finally { sending.value = false }
  }

  /** 把撤回的消息放回输入框，修改后可以重新发送。输入框里已经有内容时不覆盖。 */
  function restore(item) {
    const current = draft.value
    if (current.text.trim() || current.items.length || current.reply || current.quote || current.selection) return false
    const find = id => chat.messages.find(entry => entry.message_id === id) || null
    Object.assign(current, { text: plainText({ content_parts: item.content_parts.filter(part => part.type !== 'file') }),
      items: item.content_parts.filter(part => part.type === 'file').map(fileItem),
      mentions: item.mentions, reply: find(item.reply_to), quote: find(item.quote_of) })
    return true
  }

  return { draft, sending, candidates, input, mention, send, restore, ensureConversation }
}
