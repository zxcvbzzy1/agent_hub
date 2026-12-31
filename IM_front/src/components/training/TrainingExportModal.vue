<script setup>
import { computed } from 'vue'
import { fileSize } from '@/api/files'
import { exportTarget, useTrainingExport } from '@/composables/useTrainingExport'
import { previewText, trainingFormats } from '@/utils/trainingExport'

const { options, preview, loading, failed, downloading, refresh, download } = useTrainingExport()
const hint = computed(() => trainingFormats.find(item => item.value === options.format).hint)
const skipped = computed(() => preview.value?.skipped || [])
</script>

<template>
  <!-- 可以从轨迹弹窗里打开，要显示在它上面。 -->
  <a-modal :open="Boolean(exportTarget)" title="导出训练数据" :width="520" :z-index="1010" ok-text="下载" cancel-text="取消"
    :ok-button-props="{ disabled: !preview?.rows }" :confirm-loading="downloading" @ok="download" @cancel="exportTarget = null">
    <div class="training-export">
      <p class="training-export-target">{{ exportTarget?.title }}</p>
      <div class="training-export-format">
        <a-radio-group v-model:value="options.format" button-style="solid" aria-label="导出格式">
          <a-radio-button v-for="item in trainingFormats" :key="item.value" :value="item.value">{{ item.label }}</a-radio-button>
        </a-radio-group>
        <p class="training-export-hint">{{ hint }}</p>
      </div>
      <div class="training-export-options">
        <a-checkbox v-model:checked="options.includeFailed">包括执行失败的任务</a-checkbox>
        <a-checkbox v-model:checked="options.includeReasoning">包括模型的思考内容</a-checkbox>
      </div>
      <div class="training-export-preview" role="status" aria-live="polite">
        <a-spin v-if="loading" size="small" tip="正在统计" />
        <span v-else-if="failed">统计失败 <a-button type="link" size="small" @click="refresh">重试</a-button></span>
        <template v-else-if="preview">
          <strong>{{ previewText(preview) }}</strong>
          <span v-if="preview.files">包含 {{ preview.files }} 个图片和文件（{{ fileSize(preview.file_bytes) }}），数据里用相对路径引用</span>
          <template v-if="skipped.length">
            <span>没有导出的内容：</span>
            <ul><li v-for="item in skipped" :key="item.reason">{{ item.reason }}（{{ item.count }} 项）</li></ul>
          </template>
        </template>
      </div>
      <p class="training-export-hint">文字里能识别的密钥和密码会自动遮盖，图片、文件和其他内容原样导出。</p>
    </div>
  </a-modal>
</template>

<style scoped>
.training-export { display: grid; gap: 16px; padding-top: 4px; }
.training-export p { margin: 0; }
.training-export-target { overflow: hidden; color: var(--muted); text-overflow: ellipsis; white-space: nowrap; }
.training-export .training-export-hint { color: var(--muted); font-size: 12px; }
.training-export-format { display: grid; justify-items: start; gap: 8px; }
.training-export-options { display: flex; flex-wrap: wrap; gap: 8px 20px; }
.training-export-preview { display: grid; align-content: center; gap: 4px; min-height: 64px; padding: 12px 14px; border-radius: 8px; background: var(--accent-soft); font-size: 13px; }
.training-export-preview strong { font-weight: 600; }
.training-export-preview ul { margin: 0; padding-left: 18px; }
</style>
