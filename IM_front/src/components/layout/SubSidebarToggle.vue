<script setup>
import { MenuUnfoldOutlined } from '@ant-design/icons-vue'
import { useLayoutStore } from '@/stores/layout'

// 放在页面标题左侧。二级边栏收起后才显示。
const layout = useLayoutStore()
</script>

<template>
  <a-button v-if="!layout.subOpen" class="sub-expand" shape="circle" title="展开二级边栏" aria-label="展开二级边栏" @click="layout.setSubOpen(true)">
    <template #icon><MenuUnfoldOutlined /></template>
  </a-button>
</template>
