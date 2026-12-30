<script setup>
import { MenuFoldOutlined } from '@ant-design/icons-vue'
import { useLayoutStore } from '@/stores/layout'

// 页面用它提供二级边栏的内容，会放到 AppLayout 里一级边栏的右侧。不用它的页面没有二级边栏。
defineProps({ title: { type: String, required: true }, note: { type: String, default: '' } })
const layout = useLayoutStore()
</script>

<template>
  <Teleport defer to="#sub-sidebar">
    <div class="sub-head">
      <div><h2>{{ title }}</h2><span v-if="note">{{ note }}</span></div>
      <div class="sub-actions">
        <slot name="actions" />
        <a-tooltip title="收起二级边栏">
          <a-button class="sub-collapse" shape="circle" aria-label="收起二级边栏" @click="layout.setSubOpen(false)"><template #icon><MenuFoldOutlined /></template></a-button>
        </a-tooltip>
      </div>
    </div>
    <div class="sub-body"><slot /></div>
  </Teleport>
</template>
