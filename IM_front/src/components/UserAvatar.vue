<script setup>
import { useAuthedUrl } from '@/composables/useAuthedUrl'

const props = defineProps({ src: { type: String, default: '' }, name: { type: String, default: '' }, size: { type: Number, default: 32 } })
const { url } = useAuthedUrl(() => props.src)
</script>

<template>
  <a-avatar :src="url || undefined" :size="size"><slot>{{ (name || 'A').slice(0, 1).toUpperCase() }}</slot></a-avatar>
</template>
