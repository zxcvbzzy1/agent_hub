<script setup>
import { computed, ref } from 'vue'
import { LogoutOutlined, UpOutlined } from '@ant-design/icons-vue'
import UserAvatar from '@/components/UserAvatar.vue'
import { useAuthStore } from '@/stores/auth'

defineEmits(['logout'])
const auth = useAuthStore()
const open = ref(false)
const name = computed(() => auth.user?.display_name || auth.user?.username || '')
</script>

<template>
  <div class="account">
    <a-popover v-model:open="open" trigger="click" placement="topLeft" :overlay-inner-style="{ width: '232px', padding: '12px' }">
      <template #content>
        <div class="account-panel">
          <strong>{{ name }}</strong>
          <span v-if="auth.user?.username">用户名 {{ auth.user.username }}</span>
          <a-button block @click="open = false; $emit('logout')"><template #icon><LogoutOutlined /></template>退出登录</a-button>
        </div>
      </template>
      <button type="button" class="account-button" :title="name" :aria-label="`账号：${name}`" :aria-expanded="open">
        <UserAvatar :src="auth.user?.avatar_url" :name="name" />
        <span class="account-name main-label">{{ name }}</span>
        <UpOutlined class="account-arrow main-label" :rotate="open ? 180 : 0" />
      </button>
    </a-popover>
  </div>
</template>

<style scoped>
.account { flex: 0 0 auto; padding: 8px 10px; border-top: 1px solid var(--line); }
.account-button { display: flex; align-items: center; gap: 10px; width: 100%; height: 52px; padding: 0 6px; color: var(--text); text-align: left; background: transparent; border: 0; border-radius: var(--radius-sm); cursor: pointer; }
.account-button > :first-child { flex: 0 0 auto; }
.account-button:hover { background: var(--hover); }
.account-button:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
.account-name { flex: 1; min-width: 0; overflow: hidden; font-weight: 500; text-overflow: ellipsis; white-space: nowrap; }
.account-arrow { color: var(--muted); font-size: 11px; }
.account-panel { display: grid; gap: 2px; }
.account-panel strong { overflow-wrap: anywhere; }
.account-panel span { color: var(--muted); font-size: 12px; overflow-wrap: anywhere; }
.account-panel .ant-btn { margin-top: 10px; }
</style>
