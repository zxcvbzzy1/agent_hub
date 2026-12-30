<script setup>
import { ref, watch } from 'vue'
import { knowledgeApi } from '@/api/knowledge'
import { chunkPlace, hitReason } from '@/utils/knowledge'

// 用和智能体相同的方式查一次，看看能找到哪些段落。
const props = defineProps({ baseId: { type: String, required: true } })
defineEmits(['open'])
const query = ref('')
const result = ref(null)
const loading = ref(false)
let revision = 0
watch(() => props.baseId, () => { revision++; result.value = null; loading.value = false })

async function search() {
  if (!query.value.trim()) return
  const current = ++revision
  loading.value = true
  try {
    const { item } = await knowledgeApi.search(props.baseId, query.value.trim())
    if (current === revision) result.value = item
  } catch { /* 请求层已经提示错误。 */ } finally { if (current === revision) loading.value = false }
}
const scores = hit => [hit.by_keyword && `关键词得分 ${hit.keyword_score.toFixed(2)}`, hit.by_vector && `相似度 ${hit.similarity.toFixed(2)}`].filter(Boolean).join(' · ')
</script>

<template>
  <section class="search">
    <a-input-search v-model:value="query" size="large" enter-button="查找" :loading="loading" :maxlength="2000" placeholder="输入一个问题，看看能找到哪些段落" aria-label="查找内容" @search="search" />
    <p class="muted">智能体用同样的方式查资料。找不到时可以换个说法，或检查资料是否已经处理完。</p>
    <template v-if="result">
      <a-alert v-if="result.notice" type="warning" show-icon :message="result.notice" />
      <a-empty v-if="!result.hits.length" description="没有找到相关内容" />
      <ol v-else class="hits">
        <li v-for="hit in result.hits" :key="`${hit.document_id}:${hit.chunk.position}`">
          <div class="hit-head">
            <button type="button" :title="hit.document_name" @click="$emit('open', { document_id: hit.document_id }, hit.chunk.position)">{{ hit.document_name }}</button>
            <a-tag>{{ hitReason(hit) }}</a-tag>
          </div>
          <span class="muted">{{ [chunkPlace(hit.chunk), scores(hit)].filter(Boolean).join(' · ') }}</span>
          <p>{{ hit.chunk.text }}</p>
        </li>
      </ol>
    </template>
  </section>
</template>

<style scoped>
.search { display: grid; gap: 12px; }
.search > p { margin: 0; }
.hits { display: grid; gap: 12px; margin: 0; padding: 0; list-style: none; }
.hits li { display: grid; gap: 6px; padding: 14px; border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--panel); }
.hit-head { display: flex; align-items: center; justify-content: space-between; gap: 12px; }
.hit-head button { overflow: hidden; padding: 0; border: 0; background: transparent; color: var(--text); font-weight: 600; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; }
.hit-head button:hover { text-decoration: underline; }
.hit-head button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.hit-head .ant-tag { flex: 0 0 auto; margin: 0; }
.hits p { display: -webkit-box; margin: 0; overflow: hidden; white-space: pre-wrap; overflow-wrap: anywhere; -webkit-box-orient: vertical; -webkit-line-clamp: 8; }
</style>
