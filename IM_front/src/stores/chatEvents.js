import { useConversationStore } from '@/stores/conversations'
import { isRunClosed } from '@/utils/runtimeEvents'
import { mergeCall } from '@/utils/llmCalls'

const ignore = () => {}

// 会话事件的处理。任务状态以 task.updated 携带的完整内容为准。
const handlers = {
  'message.created': (chat, event) => chat.mergeMessage(event.payload.message),
  'message.updated': (chat, event) => chat.setMetadata(event.payload.message_id, event.payload.metadata),
  'message.deleted': (chat, event) => chat.removeMessage(event.payload.message_id),
  'message.regenerated': chat => { chat.refresh().catch(ignore) },
  'conversation.updated': (chat, event) => useConversationStore().apply(event.payload.conversation),
  'file.deleted': (chat, event) => chat.markFileDeleted(event.payload.file_id),
  'favorite.created': chat => { chat.loadFavorites().catch(ignore) },
  'favorite.updated': chat => { chat.loadFavorites().catch(ignore) },
  'favorite.deleted': chat => { chat.loadFavorites().catch(ignore) },
  'run.created': (chat, event) => { chat.refreshRun(event.run_id).catch(ignore) },
  'task.updated': (chat, event) => chat.applyRun(event.payload.task),
  'llm.call.updated': (chat, event) => { chat.calls = mergeCall(chat.calls, event) },
}

export function handleChatEvent(chat, event) {
  if (event.name.startsWith('context.')) chat.contextEvent = event
  else if (isRunClosed(event)) chat.refreshRun(event.run_id).catch(ignore)
  else handlers[event.name]?.(chat, event)
}
