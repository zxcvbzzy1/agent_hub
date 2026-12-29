<script setup>
import { computed, inject, provide } from 'vue'
import { CHAT_PAGE, CHAT_ROW } from '../composables/useChatPage.js'
const props = defineProps({ entryKey: String, scopeKey: String, visible: Boolean })
const page = inject(CHAT_PAGE)
provide(CHAT_ROW, { page, key: props.entryKey, scopeKey: props.scopeKey, priority: computed(() => props.visible ? 0 : 1) })
</script>

<template><slot /></template>
