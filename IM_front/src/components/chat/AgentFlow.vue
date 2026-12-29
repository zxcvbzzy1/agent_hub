<script setup>
import { reactive } from 'vue'
import { LoadingOutlined, RightOutlined } from '@ant-design/icons-vue'
import { useAgentFlow } from '@/composables/useAgentFlow'
import { formatTime } from '@/utils/messages'

// 一个智能体的流程。工具调用默认收起，其余内容直接显示。
const props = defineProps({ runId: { type: String, required: true }, agentId: { type: String, required: true }, active: Boolean })
const { rows, status, loading, reload } = useAgentFlow(() => props.runId, () => props.agentId, () => props.active)
const opened = reactive(new Set())
const toolLabels = { running: ['执行中', 'blue'], retrying: ['重试中', 'orange'], finished: ['成功', 'green'], failed: ['失败', 'red'] }
function toggle(key) { if (!opened.delete(key)) opened.add(key) }
</script>

<template>
  <div class="agent-flow">
    <a-button v-if="status === 'failed'" type="link" size="small" @click="reload">流程加载失败，重试</a-button>
    <div v-else-if="status === 'reconnecting'" class="trace-loading" role="status">连接已断开，正在重新连接…</div>
    <div v-if="loading && !rows.length" class="trace-loading" role="status"><LoadingOutlined spin /> 正在加载流程…</div>
    <div v-else-if="!rows.length" class="trace-loading">{{ active ? '等待开始…' : '没有可显示的步骤' }}</div>
    <div v-else class="trace-timeline">
      <div v-for="row in rows" :key="row.key" class="trace-node" :class="row.tone">
        <span class="trace-dot"></span>
        <div v-if="row.kind === 'divider'" class="flow-divider">{{ row.title }}</div>
        <div v-else-if="row.kind === 'tool'" class="trace-node-body">
          <button class="trace-node-head flow-toggle" :aria-expanded="opened.has(row.key)" @click="toggle(row.key)">
            <strong>{{ row.title }}</strong>
            <a-tag :color="toolLabels[row.status][1]">{{ toolLabels[row.status][0] }}</a-tag>
            <span>{{ formatTime(row.created_at) }}</span>
            <RightOutlined class="flow-chevron" :class="{ expanded: opened.has(row.key) }" />
          </button>
          <template v-if="opened.has(row.key)">
            <small v-if="row.arguments">参数</small><pre v-if="row.arguments">{{ row.arguments }}</pre>
            <small v-if="row.body">结果</small><pre v-if="row.body">{{ row.body }}</pre>
          </template>
        </div>
        <div v-else class="trace-node-body">
          <div class="trace-node-head">
            <strong>{{ row.title }}</strong><LoadingOutlined v-if="row.kind === 'streaming'" spin /><span>{{ formatTime(row.created_at) }}</span>
          </div>
          <pre v-if="row.body">{{ row.body }}</pre>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.flow-toggle { width: 100%; padding: 0; border: 0; background: transparent; font: inherit; text-align: left; cursor: pointer; }
.flow-chevron { margin-left: auto; transition: transform 0.18s ease; }
.flow-chevron.expanded { transform: rotate(90deg); }
.flow-divider { color: var(--muted, #707782); font-size: 12px; }
.agent-flow small { color: var(--muted, #707782); }
</style>
