<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { LogoutOutlined, MessageOutlined, BookOutlined, ToolOutlined, DatabaseOutlined, DashboardOutlined } from '@ant-design/icons-vue'
import { useAuthStore } from '@/stores/auth'
import { clearAuthedUrls } from '@/composables/useAuthedUrl'
import { useAgentStore } from '@/stores/agents'
import { useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'

const auth = useAuthStore()
const router = useRouter()
const route = useRoute()
const displayName = computed(() => auth.user?.display_name || auth.user?.username || '')
const imHeaderCollapsed = ref(false)

const activeNav = computed(() => route.name)

function handleImSidebarCollapse(event) {
  imHeaderCollapsed.value = Boolean(event.detail?.collapsed)
}

async function logout() {
  await auth.logout()
  // 换一个用户登录时不能看到上一个用户的内容。
  const chat = useChatStore()
  const conversations = useConversationStore()
  chat.closeStream()
  conversations.stopPolling()
  for (const store of [chat, conversations, useAgentStore()]) store.$reset()
  clearAuthedUrls()
  router.push('/login')
}

onMounted(() => {
  window.addEventListener('im-sidebar-collapse', handleImSidebarCollapse)
})

onUnmounted(() => {
  window.removeEventListener('im-sidebar-collapse', handleImSidebarCollapse)
})
</script>

<template>
  <div class="app-layout" :class="{ 'im-header-collapsed': imHeaderCollapsed }">
    <header class="app-topbar">
      <!-- left: brand -->
      <div class="topbar-brand">
        <div class="topbar-mark"><MessageOutlined /></div>
        <strong>Agent IM</strong>
      </div>

      <!-- center: nav -->
      <nav class="topbar-nav" aria-label="主导航">
        <RouterLink :to="{ name: 'chat' }" class="topbar-link" :class="{ active: activeNav === 'chat' }" :aria-current="activeNav === 'chat' ? 'page' : undefined">
          <MessageOutlined /><span>聊天</span>
        </RouterLink>
        <RouterLink :to="{ name: 'skills' }" class="topbar-link" :class="{ active: activeNav === 'skills' }" :aria-current="activeNav === 'skills' ? 'page' : undefined">
          <BookOutlined /><span>技能库</span>
        </RouterLink>
        <RouterLink :to="{ name: 'tools' }" class="topbar-link" :class="{ active: activeNav === 'tools' }" :aria-current="activeNav === 'tools' ? 'page' : undefined">
          <ToolOutlined /><span>工具</span>
        </RouterLink>
        <RouterLink :to="{ name: 'memory' }" class="topbar-link" :class="{ active: activeNav === 'memory' }" :aria-current="activeNav === 'memory' ? 'page' : undefined">
          <DatabaseOutlined /><span>记忆</span>
        </RouterLink>
        <RouterLink :to="{ name: 'performance' }" class="topbar-link" :class="{ active: activeNav === 'performance' }" :aria-current="activeNav === 'performance' ? 'page' : undefined">
          <DashboardOutlined /><span>性能</span>
        </RouterLink>
      </nav>

      <!-- right: user area -->
      <div class="topbar-user-area">
        <a-avatar :size="28">{{ displayName.slice(0, 1).toUpperCase() }}</a-avatar>
        <span class="topbar-user">{{ displayName }}</span>
        <a-button type="text" size="small" class="topbar-logout" @click="logout">
          <template #icon><LogoutOutlined /></template>
          退出
        </a-button>
      </div>
    </header>
    <RouterView />
  </div>
</template>

<style scoped>
.topbar-nav { display: flex; gap: 4px; align-items: center; justify-content: center; }
.topbar-link { display: inline-flex; align-items: center; justify-content: center; gap: 7px; height: 36px; padding: 0 14px; border-radius: var(--radius-sm); color: var(--muted); text-decoration: none; white-space: nowrap; transition: background 0.16s ease; }
.topbar-link:hover { color: var(--text); background: var(--hover); }
.topbar-link.active { color: var(--accent); background: var(--accent-soft); font-weight: 600; }
.topbar-link:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; }
.topbar-user-area { display: flex; gap: 8px; align-items: center; justify-content: flex-end; min-width: 0; }
.topbar-user { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.topbar-logout { color: var(--muted); }
@media (max-width: 760px) {
  .topbar-link { flex: 1 1 0; padding: 0 6px; }
}
</style>
