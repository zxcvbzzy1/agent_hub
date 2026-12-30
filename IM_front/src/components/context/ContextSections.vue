<script setup>
import { computed, ref, watch } from 'vue'
import { ReloadOutlined, RightOutlined } from '@ant-design/icons-vue'
import { emptySources } from '@/utils/contextLayout'
import { contextName, groupModules } from '@/utils/contextUsage'
import { formatDateTime } from '@/utils/messages'
import { chartColors, chartOtherColor } from '@/utils/theme'

const props = defineProps({
  content: { type: Object, default: null }, loading: Boolean, failed: Boolean, outdated: Boolean,
  layout: { type: Array, default: () => [] }, links: { type: Object, required: true },
})
defineEmits(['refresh'])
const opened = ref(new Set())
watch(() => props.content?.agent_id, () => { opened.value = new Set() })

const total = computed(() => props.content?.input_tokens || 0)
const colors = computed(() => new Map(groupModules(props.content?.sections || [], chartColors(), chartOtherColor())
  .map(item => [item.name, item.color])))
const sections = computed(() => (props.content?.sections || []).filter(section => section.tokens > 0).map(section => ({
  ...section, label: contextName(section.name), color: colors.value.get(section.name), link: props.links[section.provider_id],
  percent: (section.tokens / (total.value || 1) * 100).toFixed(1),
})))
const empty = computed(() => emptySources(props.layout, props.content?.sections || []).map(contextName))
const closed = computed(() => props.layout.filter(item => !item.enabled).map(item => contextName(item.provider_id)))
const number = value => new Intl.NumberFormat('zh-CN').format(value || 0)
const shown = item => new Intl.NumberFormat('zh-CN').format([...item.text].length)

function toggle(name) {
  const next = new Set(opened.value)
  if (!next.delete(name)) next.add(name)
  opened.value = next
}
</script>

<template>
  <a-alert v-if="failed" type="error" show-icon message="没有读到上下文内容">
    <template #action><a-button size="small" @click="$emit('refresh')">重试</a-button></template>
  </a-alert>
  <a-skeleton v-else-if="loading && !content" active />
  <a-empty v-else-if="!content" description="还没有内容，智能体调用模型后可以查看" />
  <template v-else>
    <div class="summary">
      <div>
        <strong>约 {{ number(total) }}</strong> <span v-if="content.context_window">/ {{ number(content.context_window) }}</span> tokens
        <p>{{ content.model }} · {{ formatDateTime(content.created_at) }} 发给模型的内容，按发送顺序排列</p>
      </div>
      <a-button size="small" :type="outdated ? 'primary' : 'default'" :loading="loading" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>{{ outdated ? '有新内容' : '刷新' }}
      </a-button>
    </div>
    <ol class="sections">
      <li v-for="section in sections" :key="section.name">
        <div class="section-head">
          <button type="button" class="section-toggle" :disabled="!section.items.length" :aria-expanded="opened.has(section.name)" @click="toggle(section.name)">
            <RightOutlined class="arrow" :class="{ opened: opened.has(section.name), hidden: !section.items.length }" />
            <i :style="{ background: section.color }" /><span class="section-name">{{ section.label }}</span>
            <span v-if="section.items.length > 1" class="count">{{ section.items.length }} 项</span>
            <span class="tokens">{{ number(section.tokens) }}</span><span class="percent">{{ section.percent }}%</span>
          </button>
          <span class="section-link"><a-button v-if="section.link" type="link" size="small" @click="section.link.run()">{{ section.link.label }}</a-button></span>
        </div>
        <div v-if="opened.has(section.name)" class="section-body">
          <div v-for="(item, index) in section.items" :key="index">
            <h4 v-if="item.title">{{ item.title }}</h4>
            <pre tabindex="0">{{ item.text }}</pre>
            <p v-if="item.truncated" class="truncated">内容较长，这里显示前 {{ shown(item) }} 个字符，共 {{ number(item.chars) }} 个。模型收到的是完整内容。</p>
          </div>
        </div>
      </li>
    </ol>
    <p v-if="empty.length" class="note">本次为空：{{ empty.join('、') }}</p>
    <p v-if="closed.length" class="note">已关闭：{{ closed.join('、') }}</p>
  </template>
</template>

<style scoped>
.summary { display: flex; align-items: flex-start; justify-content: space-between; gap: 12px; color: var(--muted); font-size: 12px; }
.summary strong { color: var(--text); font-size: 18px; }
.summary p { margin: 2px 0 0; overflow-wrap: anywhere; }
.sections { margin: 12px 0; padding: 0; border: 1px solid var(--line); border-radius: var(--radius-sm); overflow: hidden; list-style: none; }
.sections > li + li { border-top: 1px solid var(--line); }
.section-head { display: flex; align-items: center; }
.section-toggle { display: flex; flex: 1; align-items: center; gap: 8px; min-width: 0; padding: 10px 12px; border: 0; background: none; color: var(--text); text-align: left; cursor: pointer; }
.section-toggle:disabled { cursor: default; }
.section-toggle:not(:disabled):hover { background: var(--hover); }
/* 没有入口的行也占位，数字才能对齐。 */
.section-link { width: 92px; text-align: right; }
.arrow { color: var(--muted); font-size: 10px; transition: transform 0.15s; }
.arrow.opened { transform: rotate(90deg); }
.arrow.hidden { visibility: hidden; }
.section-toggle i { width: 8px; height: 8px; border-radius: 2px; flex-shrink: 0; }
.section-name { font-weight: 500; }
.count, .percent { color: var(--muted); font-size: 12px; }
.tokens { margin-left: auto; }
.tokens, .percent { font-variant-numeric: tabular-nums; }
.percent { width: 48px; text-align: right; }
.section-body { display: grid; gap: 12px; padding: 4px 12px 12px; }
.section-body h4 { margin: 0 0 4px; font-size: 12px; }
.section-body pre { max-height: 360px; margin: 0; padding: 10px 12px; overflow: auto; border-radius: var(--radius-sm); background: var(--bg); font-size: 12px; line-height: 1.6; overflow-wrap: anywhere; white-space: pre-wrap; }
.truncated, .note { margin: 6px 0 0; color: var(--muted); font-size: 12px; }
</style>
