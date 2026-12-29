<script setup>
import { RollbackOutlined } from '@ant-design/icons-vue'
import { formatDateTime } from '@/utils/messages'

defineProps({ path: { type: String, default: '' }, items: { type: Array, default: () => [] }, loading: Boolean })
defineEmits(['revert'])
const open = defineModel('open', { type: Boolean })
</script>

<template>
  <a-modal v-model:open="open" :title="`版本历史 · ${path}`" :footer="null" :width="540">
    <a-spin :spinning="loading">
      <a-empty v-if="!items.length" description="暂无版本历史" />
      <div v-else class="artifact-history-list">
        <div v-for="item in items" :key="item.version" class="artifact-history-item">
          <div class="artifact-history-main"><b>v{{ item.version }}</b><span class="artifact-history-note">{{ item.note || '—' }}</span></div>
          <div class="artifact-history-meta">
            <span>{{ formatDateTime(item.created_at) }}</span><span>{{ item.bytes }} B</span>
            <a-popconfirm title="回退到该版本？将覆盖当前文件内容。" ok-text="回退" cancel-text="取消" @confirm="$emit('revert', item.version)">
              <a-button type="link" size="small"><template #icon><RollbackOutlined /></template>回退</a-button>
            </a-popconfirm>
          </div>
        </div>
      </div>
    </a-spin>
  </a-modal>
</template>

<style scoped>
.artifact-history-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 60vh;
  overflow: auto;
}
.artifact-history-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 8px 10px;
  border: 1px solid var(--ant-color-border, #eef0f3);
  border-radius: 8px;
}
.artifact-history-main {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.artifact-history-note {
  color: #6b7280;
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 220px;
}
.artifact-history-meta {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 12px;
  color: #9ca3af;
  white-space: nowrap;
}
</style>
