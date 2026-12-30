<script setup>
import { antdTheme } from '@/utils/theme'

const theme = antdTheme()
</script>

<template>
  <a-config-provider :theme="theme"><RouterView /></a-config-provider>
</template>
