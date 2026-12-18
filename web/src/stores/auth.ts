import type { User } from '@/types'

import { defineStore } from 'pinia'
import { api, clearTokens, saveTokens } from '@/lib/api'
import { clearMediaCache } from '@/lib/files'
import { clearCacheKey, setCacheKey } from '@/lib/idb-crypto'
import { idbClearMedia, idbClearMessages } from '@/lib/idb'
import { useContactsStore } from '@/stores/contacts'
import { useConversationsStore } from '@/stores/conversations'
import { useMomentsStore } from '@/stores/moments'
import { usePollsStore } from '@/stores/polls'

export interface AuthPayload {
  accessToken: string
  refreshToken: string

  cacheKey?: string
  user: User
}

export const useAuthStore = defineStore('auth', {
  state: () => ({
    user: null as User | null,
    theme: 'system' as 'light' | 'dark' | 'system',
  }),
  getters: {

    isLoggedIn: state => !!state.user,
  },
  actions: {

    applySession (payload: AuthPayload) {
      saveTokens(payload.accessToken, payload.refreshToken)

      if (payload.cacheKey) setCacheKey(payload.cacheKey)
      this.user = payload.user
      return payload.user
    },

    async login (account: string, password: string, captchaId: string, captcha: string, passToken: string) {
      const res = await api.post('/auth/login', { account, password, captchaId, captcha, passToken })
      return this.applySession(res.data)
    },

    async loginEmail (email: string, code: string, captchaId: string, captcha: string, passToken: string) {
      const res = await api.post('/auth/login-email', { email, code, captchaId, captcha, passToken })
      return this.applySession(res.data)
    },

    async register (account: string, password: string, registerKey: string, captchaId: string, captcha: string, passToken: string) {
      const res = await api.post('/auth/register', { account, password, registerKey, captchaId, captcha, passToken })
      return this.applySession(res.data)
    },

    async registerEmail (email: string, emailCode: string, password: string, captchaId: string, captcha: string, passToken: string) {
      const res = await api.post('/auth/register', { email, emailCode, password, captchaId, captcha, passToken })
      return this.applySession(res.data)
    },

    async fetchMe () {
      const res = await api.get('/users/me')
      if (res.data?.cacheKey) setCacheKey(res.data.cacheKey)
      this.user = res.data
      return res.data as User
    },

    async clearLocalAccountData () {
      useConversationsStore().$reset()
      try {
        (await import('@/stores/conversations')).clearConversationCache()
      } catch {  }
      useContactsStore().$reset()
      useMomentsStore().$reset()
      usePollsStore().$reset()
      // 浏览器缓存（IDB 聊天记录 + 媒体 blob）一并清除：防止同浏览器换账号后看到上一账号缓存的消息 / 文件内容。
      await Promise.all([
        idbClearMessages().catch(() => {}),
        clearMediaCache().catch(() => {}),
      ])
    },

    async logout () {
      // 动态 import 避免与 realtime.ts 的循环依赖
      try {
        (await import('@/lib/realtime')).stopRealtime()
      } catch {  }

      try {
        await api.post('/auth/logout')
      } catch {  }
      clearTokens()
      clearCacheKey()
      this.user = null
      await this.clearLocalAccountData()
    },

    async accountSwitchGuard (userId: string) {
      let last = ''
      try { last = localStorage.getItem('wx_last_uid') ?? '' } catch {  }
      try { localStorage.setItem('wx_last_uid', userId) } catch {  }
      // 首次登录（last 为空）也清理一次，兜底老版本可能遗留的 IDB 缓存；同账号复登保留缓存。
      if (last === userId) return
      await this.clearLocalAccountData()
    },
  },
})
