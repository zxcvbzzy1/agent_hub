<script setup>
import { inject, onMounted, onUnmounted, ref, watch } from 'vue'
import { CHAT_PAGE, CHAT_ROW, createMarkdownService } from '../composables/useChatPage.js'
import 'highlight.js/styles/github.css'
import '../assets/markdown.css'

const props = defineProps({ text: { type: String, default: '' } })
const page = inject(CHAT_PAGE, null)
const row = inject(CHAT_ROW, null)
const renderer = page?.renderer || createMarkdownService()
const html = ref('')
const status = ref('pending')
const root = ref(null)
let request
let revision = 0
let completed = null
function commitCompleted() {
  if (!completed || completed.revision !== revision) return
  const selection = window.getSelection()
  // Replacing raw text with HTML would destroy a live browser selection even
  // if the virtual row itself stays mounted. Commit after selection clears.
  if (root.value && selection?.rangeCount && !selection.isCollapsed
    && selection.getRangeAt(0).intersectsNode(root.value)) return
  html.value = completed.html
  status.value = 'ready'
  completed = null
}
function render() {
  request?.cancel()
  const current = ++revision
  completed = null
  html.value = ''
  status.value = props.text ? 'pending' : 'ready'
  if (!props.text) return
  request = renderer.request(props.text, {
    priority: row?.priority.value ?? 0,
    resolve(value) {
      if (revision === current) { completed = { revision: current, html: value }; commitCompleted() }
    },
    reject() { if (revision === current) status.value = 'error' },
  })
}
watch(() => props.text, render, { immediate: true })
if (row) watch(row.priority, value => request?.setPriority(value))
onMounted(() => document.addEventListener('selectionchange', commitCompleted))
onUnmounted(() => {
  revision++
  completed = null
  document.removeEventListener('selectionchange', commitCompleted)
  request?.cancel()
  if (!page) renderer.dispose()
})
</script>

<template>
  <div ref="root" class="md-body markdown-content" :data-render-state="status">
    <!-- Worker HTML is sanitized by the page's renderer before reaching here. -->
    <div v-if="status === 'ready'" v-html="html"></div>
    <div v-else class="markdown-original">{{ text }}</div>
    <button v-if="status === 'error'" type="button" class="markdown-retry" @click="render">排版失败，重试</button>
  </div>
</template>

<style scoped>
.markdown-original { white-space: pre-wrap; overflow-wrap: anywhere; }
.markdown-retry { border: 0; padding: 4px 0; background: transparent; color: var(--accent); cursor: pointer; }
.markdown-content :deep(> div > :first-child) { margin-top: 0; }
.markdown-content :deep(> div > :last-child) { margin-bottom: 0; }
</style>
