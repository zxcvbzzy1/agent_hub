<script setup>
import { computed, onMounted, ref } from 'vue'
import { ApiOutlined, ThunderboltOutlined, ToolOutlined } from '@ant-design/icons-vue'
import { useAgentStore } from '@/stores/agents'

const agents = useAgentStore()
const loading = ref(true)
const active = ref('')
const tools = computed(() => agents.tools)
const detail = computed(() => tools.value.find(tool => tool.name === active.value) || null)
const required = computed(() => new Set(detail.value?.input_schema?.required || []))
const parameters = computed(() => Object.entries(detail.value?.input_schema?.properties || {}).map(([key, value]) => ({
  key, type: typeName(value), description: value.enum ? `可选值：${value.enum.join('、')}` : value.description || '',
})))

function typeName(value) {
  if (Array.isArray(value.type)) return value.type.join(' | ')
  return value.type || (value.anyOf || []).map(item => item.type).filter(Boolean).join(' | ')
}
onMounted(() => agents.fetchTools().catch(() => {}).finally(() => { loading.value = false }))
</script>

<template>
  <div class="tools-workspace">
    <!-- ── left: tool list ── -->
    <aside class="tools-sidebar">
      <div class="tools-sidebar-head">
        <div>
          <h2>工具目录</h2>
        </div>
        <span class="tools-count">{{ tools.length }} 个工具</span>
      </div>

      <div class="tools-list-scroll">
        <template v-if="loading && tools.length === 0">
          <div v-for="n in 5" :key="n" class="tool-card tool-card--skeleton">
            <a-skeleton active :paragraph="{ rows: 1 }" />
          </div>
        </template>
        <div v-else-if="!loading && tools.length === 0" class="tools-empty">
          <ToolOutlined class="tools-empty-icon" />
          <p>暂无工具</p>
        </div>
        <div
          v-for="tool in tools"
          :key="tool.name"
          class="tool-card"
          :class="{ 'tool-card--active': active === tool.name }"
          role="button"
          tabindex="0"
          @click="active = tool.name"
          @keydown.enter="active = tool.name"
        >
          <div class="tool-card-top">
            <strong class="tool-card-name">{{ tool.name }}</strong>
            <a-tag v-if="tool.field" class="tool-field-tag">{{ tool.field }}</a-tag>
          </div>
          <span v-if="tool.description" class="tool-card-desc muted">{{ tool.description }}</span>
        </div>
      </div>
    </aside>

    <!-- ── right: read-only detail + config ── -->
    <main class="tools-detail">
      <div v-if="!detail" class="tools-placeholder">
        <ApiOutlined class="tools-placeholder-icon" />
        <p>从左侧选择一个工具查看说明和参数。</p>
      </div>

      <template v-else>
        <div class="tools-detail-head">
          <div class="tools-detail-title">
            <div class="tools-title-icon"><ToolOutlined /></div>
            <div class="tools-title-copy">
              <div class="tools-detail-kicker">
                <span class="status-dot"></span>
                只读展示
              </div>
              <h2>{{ detail.name }}</h2>
              <p>{{ detail.description || '—' }}</p>
            </div>
          </div>
          <a-tag v-if="detail.field">{{ detail.field }}</a-tag>
        </div>

        <div class="tools-detail-body">
          <a-alert v-if="detail.name === 'bash'" type="info" show-icon message="高危命令的处理方式按智能体设置，在“编辑智能体”里修改。" />

          <section class="tools-panel">
            <div class="panel-head">
              <ThunderboltOutlined />
              <strong>输入参数</strong>
              <span class="panel-chip">{{ parameters.length }} 项</span>
            </div>
            <a-empty v-if="!parameters.length" description="无参数" :image-style="{ height: '40px' }" />
            <table v-else class="schema-table">
              <thead>
                <tr><th>参数</th><th>类型</th><th>必填</th><th>说明</th></tr>
              </thead>
              <tbody>
                <tr v-for="p in parameters" :key="p.key">
                  <td><code>{{ p.key }}</code></td>
                  <td class="schema-type">{{ p.type }}</td>
                  <td>
                    <a-tag v-if="required.has(p.key)" color="error" size="small">必填</a-tag>
                    <span v-else class="muted">可选</span>
                  </td>
                  <td class="schema-desc">{{ p.description }}</td>
                </tr>
              </tbody>
            </table>
          </section>
        </div>
      </template>
    </main>
  </div>
</template>

<style scoped>
.tools-workspace {
  display: grid;
  grid-template-columns: 300px minmax(0, 1fr);
  height: calc(100vh - var(--topbar-height));
  overflow: hidden;
}
.tools-sidebar {
  display: flex;
  flex-direction: column;
  min-height: 0;
  background: var(--panel-soft);
  border-right: 1px solid var(--line);
}
.tools-sidebar-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex: 0 0 auto;
  padding: 14px 16px;
  border-bottom: 1px solid var(--line);
}
.tools-sidebar-head h2 {
  margin: 0;
  font-size: 18px;
  font-weight: 600;
  color: var(--text);
}
.tools-count {
  color: var(--muted);
  font-size: 12px;
}
.tools-list-scroll {
  flex: 1 1 auto;
  min-height: 0;
  overflow-y: auto;
  padding: 12px;
  display: grid;
  align-content: start;
  gap: 2px;
  scrollbar-width: none;
}
.tools-list-scroll::-webkit-scrollbar { display: none; }
.tool-card {
  position: relative;
  display: grid;
  gap: 4px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  cursor: pointer;
  transition: background 0.16s ease;
}
.tool-card:hover {
  background: var(--hover);
}
.tool-card--active,
.tool-card--active:hover {
  background: var(--accent-soft);
}
.tool-card--skeleton { cursor: default; pointer-events: none; min-height: 60px; }
.tool-card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}
.tool-card-name {
  color: var(--text);
  font-weight: 600;
  font-size: 13.5px;
  overflow: hidden;
  white-space: nowrap;
  text-overflow: ellipsis;
}
.tool-field-tag { margin: 0; flex: 0 0 auto; }
.tool-card-desc {
  display: block;
  font-size: 12px;
  overflow: hidden;
  display: -webkit-box;
  -webkit-line-clamp: 2;
  -webkit-box-orient: vertical;
}
.tools-empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
  padding: 40px 16px;
  color: var(--muted);
}
.tools-empty-icon { font-size: 36px; color: var(--line-strong); }

.tools-detail {
  min-height: 0;
  overflow-y: auto;
  padding: 20px 24px 28px;
}
.tools-placeholder {
  height: 100%;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  color: var(--muted);
  text-align: center;
}
.tools-placeholder-icon { font-size: 52px; color: var(--line-strong); }
.tools-placeholder p { margin: 0; font-size: 14px; max-width: 320px; }

.tools-detail-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 16px;
  padding: 16px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}
.tools-detail-title { display: flex; align-items: center; gap: 13px; min-width: 0; }
.tools-title-icon {
  display: grid;
  flex: 0 0 auto;
  place-items: center;
  width: 40px;
  height: 40px;
  color: var(--accent);
  background: var(--accent-soft);
  border-radius: var(--radius-sm);
  font-size: 18px;
}
.tools-title-copy { min-width: 0; }
.tools-detail-kicker {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 2px;
  color: var(--accent);
  font-size: 11px;
  font-weight: 600;
}
.status-dot {
  width: 7px;
  height: 7px;
  background: var(--accent);
  border-radius: 999px;
}
.tools-detail-title h2 { margin: 0; font-size: 22px; font-weight: 600; color: var(--text); }
.tools-detail-title p {
  max-width: 640px;
  margin: 3px 0 0;
  color: var(--muted);
  font-size: 13px;
}
.tools-detail-body { display: grid; gap: 16px; }
.tools-panel {
  padding: 18px;
  background: var(--panel);
  border: 1px solid var(--line);
  border-radius: var(--radius-md);
}
.panel-head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 14px;
  color: var(--accent);
}
.panel-head strong { color: var(--text); font-size: 15px; font-weight: 600; }
.panel-chip {
  flex: 0 0 auto;
  margin-left: auto;
  padding: 2px 8px;
  color: var(--muted);
  background: var(--accent-soft);
  border-radius: 6px;
  font-size: 12px;
}
.schema-table { width: 100%; border-collapse: collapse; font-size: 13px; }
.schema-table th,
.schema-table td {
  text-align: left;
  padding: 8px 10px;
  border-bottom: 1px solid var(--line);
  vertical-align: top;
}
.schema-table th { color: var(--muted); font-weight: 600; font-size: 12px; }
.schema-table code {
  font-family: 'JetBrains Mono', 'Fira Code', monospace;
  font-size: 12px;
  background: var(--accent-soft);
  padding: 1px 6px;
  border-radius: 5px;
}
.schema-type { color: var(--muted); font-family: 'JetBrains Mono', monospace; font-size: 12px; }
.schema-desc { color: var(--muted); }
.muted { color: var(--muted); }

@media (max-width: 760px) {
  .tools-workspace {
    grid-template-columns: 1fr;
    height: auto;
    min-height: calc(100vh - 110px);
    overflow: visible;
  }
  .tools-sidebar { height: min(360px, 46vh); }
}
</style>
