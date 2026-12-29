<script setup>
import { useAuthedUrl } from '@/composables/useAuthedUrl'

defineOptions({ inheritAttrs: false })
const props = defineProps({ src: { type: String, default: '' }, alt: { type: String, default: '' } })
const { url, failed } = useAuthedUrl(() => props.src)
</script>

<template>
  <span v-if="failed" class="image-failed">图片加载失败</span>
  <img v-else-if="url" :src="url" :alt="alt" v-bind="$attrs" />
  <span v-else class="image-failed" role="status">图片加载中…</span>
</template>

<style scoped>
.image-failed { color: var(--muted, #707782); font-size: 12px; }
</style>
