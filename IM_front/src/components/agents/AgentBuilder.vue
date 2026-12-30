<script setup>
import { nextTick, ref } from 'vue'
import { SendOutlined } from '@ant-design/icons-vue'
import { agentApi } from '@/api/agents'

defineEmits(['apply'])
const messages = ref([])
const input = ref('')
const draft = ref(null)
const ready = ref(false)
const sending = ref(false)
const list = ref(null)

async function send() {
  const text = input.value.trim()
  if (!text || sending.value) return
  messages.value.push({ role: 'user', content: text })
  input.value = ''
  sending.value = true
  try {
    const { item } = await agentApi.builderChat({ messages: messages.value, draft: draft.value || {} })
    messages.value.push({ role: 'assistant', content: item.reply })
    draft.value = item.draft
    ready.value = item.ready
  } catch {
    // 请求层已经提示错误。没有得到回复的内容放回输入框，可以直接重发。
    messages.value.pop()
    input.value = text
  } finally {
    sending.value = false
    await nextTick()
    list.value?.scrollTo({ top: list.value.scrollHeight })
  }
}
</script>

<template>
  <div class="builder-chat">
    <div ref="list" class="builder-messages">
      <a-empty v-if="!messages.length" description="用一句话描述你想要的智能体，我来引导你完成配置" :image="false" />
      <div v-for="(item, index) in messages" :key="index" class="builder-msg" :class="item.role">
        <span class="builder-role">{{ item.role === 'user' ? '你' : '助手' }}</span>
        <p>{{ item.content }}</p>
      </div>
    </div>
    <div v-if="draft" class="builder-draft">
      <div class="builder-draft-head">
        <strong>当前草稿</strong><a-tag :color="ready ? 'success' : 'warning'">{{ ready ? '可以创建' : '完善中' }}</a-tag>
      </div>
      <ul>
        <li>名称：{{ draft.name || '（待定）' }}</li>
        <li>类型：{{ draft.agent_type === 'planner' ? '规划' : '执行' }}</li>
        <li v-if="draft.description">能力：{{ draft.description }}</li>
        <li v-if="draft.tags?.length">标签：{{ draft.tags.join('、') }}</li>
        <li v-if="draft.tool_names?.length">工具：{{ draft.tool_names.join('、') }}</li>
      </ul>
      <a-button type="primary" block @click="$emit('apply', draft)">填入表单</a-button>
    </div>
    <div class="builder-input">
      <a-textarea v-model:value="input" :auto-size="{ minRows: 1, maxRows: 4 }" aria-label="描述智能体"
        placeholder="例如：我想要一个会写 Python 单元测试的智能体" @press-enter.exact.prevent="!$event.isComposing && send()" />
      <a-button type="primary" :loading="sending" aria-label="发送" @click="send"><template #icon><SendOutlined /></template></a-button>
    </div>
  </div>
</template>
