<script setup>
import { computed, ref, toRef } from 'vue'
import { CloseOutlined, CloudUploadOutlined, DeleteOutlined, DownloadOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { fileSize } from '@/api/files'
import { useKnowledgeDocuments } from '@/composables/useKnowledgeDocuments'
import { ACCEPT, FORMATS, documentProblem, documentStatus, isProcessing } from '@/utils/knowledge'
import { formatDateTime } from '@/utils/messages'

const props = defineProps({ baseId: { type: String, required: true } })
defineEmits(['open'])
const { documents, loading, uploads, upload, retryUpload, discard, remove, retry, download } = useKnowledgeDocuments(toRef(props, 'baseId'))
const input = ref(null)
const dragging = ref(false)
const pending = computed(() => uploads.value.filter(item => item.baseId === props.baseId))
const sizes = item => [fileSize(item.size), item.page_count ? `${item.page_count} 页` : '', item.chunk_count ? `${item.chunk_count} 段` : '', formatDateTime(item.created_at)].filter(Boolean).join(' · ')

function drop(event) {
  dragging.value = false
  upload(Array.from(event.dataTransfer.files))
}
function selected(event) {
  upload(Array.from(event.target.files || []))
  event.target.value = ''
}
</script>

<template>
  <section class="documents">
    <button type="button" class="drop-zone" :class="{ dragging }" @click="input.click()"
      @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent.stop="drop">
      <CloudUploadOutlined />
      <span><strong>拖入文件，或点击选择文件</strong><small>{{ FORMATS }}，每个不超过 50 MiB。扫描版 PDF 需要先做文字识别。</small></span>
    </button>
    <input ref="input" type="file" multiple hidden :accept="ACCEPT" @change="selected" />

    <ul v-if="pending.length" class="rows" aria-label="正在上传">
      <li v-for="item in pending" :key="item.key" class="row">
        <div class="row-main">
          <strong :title="item.file.name">{{ item.file.name }}</strong>
          <a-progress v-if="item.state === 'uploading'" :percent="item.progress" size="small" />
          <small v-else :class="{ problem: item.error }">{{ item.error || '排队中' }}</small>
        </div>
        <a-button v-if="item.state === 'failed' && item.retryable" size="small" @click="retryUpload(item)">重试</a-button>
        <a-button type="text" :title="item.state === 'failed' ? '移除' : '取消上传'" :aria-label="item.state === 'failed' ? '移除' : '取消上传'" @click="discard(item)"><template #icon><CloseOutlined /></template></a-button>
      </li>
    </ul>

    <a-skeleton v-if="loading" active :paragraph="{ rows: 3 }" />
    <a-empty v-else-if="!documents.length && !pending.length" description="还没有资料，上传后会自动解析" />
    <ul v-else-if="documents.length" class="rows" aria-label="资料">
      <li v-for="item in documents" :key="item.document_id" class="row">
        <div class="row-main">
          <button v-if="item.status === 'ready'" type="button" class="row-name" :title="item.name" @click="$emit('open', item)">{{ item.name }}</button>
          <strong v-else :title="item.name">{{ item.name }}</strong>
          <small>{{ sizes(item) }}</small>
          <small v-if="documentProblem(item)" class="problem">{{ documentProblem(item) }}{{ item.status === 'ready' ? '。目前只能用关键词找到' : '' }}</small>
        </div>
        <a-tag :color="documentStatus(item).color" class="row-status">{{ documentStatus(item).label }}</a-tag>
        <div class="row-actions">
          <a-button v-if="documentProblem(item)" type="text" title="重新处理" aria-label="重新处理" @click="retry(item)"><template #icon><ReloadOutlined /></template></a-button>
          <a-button type="text" title="下载原文件" aria-label="下载原文件" @click="download(item)"><template #icon><DownloadOutlined /></template></a-button>
          <a-popconfirm title="删除这份资料？删除后不能恢复，回答里引用它的链接也会失效。" ok-text="删除" cancel-text="取消" ok-type="danger" placement="topRight" @confirm="remove(item)">
            <a-button type="text" danger :title="isProcessing(item) ? '停止处理并删除' : '删除'" aria-label="删除资料"><template #icon><DeleteOutlined /></template></a-button>
          </a-popconfirm>
        </div>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.documents { display: grid; gap: 16px; }
.drop-zone { display: flex; align-items: center; justify-content: center; gap: 14px; width: 100%; padding: 22px 16px; border: 1px dashed var(--line-strong); border-radius: var(--radius-md); background: var(--panel); color: inherit; text-align: left; cursor: pointer; }
.drop-zone:hover, .drop-zone.dragging { border-color: var(--accent); background: var(--hover); }
.drop-zone:focus-visible, .row-name:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
.drop-zone > .anticon { flex: 0 0 auto; color: var(--muted); font-size: 26px; }
.drop-zone > span { display: grid; gap: 2px; min-width: 0; }
.drop-zone strong { font-weight: 600; }
small { color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
.rows { margin: 0; padding: 0; border: 1px solid var(--line); border-radius: var(--radius-md); background: var(--panel); list-style: none; }
.row { display: flex; align-items: center; gap: 12px; padding: 12px 14px; }
.row + .row { border-top: 1px solid var(--line); }
.row-main { display: grid; flex: 1; gap: 3px; min-width: 0; }
.row-main strong, .row-name { overflow: hidden; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.row-name { justify-self: start; max-width: 100%; padding: 0; border: 0; background: transparent; color: var(--text); text-align: left; cursor: pointer; }
.row-name:hover { text-decoration: underline; }
.row-status { margin: 0; }
.row-actions { display: flex; flex: 0 0 auto; }
.problem { color: var(--danger); }

@media (max-width: 760px) {
  .row { flex-wrap: wrap; gap: 8px 12px; }
  .row-main { flex-basis: 100%; }
  .row-actions { margin-left: auto; }
}
</style>
