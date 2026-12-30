<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { DashboardOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { getModelPerformance } from '@/api/performance'
import MetricChart from '@/components/performance/MetricChart.vue'
import {
  RANGE_OPTIONS, bucketLabels, formatMetric, metricLines, modelColors, visibleModels,
} from '@/utils/modelPerformance'
import { chartColors, chartOtherColor } from '@/utils/theme'

const palette = chartColors()
const range = ref('24h')
const selected = ref('')
const report = ref(null)
const loading = ref(false)
const failed = ref(false)
const colors = ref({})
let request = 0

const models = computed(() => report.value?.models || [])
const charted = computed(() => visibleModels(models.value, selected.value, palette.length))
const rows = computed(() => visibleModels(models.value, selected.value, models.value.length))
const labels = computed(() => report.value ? bucketLabels(report.value) : [])
const charts = computed(() => (report.value?.metrics || []).map((metric) => ({
  metric, lines: metricLines(report.value, metric.key, charted.value) })))
const modelOptions = computed(() => [{ value: '', label: '全部模型' },
  ...models.value.map((item) => ({ value: item.model, label: item.model }))])

async function load() {
  const current = ++request
  loading.value = true
  failed.value = false
  try {
    const response = await getModelPerformance(range.value)
    if (current !== request) return
    report.value = response.item
    colors.value = modelColors(models.value, palette, chartOtherColor(), colors.value)
    if (!models.value.some((item) => item.model === selected.value)) selected.value = ''
  } catch {
    // 不留下另一个时间范围的数据，避免看错。
    if (current === request) { failed.value = true; report.value = null }
  } finally {
    if (current === request) loading.value = false
  }
}

watch(range, load)
onMounted(load)
</script>

<template>
  <main class="performance-workspace">
    <header class="performance-heading">
      <div class="heading-icon"><DashboardOutlined /></div>
      <div><h1>模型性能</h1><p>统计你的任务里的模型调用，不包含记忆提取和智能体创建助手。</p></div>
    </header>

    <div class="performance-filters">
      <a-radio-group v-model:value="range" :options="RANGE_OPTIONS" option-type="button" aria-label="时间范围" />
      <a-select v-model:value="selected" :options="modelOptions" :disabled="!models.length" class="model-select" aria-label="模型" />
      <a-button :loading="loading" @click="load"><template #icon><ReloadOutlined /></template>刷新</a-button>
    </div>

    <a-alert v-if="failed" type="error" show-icon message="性能数据加载失败">
      <template #action><a-button size="small" @click="load">重试</a-button></template>
    </a-alert>
    <a-spin v-else :spinning="loading">
      <template v-if="models.length">
        <div class="performance-charts">
          <MetricChart v-for="item in charts" :key="item.metric.key" :metric="item.metric" :labels="labels" :lines="item.lines" :colors="colors" />
        </div>
        <p v-if="!selected && models.length > charted.length" class="chart-note">图上只画调用最多的 {{ charted.length }} 个模型，其他模型可以在上面选择。</p>
        <section class="performance-table">
          <table>
            <thead><tr><th>模型</th><th class="number">调用次数</th><th v-for="metric in report.metrics" :key="metric.key" class="number">{{ metric.label }}</th></tr></thead>
            <tbody>
              <tr v-for="item in rows" :key="item.model">
                <td><span class="model-name"><i :style="{ background: colors[item.model] }" />{{ item.model }}</span></td>
                <td class="number">{{ item.calls }}</td>
                <td v-for="metric in report.metrics" :key="metric.key" class="number" :title="item.values[metric.key] ? `${item.values[metric.key].samples} 次有数据` : ''">
                  {{ formatMetric(metric.unit, item.values[metric.key]?.value) }}
                </td>
              </tr>
            </tbody>
          </table>
        </section>
      </template>
      <section v-else class="performance-empty">
        <a-empty :description="loading ? '正在读取数据' : '这段时间没有模型调用，完成一次任务后显示'" />
      </section>
    </a-spin>
  </main>
</template>

<style scoped>
.performance-workspace { width: min(1400px, 100%); margin: 0 auto; padding: 28px 32px 48px; color: var(--text); }
.performance-heading { display: flex; align-items: center; gap: 16px; margin-bottom: 20px; }
.heading-icon { display: grid; place-items: center; flex-shrink: 0; width: 44px; height: 44px; border-radius: var(--radius-md); color: var(--accent); background: var(--accent-soft); font-size: 20px; }
h1 { margin: 0 0 4px; font-size: 22px; font-weight: 600; }
.performance-heading p, .chart-note { margin: 0; color: var(--muted); font-size: 13px; }
.performance-filters { display: flex; flex-wrap: wrap; gap: 12px; margin-bottom: 20px; }
.model-select { width: 220px; }
.performance-charts { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 16px; }
.chart-note { margin-top: 12px; }
.performance-table { margin-top: 16px; overflow-x: auto; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius-md); }
table { width: 100%; min-width: 520px; border-collapse: collapse; font-size: 13px; }
th, td { padding: 13px 20px; text-align: left; }
th { color: var(--muted); font-size: 12px; font-weight: 500; white-space: nowrap; }
td { border-top: 1px solid var(--line); }
.number { text-align: right; font-variant-numeric: tabular-nums; }
.model-name { display: inline-flex; align-items: center; gap: 8px; overflow-wrap: anywhere; }
.model-name i { flex-shrink: 0; width: 10px; height: 10px; border-radius: 3px; }
.performance-empty { padding: 72px 20px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--radius-md); }
@media (max-width: 960px) { .performance-charts { grid-template-columns: minmax(0, 1fr); } }
@media (max-width: 720px) { .performance-workspace { padding: 18px 12px 32px; } .model-select { flex: 1 1 160px; width: auto; } table { min-width: 0; } th, td { padding: 12px 10px; } th { white-space: normal; } }
</style>
