<script setup>
import { reactive, ref } from 'vue'
import { useChatStore } from '@/stores/chat'

const chat = useChatStore()
const editing = reactive({ id: '', title: '', content: '' })
const saving = ref('')

function edit(item) { Object.assign(editing, { id: item.favorite_id, title: item.title, content: item.content }) }
async function submit(id, changes) {
  saving.value = id
  try {
    await chat.updateFavorite(id, changes)
    return true
  } catch { return false /* 请求层已经提示错误。 */ } finally { saving.value = '' }
}
async function save() {
  if (await submit(editing.id, { title: editing.title.trim(), content: editing.content })) editing.id = ''
}
</script>

<template>
  <h3>固定上下文</h3>
  <p class="hint">这些是在当前对话里收藏的消息。在这里修改只影响发给智能体的内容，不会改动原来的消息。</p>
  <a-empty v-if="!chat.favorites.length" description="还没有收藏，可以在消息上点击收藏" />
  <section v-for="item in chat.favorites" :key="item.favorite_id" class="favorite">
    <template v-if="editing.id === item.favorite_id">
      <a-input v-model:value="editing.title" :maxlength="120" placeholder="标题（可以不填）" aria-label="标题" />
      <a-textarea v-model:value="editing.content" :auto-size="{ minRows: 4, maxRows: 16 }" aria-label="内容" />
      <div class="favorite-actions">
        <a-button size="small" @click="editing.id = ''">取消</a-button>
        <a-button size="small" type="primary" :loading="saving === item.favorite_id" :disabled="!editing.content.trim()" @click="save">保存</a-button>
      </div>
    </template>
    <template v-else>
      <header>
        <strong>{{ item.title || '收藏的消息' }}</strong>
        <a-button type="link" size="small" @click="edit(item)">编辑</a-button>
        <a-switch size="small" :checked="item.enabled" :loading="saving === item.favorite_id" aria-label="发送这条收藏" @change="enabled => submit(item.favorite_id, { enabled })" />
      </header>
      <p class="favorite-text">{{ item.content }}</p>
    </template>
  </section>
</template>

<style scoped>
h3 { margin: 0 0 4px; font-size: 15px; }
.hint { margin: 0 0 12px; color: var(--muted); font-size: 12px; }
.favorite { display: grid; gap: 8px; padding: 12px; border: 1px solid var(--line); border-radius: var(--radius-sm); }
.favorite + .favorite { margin-top: 8px; }
.favorite header { display: flex; align-items: center; gap: 8px; }
.favorite header strong { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.favorite-text { max-height: 160px; margin: 0; overflow: auto; color: var(--muted); font-size: 13px; overflow-wrap: anywhere; white-space: pre-wrap; }
.favorite-actions { display: flex; justify-content: flex-end; gap: 8px; }
</style>
