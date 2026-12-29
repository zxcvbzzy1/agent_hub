<script setup>
import { computed } from 'vue'
import ComposerExtensions from '@/components/ComposerExtensions.vue'
import ContextUsage from '@/components/ContextUsage.vue'
import { useChatStore } from '@/stores/chat'

const props = defineProps({
  composer: { type: Object, required: true }, files: { type: Object, required: true },
  settings: { type: Object, required: true }, usage: { type: Object, required: true },
  active: { type: Boolean, default: true },
})
const chat = useChatStore()
const modes = [
  { value: 'react', label: '直接处理', title: '主智能体边做边决定，需要时请其他智能体参与' },
  { value: 'plan', label: '先做计划', title: '先列出步骤，再由各个智能体执行' },
]
const extension = computed(() => ({
  items: props.files.draft.value.items, targetKey: chat.scopeKey, active: props.active, disabled: props.composer.sending.value,
  memoryEnabled: chat.settings.memory_write_enabled, saving: props.settings.saving.value,
  workspacePath: props.settings.workspacePath.value, importing: props.settings.importing.value,
  importProgress: props.settings.progress.value,
}))
</script>

<template>
  <ComposerExtensions v-bind="extension" @upload="files.uploadFiles" @reuse="files.addExisting" @remove="files.removeItem" @retry="files.retry"
    @memory-change="value => settings.save({ memory_write_enabled: value })" @save-path="settings.saveWorkspacePath"
    @import-drop="settings.importDrop" @import-files="settings.importFiles" @cancel-import="settings.cancelImport" />
  <ContextUsage :items="usage.items.value" :loading="usage.loading.value" :scope-key="chat.run?.run_id || chat.scopeKey" @refresh="usage.refresh" />
  <a-segmented class="mode-select" size="small" :options="modes" :value="chat.settings.mode" :disabled="composer.sending.value || settings.saving.value"
    aria-label="执行方式" @change="mode => settings.save({ mode })" />
</template>
