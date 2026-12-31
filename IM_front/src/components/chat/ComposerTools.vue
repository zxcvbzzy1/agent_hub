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
defineEmits(['inspect-context'])
const chat = useChatStore()
const extension = computed(() => ({
  items: props.files.draft.value.items, targetKey: chat.scopeKey, active: props.active, disabled: props.composer.sending.value,
  mode: chat.settings.mode, fullAccess: chat.access.full_access, memoryEnabled: chat.settings.memory_write_enabled, knowledge: chat.settings.knowledge, saving: props.settings.saving.value,
  workspacePath: props.settings.workspacePath.value, importing: props.settings.importing.value,
  importProgress: props.settings.progress.value,
}))
</script>

<template>
  <ComposerExtensions v-bind="extension" @upload="files.uploadFiles" @reuse="files.addExisting" @remove="files.removeItem" @retry="files.retry"
    @mode-change="mode => settings.save({ mode })" @access-change="value => settings.saveAccess({ full_access: value })" @memory-change="value => settings.save({ memory_write_enabled: value })" @save-path="settings.saveWorkspacePath" @knowledge-change="knowledge => settings.save({ knowledge })"
    @import-drop="settings.importDrop" @import-files="settings.importFiles" @cancel-import="settings.cancelImport" />
  <ContextUsage :items="usage.items.value" :loading="usage.loading.value" :scope-key="chat.run?.run_id || chat.scopeKey" @refresh="usage.refresh"
    @inspect="agentId => $emit('inspect-context', agentId)" />
</template>
