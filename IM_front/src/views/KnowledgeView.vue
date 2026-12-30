<script setup>
import { FolderOpenOutlined } from '@ant-design/icons-vue'
import SubSidebar from '@/components/layout/SubSidebar.vue'
import SubSidebarToggle from '@/components/layout/SubSidebarToggle.vue'

// 知识库的入口。上传资料和检索完成后替换这里的内容，当前知识库是 route.params.baseId。
</script>

<template>
  <main class="knowledge-page">
    <SubSidebar title="知识库"><a-empty description="还没有知识库" /></SubSidebar>
    <SubSidebarToggle class="placeholder-toggle" />
    <FolderOpenOutlined class="knowledge-icon" />
    <h1>知识库</h1>
    <p>上传资料的功能正在开发。</p>
  </main>
</template>

<style scoped>
.knowledge-page { position: relative; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; height: 100%; padding: 24px; color: var(--muted); }
.knowledge-icon { font-size: 48px; color: var(--line-strong); }
.knowledge-page h1 { margin: 8px 0 0; color: var(--text); font-size: 18px; font-weight: 600; }
.knowledge-page p { margin: 0; }
</style>
