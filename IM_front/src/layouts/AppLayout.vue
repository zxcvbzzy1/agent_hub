<script setup>
import { computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { Grid } from 'ant-design-vue'
import { MenuOutlined, PlusOutlined } from '@ant-design/icons-vue'
import MainSidebar from '@/components/layout/MainSidebar.vue'
import { clearAuthedUrls } from '@/composables/useAuthedUrl'
import { useAgentStore } from '@/stores/agents'
import { useAuthStore } from '@/stores/auth'
import { useChatStore } from '@/stores/chat'
import { useConversationStore } from '@/stores/conversations'
import { useLayoutStore } from '@/stores/layout'

const auth = useAuthStore()
const chat = useChatStore()
const layout = useLayoutStore()
const route = useRoute()
const router = useRouter()
const screens = Grid.useBreakpoint()
// 中等宽度放不下两级边栏和内容，一级边栏固定只显示图标。
const compact = computed(() => screens.value.lg === false)

function startChat() {
  chat.openDraft()
  router.push({ name: 'chat' })
}
async function logout() {
  await auth.logout()
  // 换一个用户登录时不能看到上一个用户的内容。
  const conversations = useConversationStore()
  chat.closeStream()
  conversations.stopPolling()
  for (const store of [chat, conversations, useAgentStore()]) store.$reset()
  clearAuthedUrls()
  router.push('/login')
}
function closeOnEscape(event) { if (event.key === 'Escape') layout.setDrawer(false) }

// 窄屏时换到有二级边栏的页面，抽屉留着，方便继续选。在二级边栏里选好后由各页面收起。
watch(() => route.fullPath, () => { if (!route.meta.sub) layout.setDrawer(false) })
onMounted(() => window.addEventListener('keydown', closeOnEscape))
onUnmounted(() => {
  window.removeEventListener('keydown', closeOnEscape)
  layout.setDrawer(false)
})
</script>

<template>
  <div class="app-layout" :class="{ 'main-shut': compact || !layout.mainOpen, 'main-compact': compact, 'sub-shut': !layout.subOpen, 'drawer-open': layout.drawerOpen }">
    <header class="mobile-bar">
      <a-button type="text" aria-label="打开边栏" :aria-expanded="layout.drawerOpen" @click="layout.setDrawer(true)"><template #icon><MenuOutlined /></template></a-button>
      <strong>Agent IM</strong>
      <a-button type="text" aria-label="新会话" @click="startChat"><template #icon><PlusOutlined /></template></a-button>
    </header>
    <div class="app-side">
      <MainSidebar @logout="logout" />
      <aside id="sub-sidebar" class="sub-sidebar" aria-label="二级边栏"></aside>
    </div>
    <div class="app-shade" @click="layout.setDrawer(false)"></div>
    <div class="app-page"><RouterView /></div>
  </div>
</template>
