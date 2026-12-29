import { defineStore } from 'pinia'
import { authApi } from '@/api/auth'
import { readSession, writeSession } from '@/utils/session'

export const useAuthStore = defineStore('auth', {
  state: () => ({ session: readSession(), loading: false }),
  getters: {
    token: state => state.session?.token || '',
    user: state => state.session?.user || null,
    isAuthenticated: state => Boolean(state.session?.token),
  },
  actions: {
    save(session) {
      this.session = session && { token: session.token, user: session.user }
      writeSession(this.session)
    },
    async enter(request) {
      this.loading = true
      try {
        const { item } = await request
        this.save(item)
        return item
      } finally {
        this.loading = false
      }
    },
    login(payload) { return this.enter(authApi.login(payload)) },
    register(payload) { return this.enter(authApi.register(payload)) },
    async logout() {
      try {
        if (this.token) await authApi.logout()
      } finally {
        this.save(null)
      }
    },
  },
})
