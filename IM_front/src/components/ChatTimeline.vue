<script setup>
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { defaultRangeExtractor, useVirtualizer } from '@tanstack/vue-virtual'
import ChatTimelineRow from './ChatTimelineRow.vue'
import { CHAT_PAGE } from '../composables/useChatPage.js'
import { captureTimelineAnchor, resolveTimelineAnchor } from '../utils/timelineSizing.js'

const props = defineProps({
  items: { type: Array, default: () => [] },
  scopeKey: { type: String, required: true },
  hasMore: Boolean,
  loadingOlder: Boolean,
  loadOlder: { type: Function, required: true },
  bottomPadding: { type: Number, default: 246 },
  topPadding: { type: Number, default: 136 },
})
const page = inject(CHAT_PAGE)
const scroller = ref(null)
const error = ref(false)
let requesting = false
let previousTop = 0
let disposed = false
let focusKey = null
const focusToken = Symbol('timeline-focus')
const selectionToken = Symbol('timeline-selection')
let selectedKeys = new Set()
let readingAnchor = null
let followingEnd = true
let expectedOffset = null
let restoreQueued = false

function captureReadingPosition() {
  if (scroller.value) {
    readingAnchor = captureTimelineAnchor(virtualizer.value.getMeasurements(), scroller.value.scrollTop)
  }
}
function queueRestore() {
  if (restoreQueued || disposed) return
  restoreQueued = true
  nextTick(() => {
    restoreQueued = false
    const el = scroller.value
    if (disposed || !el) return
    const instance = virtualizer.value
    const target = followingEnd
      ? Math.max(0, instance.getTotalSize() - el.clientHeight)
      : resolveTimelineAnchor(readingAnchor, instance.getMeasurements())
    if (target === null || Math.abs(el.scrollTop - target) < 0.5) return
    expectedOffset = Math.max(0, target)
    previousTop = expectedOffset
    instance.scrollToOffset(expectedOffset)
  })
}
// Capture OLD keyed measurements before the options watcher replaces indices.
watch(() => props.items, () => {
  if (!followingEnd) captureReadingPosition()
  queueRestore()
}, { flush: 'sync' })

const options = computed(() => {
  const items = props.items
  const indices = new Map(items.map((item, index) => [item.key, index]))
  const pinned = page.pinned(props.scopeKey).map(key => indices.get(key)).filter(index => index !== undefined)
  return {
    count: items.length,
    getScrollElement: () => scroller.value,
    getItemKey: index => items[index].key,
    estimateSize: index => items[index].kind === 'run' ? 90 : 260,
    overscan: 4,
    // Keep loading/retry controls below the floating conversation header.
    paddingStart: props.topPadding,
    paddingEnd: props.bottomPadding,
    // One controller owns anchoring: preserve a key + in-row offset through
    // prepends, first measurements and later Markdown/image resizes alike.
    anchorTo: 'start',
    followOnAppend: false,
    scrollEndThreshold: 4,
    rangeExtractor: range => [...new Set([...defaultRangeExtractor(range), ...pinned])].sort((a, b) => a - b),
    onChange: (_instance, scrolling) => { if (!scrolling) queueRestore() },
  }
})
const virtualizer = useVirtualizer(options)
// Disable the library's separate size compensation so it cannot race the
// keyed correction, especially for first-measured rows crossing the fold.
virtualizer.value.shouldAdjustScrollPositionOnItemSizeChange = () => false
const rows = computed(() => virtualizer.value.getVirtualItems())
const totalHeight = computed(() => virtualizer.value.getTotalSize())
function visible(item) {
  const top = virtualizer.value.scrollOffset || 0
  return item.end > top && item.start < top + (scroller.value?.clientHeight || 0)
}

async function fetchOlder() {
  if (requesting || props.loadingOlder || !props.hasMore) return
  const scope = props.scopeKey
  requesting = true
  error.value = false
  try { await props.loadOlder() }
  catch { if (scope === props.scopeKey) error.value = true }
  finally { if (scope === props.scopeKey) requesting = false }
}
function maybePrefetch() {
  const el = scroller.value
  if (el && el.scrollTop <= Math.max(900, el.clientHeight) && !error.value) void fetchOlder()
}
function onScroll() {
  const top = scroller.value?.scrollTop || 0
  if (expectedOffset !== null && Math.abs(top - expectedOffset) < 1) {
    expectedOffset = null
    previousTop = top
    return
  }
  if (top === previousTop) return
  followingEnd = false
  expectedOffset = null
  captureReadingPosition()
  if (top < previousTop) maybePrefetch()
  previousTop = top
}
function takeControl() {
  followingEnd = false
  expectedOffset = null
  virtualizer.value.cancelScroll()
  captureReadingPosition()
}
function onWheel(event) {
  takeControl()
  if (event.deltaY < 0) maybePrefetch()
}

async function scrollToBottom() {
  followingEnd = true
  readingAnchor = null
  await nextTick()
  queueRestore()
}
function focusIn(event) {
  takeControl()
  const key = event.target.closest('[data-entry-key]')?.dataset.entryKey
  if (focusKey && focusKey !== key) page.pin(props.scopeKey, focusKey, focusToken, false)
  focusKey = key || null
  if (focusKey) page.pin(props.scopeKey, focusKey, focusToken, true)
}
function focusOut() {
  queueMicrotask(() => {
    if (disposed) return
    const key = document.activeElement?.closest('[data-entry-key]')?.dataset.entryKey
    if (key !== focusKey && focusKey) {
      page.pin(props.scopeKey, focusKey, focusToken, false)
      focusKey = null
    }
  })
}
function selectionChanged() {
  const selection = window.getSelection()
  const keys = new Set()
  if (selection?.rangeCount && !selection.isCollapsed) {
    const range = selection.getRangeAt(0)
    for (const el of scroller.value?.querySelectorAll('[data-entry-key]') || []) {
      if (range.intersectsNode(el)) keys.add(el.dataset.entryKey)
    }
  }
  for (const key of selectedKeys) if (!keys.has(key)) page.pin(props.scopeKey, key, selectionToken, false)
  for (const key of keys) page.pin(props.scopeKey, key, selectionToken, true)
  selectedKeys = keys
}
watch(() => props.scopeKey, (scope, oldScope) => {
  if (focusKey) page.pin(oldScope, focusKey, focusToken, false)
  for (const key of selectedKeys) page.pin(oldScope, key, selectionToken, false)
  focusKey = null
  selectedKeys.clear()
  previousTop = 0
  readingAnchor = null
  followingEnd = true
  expectedOffset = null
  requesting = false
  error.value = false
  virtualizer.value.measure()
  void scrollToBottom()
})
onMounted(() => document.addEventListener('selectionchange', selectionChanged))
onUnmounted(() => {
  disposed = true
  document.removeEventListener('selectionchange', selectionChanged)
  if (focusKey) page.pin(props.scopeKey, focusKey, focusToken, false)
  for (const key of selectedKeys) page.pin(props.scopeKey, key, selectionToken, false)
})
defineExpose({ scrollToBottom })
</script>

<template>
  <div ref="scroller" class="message-list chat-timeline" @scroll.passive="onScroll"
    @wheel.passive="onWheel" @touchstart.passive="takeControl" @touchend.passive="maybePrefetch"
    @focusin="focusIn" @focusout="focusOut">
    <div class="timeline-canvas" :style="{ height: `${totalHeight}px` }">
      <div class="timeline-history" :style="{ top: `${topPadding - 28}px` }" role="status">
        <span v-if="loadingOlder">正在加载更早的聊天记录…</span>
        <button v-else-if="error" type="button" @click="fetchOlder">加载失败，点击重试</button>
        <span v-else-if="!hasMore && items.length > 20">没有更早的聊天记录了</span>
      </div>
      <div v-if="!items.length" class="timeline-empty" :style="{ top: `${topPadding}px` }"><slot name="empty" /></div>
      <div v-for="item in rows" :key="item.key" :ref="element => virtualizer.measureElement(element)"
        :data-index="item.index" :data-entry-key="String(item.key)" class="timeline-item"
        :style="{ transform: `translateY(${item.start}px)` }">
        <ChatTimelineRow :key="`${scopeKey}:${item.key}`" :entry-key="String(item.key)"
          :scope-key="scopeKey" :visible="visible(item)">
          <slot :entry="items[item.index]" />
        </ChatTimelineRow>
      </div>
    </div>
  </div>
</template>

<style scoped>
.chat-timeline { overflow-anchor: none; }
.timeline-canvas { position: relative; width: 100%; }
.timeline-item { position: absolute; top: 0; left: 0; width: 100%; display: flow-root; padding: 0 var(--chat-gutter); }
.timeline-history { position: absolute; width: 100%; text-align: center; color: var(--muted); font-size: 12px; }
.timeline-history button { border: 0; background: transparent; color: var(--accent); text-decoration: underline; cursor: pointer; }
.timeline-empty { position: absolute; width: 100%; }
</style>
