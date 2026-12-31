<script setup>
import { computed, ref } from 'vue'
import { ArrowDownOutlined, ArrowUpOutlined, HolderOutlined } from '@ant-design/icons-vue'
import { message } from 'ant-design-vue'
import { moveSource, uncachedSources } from '@/utils/contextLayout'
import { contextName } from '@/utils/contextUsage'

const props = defineProps({ layout: { type: Object, required: true }, links: { type: Object, required: true } })
const { items, customized, loading, saving, failed, changed, load } = props.layout
const dragging = ref(-1)
const uncached = computed(() => uncachedSources(items.value).map(contextName))

function move(from, to) { items.value = moveSource(items.value, from, to) }
function start(event, index) {
  dragging.value = index
  event.dataTransfer.effectAllowed = 'move'
  event.dataTransfer.setData('text/plain', items.value[index].provider_id) // Firefox 需要数据才开始拖动
}
function over(index) {
  if (dragging.value < 0 || dragging.value === index) return
  move(dragging.value, index)
  dragging.value = index
}
async function save() { if (await props.layout.save()) message.success('已保存，从下一次任务开始生效') }
async function reset() { if (await props.layout.reset()) message.success('已恢复默认') }
</script>

<template>
  <a-alert v-if="failed" type="error" show-icon message="没有读到来源的顺序">
    <template #action><a-button size="small" @click="load">重试</a-button></template>
  </a-alert>
  <a-skeleton v-else-if="loading" active />
  <template v-else>
    <p class="hint">拖动或用箭头调整发送顺序。只对你自己使用这个智能体时生效，所有对话共用。系统指令、工具和当前状态的位置固定。</p>
    <ol class="sources">
      <li v-for="(item, index) in items" :key="item.provider_id" :class="{ dragging: dragging === index, off: !item.enabled }" :draggable="!saving"
        @dragstart="start($event, index)" @dragover.prevent="over(index)" @drop.prevent @dragend="dragging = -1">
        <HolderOutlined class="handle" />
        <span class="source-name">{{ contextName(item.provider_id) }}</span>
        <a-button v-if="links[item.provider_id]" type="link" size="small" @click="links[item.provider_id].run()">{{ links[item.provider_id].label }}</a-button>
        <span class="source-actions">
          <a-button type="text" size="small" :disabled="saving || index === 0" :aria-label="`上移${contextName(item.provider_id)}`" @click="move(index, index - 1)"><template #icon><ArrowUpOutlined /></template></a-button>
          <a-button type="text" size="small" :disabled="saving || index === items.length - 1" :aria-label="`下移${contextName(item.provider_id)}`" @click="move(index, index + 1)"><template #icon><ArrowDownOutlined /></template></a-button>
          <span class="source-switch"><template v-if="item.required">必须发送</template>
          <a-switch v-else v-model:checked="item.enabled" size="small" :disabled="saving" :aria-label="`发送${contextName(item.provider_id)}`" /></span>
        </span>
      </li>
    </ol>
    <a-alert v-if="uncached.length" type="warning" show-icon :message="`${uncached.join('、')}排在经常变化的内容后面`" description="这部分用不上模型服务的缓存，回复可能变慢，费用可能增加。" />
    <div class="order-actions">
      <a-popconfirm title="恢复默认的顺序和开关？" @confirm="reset"><a-button :disabled="!customized || saving">恢复默认</a-button></a-popconfirm>
      <a-button type="primary" :disabled="!changed" :loading="saving" @click="save">保存</a-button>
    </div>
  </template>
</template>

<style scoped>
.hint { margin: 0 0 12px; color: var(--muted); font-size: 12px; }
.sources { margin: 0 0 12px; padding: 0; border: 1px solid var(--line); border-radius: var(--radius-sm); overflow: hidden; list-style: none; }
.sources li { display: flex; align-items: center; gap: 8px; padding: 8px 12px; background: var(--panel); }
.sources li + li { border-top: 1px solid var(--line); }
.sources li.dragging { background: var(--accent-soft); }
.off .source-name { color: var(--muted); }
.handle { color: var(--muted); cursor: grab; }
.source-actions { display: flex; align-items: center; gap: 4px; margin-left: auto; }
.source-switch { width: 56px; color: var(--muted); font-size: 12px; text-align: right; white-space: nowrap; }
.order-actions { display: flex; justify-content: flex-end; gap: 8px; margin-top: 16px; }
</style>
