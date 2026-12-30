<script setup>
import { computed } from 'vue'
import { diffRows, diffSegments } from '@/utils/diffSegments'

const props = defineProps({ artifact: { type: Object, required: true }, expanded: { type: Set, required: true } })
const rows = computed(() => diffRows(props.artifact.before, props.artifact.after))
const segments = computed(() => diffSegments(rows.value, props.expanded))
</script>

<template>
  <div class="artifact-body artifact-diff-body">
    <table class="artifact-diff-table">
      <tbody>
        <template v-for="segment in segments" :key="segment.id">
          <tr v-if="segment.collapsed" class="diff-collapsed-row" @click="expanded.add(segment.id)">
            <td colspan="3">⋯ 展开 {{ segment.rows.length }} 行未改动 ⋯</td>
          </tr>
          <template v-else>
            <tr v-for="row in segment.rows" :key="row.index">
              <td class="diff-gutter">{{ row.index }}</td>
              <td class="diff-before" :class="{ removed: row.changed && row.before }"><span class="diff-sign">{{ row.changed && row.before ? '-' : '' }}</span>{{ row.before }}</td>
              <td class="diff-after" :class="{ added: row.changed && row.after }"><span class="diff-sign">{{ row.changed && row.after ? '+' : '' }}</span>{{ row.after }}</td>
            </tr>
          </template>
        </template>
      </tbody>
    </table>
  </div>
</template>

<style scoped>
.artifact-diff-body {
  padding: 0;
  overflow-x: auto;
}
.artifact-diff-table {
  width: 100%;
  border-collapse: collapse;
  font-family: 'SFMono-Regular', Consolas, 'Liberation Mono', Menlo, monospace;
  font-size: 12px;
  line-height: 1.6;
}
.artifact-diff-table td {
  padding: 0 8px;
  vertical-align: top;
  white-space: pre-wrap;
  word-break: break-word;
}
.diff-gutter {
  width: 36px;
  text-align: right;
  color: var(--muted);
  user-select: none;
  background: var(--panel-soft);
}
.diff-before,
.diff-after {
  width: 50%;
}
.diff-sign {
  display: inline-block;
  width: 12px;
  color: inherit;
  opacity: 0.7;
}
.diff-before.removed {
  background: var(--danger-soft);
  color: var(--danger);
}
.diff-after.added {
  background: var(--success-soft);
  color: var(--success);
}
.diff-collapsed-row {
  cursor: pointer;
  user-select: none;
}
.diff-collapsed-row td {
  text-align: center;
  padding: 4px 8px;
  color: var(--muted);
  background: var(--panel-soft);
  border-top: 1px dashed var(--line);
  border-bottom: 1px dashed var(--line);
  font-size: 11px;
  letter-spacing: 0.02em;
  transition: background 0.15s;
}
.diff-collapsed-row:hover td {
  background: var(--hover);
  color: var(--accent);
}
</style>
