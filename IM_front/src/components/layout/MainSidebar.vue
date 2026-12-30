<script setup>
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  BookOutlined, DashboardOutlined, DatabaseOutlined, FolderOpenOutlined, MenuFoldOutlined, MenuUnfoldOutlined,
  MessageOutlined, PlusOutlined, ToolOutlined,
} from '@ant-design/icons-vue'
import { useChatStore } from '@/stores/chat'
import { useLayoutStore } from '@/stores/layout'
import AccountMenu from './AccountMenu.vue'

// 一级边栏。二级边栏的内容由各个页面用 SubSidebar 提供。
defineEmits(['logout'])
const chat = useChatStore()
const layout = useLayoutStore()
const route = useRoute()
const router = useRouter()
const toggleLabel = computed(() => layout.mainOpen ? '收起主边栏' : '展开主边栏')
const items = [
  { name: 'chat', label: '会话', icon: MessageOutlined },
  { name: 'knowledge', label: '知识库', icon: FolderOpenOutlined },
  { name: 'skills', label: '技能', icon: BookOutlined },
  { name: 'memory', label: '记忆', icon: DatabaseOutlined },
  { name: 'tools', label: '工具', icon: ToolOutlined },
  { name: 'performance', label: '性能', icon: DashboardOutlined },
]

function startChat() {
  chat.openDraft()
  layout.setDrawer(false)
  router.push({ name: 'chat' })
}
</script>

<template>
  <nav class="main-sidebar" aria-label="主导航">
    <div class="main-head">
      <span class="app-mark"><MessageOutlined /></span>
      <strong class="main-label">Agent IM</strong>
      <button type="button" class="main-toggle" :title="toggleLabel" :aria-label="toggleLabel" :aria-expanded="layout.mainOpen" @click="layout.toggleMain()">
        <MenuFoldOutlined v-if="layout.mainOpen" /><MenuUnfoldOutlined v-else />
      </button>
    </div>
    <div class="main-items">
      <button type="button" class="main-item main-new" title="新会话" aria-label="新会话" @click="startChat">
        <PlusOutlined /><span class="main-label">新会话</span>
      </button>
      <RouterLink v-for="item in items" :key="item.name" :to="{ name: item.name }" class="main-item" :class="{ active: route.name === item.name }"
        :title="item.label" :aria-label="item.label" :aria-current="route.name === item.name ? 'page' : undefined">
        <component :is="item.icon" /><span class="main-label">{{ item.label }}</span>
      </RouterLink>
    </div>
    <AccountMenu @logout="$emit('logout')" />
  </nav>
</template>

<style scoped>
.main-sidebar { display: flex; flex: 0 0 auto; flex-direction: column; width: 188px; background: var(--panel); border-right: 1px solid var(--line); }
.main-head { display: flex; flex: 0 0 auto; align-items: center; gap: 10px; height: var(--header-height); padding: 0 12px 0 18px; border-bottom: 1px solid var(--line); }
.main-head strong { flex: 1; font-size: 15px; font-weight: 600; white-space: nowrap; }
.main-toggle { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; color: var(--muted); background: transparent; border: 0; border-radius: var(--radius-sm); cursor: pointer; }
.main-toggle:hover { color: var(--text); background: var(--hover); }
.main-items { display: flex; flex: 1 1 auto; flex-direction: column; gap: 4px; min-height: 0; padding: 12px 10px; overflow-y: auto; }
.main-item { display: flex; flex: 0 0 auto; align-items: center; gap: 12px; width: 100%; height: 44px; padding: 0 13px; color: var(--text); font-size: 14px; text-align: left; text-decoration: none; white-space: nowrap; background: transparent; border: 0; border-radius: var(--radius-sm); cursor: pointer; transition: background 0.16s ease; }
.main-item > :first-child { font-size: 18px; }
.main-item:hover { background: var(--hover); }
.main-item.active { font-weight: 600; background: var(--accent-soft); }
.main-new { margin-bottom: 8px; color: #fff; background: var(--accent); }
.main-new:hover { background: var(--accent-hover); }
.main-item:focus-visible, .main-toggle:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
@media (min-width: 761px) {
  .main-shut .main-sidebar { width: 65px; }
  .main-shut .main-sidebar :deep(.main-label), .main-shut .app-mark { display: none; }
  .main-shut .main-head { justify-content: center; padding: 0; }
  .main-compact .app-mark { display: grid; }
  .main-compact .main-toggle { display: none; }
}
@media (max-width: 760px) {
  .main-sidebar { width: 128px; }
  .main-toggle, .app-mark { display: none; }
  .main-head { height: 52px; padding: 0 14px; }
  .main-item { gap: 10px; padding: 0 10px; }
}
</style>
