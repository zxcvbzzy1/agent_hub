<script setup>
import { ref, watch } from 'vue'
import { message } from 'ant-design-vue'
import { runApi } from '@/api/im'

// target: { run_id, file_path, base_sha, content }
const target = defineModel('target', { type: Object, default: null })
const content = ref('')
const saving = ref(false)
watch(target, value => { content.value = value?.content || '' })

async function save() {
  saving.value = true
  try {
    const { run_id: runId, file_path, base_sha } = target.value
    const { item } = await runApi.saveFile(runId, { file_path, base_sha, content: content.value })
    message.success(`已写回原文件${item.version ? `（v${item.version}）` : ''}`)
    target.value = null
  } catch { /* 请求层已经提示错误，修改的内容仍然保留。 */ } finally { saving.value = false }
}
</script>

<template>
  <a-modal :open="Boolean(target)" :title="`编辑文件 · ${target?.file_path || ''}`" :width="760" :confirm-loading="saving"
    ok-text="保存到原文件" cancel-text="取消" @ok="save" @cancel="target = null">
    <a-textarea v-model:value="content" :auto-size="{ minRows: 12, maxRows: 24 }" class="file-editor" aria-label="文件内容" />
  </a-modal>
</template>

<style scoped>
.file-editor { font-family: SFMono-Regular, Consolas, 'Liberation Mono', Menlo, monospace; font-size: 12.5px; line-height: 1.6; }
</style>
