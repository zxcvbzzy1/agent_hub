<script setup>
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import { DeleteOutlined, EditOutlined, FolderOpenOutlined } from '@ant-design/icons-vue'
import DocumentPreview from '@/components/knowledge/DocumentPreview.vue'
import KnowledgeBaseForm from '@/components/knowledge/KnowledgeBaseForm.vue'
import KnowledgeDocuments from '@/components/knowledge/KnowledgeDocuments.vue'
import KnowledgeSearch from '@/components/knowledge/KnowledgeSearch.vue'
import KnowledgeSidebar from '@/components/knowledge/KnowledgeSidebar.vue'
import SubSidebarToggle from '@/components/layout/SubSidebarToggle.vue'
import { useKnowledgeStore } from '@/stores/knowledge'
import { useLayoutStore } from '@/stores/layout'

const knowledge = useKnowledgeStore()
const layout = useLayoutStore()
const route = useRoute()
const router = useRouter()
const loading = ref(true)
const tab = ref('documents')
const formOpen = ref(false)
const editing = ref(null)
const baseId = computed(() => route.params.baseId || '')
const base = computed(() => knowledge.byId.get(baseId.value) || null)
// 回答里的引用是 /knowledge/知识库?doc=资料&chunk=段落，打开后直接定位到那一段。
const target = computed(() => {
  const { doc, chunk } = route.query
  if (!baseId.value || !doc) return null
  return { baseId: baseId.value, documentId: String(doc), chunk: Math.max(0, parseInt(chunk, 10) || 0), located: chunk !== undefined }
})

knowledge.fetch().catch(() => {}).finally(() => { loading.value = false })
function select(id) {
  layout.setDrawer(false)
  router.push({ name: 'knowledge', params: { baseId: id } })
}
function edit(value) {
  layout.setDrawer(false)
  editing.value = value
  formOpen.value = true
}
function saved(item) {
  message.success(item ? '知识库已创建，可以上传资料了' : '知识库已保存')
  if (!item) return
  tab.value = 'documents'
  select(item.base_id)
}
async function remove() {
  try {
    await knowledge.remove(baseId.value)
    message.success('知识库已删除')
    router.replace({ name: 'knowledge' })
  } catch { /* 请求层已经提示错误。 */ }
}
const open = (item, chunk) => router.push({ query: { doc: item.document_id, ...(chunk === undefined ? {} : { chunk }) } })
</script>

<template>
  <main class="knowledge-page">
    <KnowledgeSidebar :bases="knowledge.items" :active-id="baseId" :loading="loading" @select="select" @create="edit(null)" />
    <template v-if="base">
      <header class="knowledge-head">
        <SubSidebarToggle />
        <div class="knowledge-title"><h1>{{ base.name }}</h1><p v-if="base.description">{{ base.description }}</p></div>
        <a-space>
          <a-button @click="edit(base)"><template #icon><EditOutlined /></template>修改</a-button>
          <a-popconfirm title="删除这个知识库和里面的全部资料？删除后不能恢复。" ok-text="删除" cancel-text="取消" ok-type="danger" placement="bottomRight" @confirm="remove">
            <a-button danger><template #icon><DeleteOutlined /></template>删除</a-button>
          </a-popconfirm>
        </a-space>
      </header>
      <a-tabs v-model:active-key="tab" class="knowledge-tabs">
        <a-tab-pane key="documents" tab="资料"><KnowledgeDocuments :base-id="baseId" @open="open" /></a-tab-pane>
        <a-tab-pane key="search" tab="检索测试"><KnowledgeSearch :base-id="baseId" @open="open" /></a-tab-pane>
      </a-tabs>
    </template>
    <div v-else class="knowledge-placeholder">
      <SubSidebarToggle class="placeholder-toggle" />
      <a-spin v-if="loading" />
      <template v-else>
        <FolderOpenOutlined />
        <p>{{ baseId ? '这个知识库不存在，可能已经删除' : knowledge.items.length ? '选择一个知识库，或者新建一个' : '上传资料后，智能体回答时可以查找并注明出处' }}</p>
        <a-button v-if="!knowledge.items.length" type="primary" @click="edit(null)">新建知识库</a-button>
      </template>
    </div>
    <DocumentPreview :target="base ? target : null" @close="router.push({ query: {} })" />
    <KnowledgeBaseForm v-model:open="formOpen" :base="editing" @saved="saved" />
  </main>
</template>

<style scoped>
.knowledge-page { position: relative; height: 100%; padding: 20px 24px 28px; overflow-y: auto; }
.knowledge-head { display: flex; align-items: center; gap: 14px; }
.knowledge-title { flex: 1; min-width: 0; }
.knowledge-title h1 { margin: 0; overflow: hidden; font-size: 20px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.knowledge-title p { margin: 4px 0 0; color: var(--muted); font-size: 13px; overflow-wrap: anywhere; }
.knowledge-tabs { margin-top: 8px; }
.knowledge-placeholder { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px; height: 100%; color: var(--muted); text-align: center; }
.knowledge-placeholder > .anticon { color: var(--line-strong); font-size: 52px; }
.knowledge-placeholder p { max-width: 320px; margin: 0; }

@media (max-width: 760px) {
  .knowledge-page { padding: 14px; }
  .knowledge-head { flex-wrap: wrap; }
  .knowledge-title { flex-basis: 100%; }
}
</style>
