<script setup>
import { FolderOpenOutlined, PlusOutlined } from '@ant-design/icons-vue'
import SubSidebar from '@/components/layout/SubSidebar.vue'

defineProps({ bases: { type: Array, required: true }, activeId: { type: String, default: '' }, loading: Boolean })
defineEmits(['select', 'create'])
const summary = base => base.ready_count === base.document_count
  ? `${base.document_count} 份资料` : `${base.document_count} 份资料，${base.ready_count} 份可以使用`
</script>

<template>
  <SubSidebar title="知识库" :note="`${bases.length} 个知识库`">
    <template #actions>
      <a-tooltip title="新建知识库">
        <a-button shape="circle" aria-label="新建知识库" @click="$emit('create')"><template #icon><PlusOutlined /></template></a-button>
      </a-tooltip>
    </template>
    <a-skeleton v-if="loading && !bases.length" active :paragraph="{ rows: 3 }" />
    <div v-else-if="!bases.length" class="bases-empty">
      <FolderOpenOutlined />
      <p>还没有知识库</p>
      <a-button type="primary" @click="$emit('create')">新建知识库</a-button>
    </div>
    <div v-else class="bases">
      <button v-for="base in bases" :key="base.base_id" type="button" class="base-item" :class="{ active: base.base_id === activeId }"
        :aria-current="base.base_id === activeId ? 'page' : undefined" @click="$emit('select', base.base_id)">
        <strong>{{ base.name }}</strong>
        <span>{{ summary(base) }}</span>
      </button>
    </div>
  </SubSidebar>
</template>

<style scoped>
.bases { display: grid; gap: 2px; }
.base-item { display: grid; gap: 4px; width: 100%; min-height: 44px; padding: 10px 12px; border: 0; border-radius: var(--radius-sm); background: transparent; color: inherit; text-align: left; cursor: pointer; }
.base-item:hover { background: var(--hover); }
.base-item.active, .base-item.active:hover { background: var(--accent-soft); }
.base-item:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.base-item strong { overflow: hidden; font-size: 13.5px; font-weight: 600; text-overflow: ellipsis; white-space: nowrap; }
.base-item span { color: var(--muted); font-size: 12px; }
.bases-empty { display: grid; justify-items: center; gap: 10px; padding: 40px 16px; color: var(--muted); }
.bases-empty > .anticon { color: var(--line-strong); font-size: 36px; }
.bases-empty p { margin: 0; font-size: 13px; }
</style>
