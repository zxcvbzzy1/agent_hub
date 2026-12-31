<script setup>
import { computed, ref } from 'vue'
import { RightOutlined } from '@ant-design/icons-vue'
import { useKnowledgeStore } from '@/stores/knowledge'
import { allKnowledge, describeScope, toggleBase } from '@/utils/knowledge'

// 选择这个会话里的智能体可以查哪些知识库。放在输入框的扩展菜单里，行的样式和菜单里的其他行一致。
const props = defineProps({ scope: { type: Object, default: allKnowledge }, disabled: Boolean })
const emit = defineEmits(['change', 'navigate'])
const knowledge = useKnowledgeStore()
const open = ref(false)
const choosing = ref(false) // 选了“指定”但还没有勾选，这时不保存
const mode = computed(() => choosing.value ? 'selected' : props.scope.mode)
const state = computed(() => describeScope(props.scope, knowledge.items))
const checked = computed(() => state.value.selected.map(base => base.base_id))
const modes = [{ value: 'all', label: '全部' }, { value: 'selected', label: '指定' }, { value: 'off', label: '不使用' }]
const hint = computed(() => ({
  all: '智能体可以查你的所有知识库，以后新建的也包括在内。',
  selected: checked.value.length ? '至少保留一个。' : '勾选一个或多个知识库后生效。',
  off: '这个会话里的智能体不查知识库。',
})[mode.value])

knowledge.fetch().catch(() => {})
function change(value) {
  choosing.value = value === 'selected' && props.scope.mode !== 'selected'
  if (value !== 'selected' && value !== props.scope.mode) emit('change', { mode: value, base_ids: [] })
}
function toggle(baseId) {
  emit('change', toggleBase(props.scope, knowledge.items, baseId))
  choosing.value = false
}
</script>

<template>
  <div>
    <button type="button" class="menu-row" :aria-expanded="open" @click="open = !open">
      <span class="menu-main">知识库</span>
      <small class="menu-value" :title="state.label">{{ knowledge.loaded ? state.label : '' }}</small>
      <RightOutlined class="menu-arrow" :rotate="open ? 90 : 0" />
    </button>
    <div v-if="open" class="scope-form">
      <template v-if="knowledge.items.length">
        <a-radio-group :value="mode" size="small" button-style="solid" :disabled="disabled" aria-label="可以查哪些知识库" @change="change($event.target.value)">
          <a-radio-button v-for="item in modes" :key="item.value" :value="item.value">{{ item.label }}</a-radio-button>
        </a-radio-group>
        <div v-if="mode === 'selected'" class="scope-bases">
          <a-checkbox v-for="base in knowledge.items" :key="base.base_id" :checked="checked.includes(base.base_id)"
            :disabled="disabled || (checked.length === 1 && checked[0] === base.base_id)" @change="toggle(base.base_id)">
            {{ base.name }}<small>{{ base.ready_count }} 份资料</small>
          </a-checkbox>
        </div>
        <small>{{ hint }}</small>
      </template>
      <small v-else>还没有知识库。<RouterLink :to="{ name: 'knowledge' }" @click="$emit('navigate')">去新建并上传资料</RouterLink></small>
    </div>
  </div>
</template>

<style scoped>
small { color: var(--muted); font-size: 12px; font-weight: 400; overflow-wrap: anywhere; }
.menu-row { display: flex; align-items: center; gap: 10px; width: 100%; min-height: 40px; padding: 6px 8px; border: 0; border-radius: var(--radius-sm); background: transparent; color: inherit; text-align: left; cursor: pointer; }
.menu-row:hover { background: var(--hover); }
.menu-row:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.menu-main { flex: 1; min-width: 0; }
.menu-value { max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.menu-arrow { color: var(--muted); font-size: 10px; }
.scope-form { display: grid; justify-items: start; gap: 8px; padding: 4px 8px 12px; }
.scope-bases { display: grid; gap: 6px; width: 100%; max-height: 180px; overflow-y: auto; }
.scope-bases :deep(.ant-checkbox-wrapper) { margin: 0; overflow-wrap: anywhere; }
.scope-bases small { margin-left: 8px; }
</style>
