<script setup>
import { computed, nextTick, ref, toRef, watch } from 'vue'
import { useDocumentPreview } from '@/composables/useDocumentPreview'
import { chunkPlace } from '@/utils/knowledge'

// 按段显示一份资料。target 是 { baseId, documentId, chunk, located }，located 表示从引用或检索结果打开，要定位到那一段。
const props = defineProps({ target: { type: Object, default: null } })
const emit = defineEmits(['close'])
const { document, chunks, loading, failure, reload, hasEarlier, hasLater, loadEarlier, loadLater } = useDocumentPreview(toRef(props, 'target'))
const list = ref(null)
const located = computed(() => props.target?.located ? props.target.chunk : -1)
let scrolled = null
watch(chunks, async () => {
  if (located.value < 0 || scrolled === props.target || !chunks.value.length) return
  scrolled = props.target
  await nextTick()
  list.value?.querySelector('.located')?.scrollIntoView({ block: 'center' })
})
</script>

<template>
  <a-drawer :open="Boolean(target)" :title="document?.name || '资料'" width="min(720px, 100vw)" @close="emit('close')">
    <a-result v-if="failure" status="warning" :title="failure">
      <template v-if="failure !== '资料已删除'" #extra><a-button @click="reload">重试</a-button></template>
    </a-result>
    <a-skeleton v-else-if="!document" active :paragraph="{ rows: 6 }" />
    <template v-else>
      <p class="muted">共 {{ document.chunk_count }} 段。这是解析出来的文字，智能体查到的就是这些内容。</p>
      <div ref="list" class="chunks">
        <a-button v-if="hasEarlier" :loading="loading" @click="loadEarlier">显示前面的内容</a-button>
        <article v-for="chunk in chunks" :key="chunk.position" :class="{ located: chunk.position === located }">
          <header>第 {{ chunk.position + 1 }} 段<template v-if="chunkPlace(chunk)"> · {{ chunkPlace(chunk) }}</template></header>
          <p>{{ chunk.text }}</p>
        </article>
        <a-button v-if="hasLater" :loading="loading" @click="loadLater">显示后面的内容</a-button>
        <a-empty v-if="!chunks.length && !loading" description="没有这一段" />
      </div>
    </template>
  </a-drawer>
</template>

<style scoped>
.chunks { display: grid; gap: 12px; }
article { min-width: 0; padding: 12px 14px; border: 1px solid var(--line); border-radius: var(--radius-sm); }
article.located { border-color: var(--accent); background: var(--accent-soft); }
article header { margin-bottom: 6px; color: var(--muted); font-size: 12px; }
article p { margin: 0; line-height: 1.7; white-space: pre-wrap; overflow-wrap: anywhere; }
</style>
