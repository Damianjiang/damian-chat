import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import Noop from '@/components/Noop.vue'
import { api, clearTokens, getAccessToken, getRefreshToken } from '@/lib/api'
import { setCacheKey } from '@/lib/idb-crypto'
import { installNavigationMotion } from '@/lib/navigationMotion'
import { useAuthStore } from '@/stores/auth'

declare module 'vue-router' {
  interface RouteMeta {
    public?: boolean
    section?: 'chat' | 'contacts' | 'moments' | 'discovery' | 'search' | 'me'
    detail?: 'chat' | 'group' | 'contact' | 'moments' | 'settings' | 'personalize' | 'profile' | 'favorites' | 'blocked'
    hideBottom?: boolean
  }
}

const routes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'login',
    component: () => import('@/views/LoginView.vue'),
    meta: { public: true },
  },
  {
    path: '/about',
    name: 'about',
    component: () => import('@/views/AboutView.vue'),
    meta: { public: true },
  },
  {
    path: '/status',
    name: 'status',
    component: () => import('@/views/StatusView.vue'),
    meta: { public: true },
  },
  {
    path: '/',
    component: () => import('@/components/WeChatAppShell.vue'),
    children: [
      { path: '', redirect: '/chat' },
      { path: 'chat', name: 'chat', component: Noop, meta: { section: 'chat' } },
      { path: 'chat/:id', name: 'chat-detail', component: Noop, meta: { section: 'chat', detail: 'chat', hideBottom: true } },
      { path: 'contacts', name: 'contacts', component: Noop, meta: { section: 'contacts' } },
      { path: 'contacts/:id', name: 'contact-profile', component: Noop, meta: { section: 'contacts', detail: 'contact', hideBottom: true } },
      { path: 'group/:id', name: 'group', component: Noop, meta: { section: 'chat', detail: 'group', hideBottom: true } },
      { path: 'moments', name: 'moments', component: Noop, meta: { section: 'moments', hideBottom: true } },
      { path: 'moments/:id', name: 'moment-detail', component: Noop, meta: { section: 'moments', detail: 'moments', hideBottom: true } },
      { path: 'discovery', name: 'discovery', component: Noop, meta: { section: 'discovery' } },
      { path: 'search', name: 'search', component: Noop, meta: { section: 'search' } },
      { path: 'me', name: 'me', component: Noop, meta: { section: 'me' } },
      { path: 'settings', name: 'settings', component: Noop, meta: { section: 'me', detail: 'settings', hideBottom: true } },
      { path: 'personalize', name: 'personalize', component: Noop, meta: { section: 'me', detail: 'personalize', hideBottom: true } },
      { path: 'blocked', name: 'blocked', component: Noop, meta: { section: 'me', detail: 'blocked', hideBottom: true } },
      { path: 'profile', name: 'profile', component: Noop, meta: { section: 'me', detail: 'profile', hideBottom: true } },
      { path: 'favorites', name: 'favorites', component: Noop, meta: { section: 'me', detail: 'favorites', hideBottom: true } },
    ],
  },
  { path: '/:pathMatch(.*)*', redirect: '/chat' },
]

const router = createRouter({
  history: createWebHistory(),
  routes,
})

router.onError((error, to) => {
  const msg = String((error as Error)?.message ?? '')
  if (!/Failed to fetch dynamically imported module|Importing a module script failed|error loading dynamically imported module/i.test(msg)) {
    return
  }
  if (sessionStorage.getItem('wx_chunk_reload')) return
  sessionStorage.setItem('wx_chunk_reload', '1')
  location.href = to?.fullPath ?? location.pathname
})

window.addEventListener('vite:preloadError', () => {
  if (sessionStorage.getItem('wx_chunk_reload')) return
  sessionStorage.setItem('wx_chunk_reload', '1')
  location.reload()
})

installNavigationMotion(hook => router.afterEach(hook))

let sessionChecked: Promise<boolean> | null = null

async function verifySession (): Promise<boolean> {
  if (!getAccessToken()) {
    return false
  }
  // 本会话内已登录（登录/注册刚成功）：信任内存 store，跳过重复网络校验
  try {
    if (useAuthStore().user) return true
  } catch {  }
  sessionChecked ??= (async () => {
    try {
      const me = await api.get('/users/me')
      if (me.data?.cacheKey) setCacheKey(me.data.cacheKey)
      return true
    } catch (error: any) {

      if (error?.response?.status === 401 && getRefreshToken()) {
        try {
          // refresh 令牌走 httpOnly cookie（同源自动携带，不再放 body，防它经代理/日志/Referer 泄露）
          const res = await api.post('/auth/refresh')
          if (res.data?.cacheKey) setCacheKey(res.data.cacheKey)
          const { saveTokens } = await import('@/lib/api')
          saveTokens(res.data.accessToken, res.data.refreshToken ?? res.data.accessToken)
          const me = await api.get('/users/me')
          if (me.data?.cacheKey) setCacheKey(me.data.cacheKey)
          return true
        } catch {  }
      }
      clearTokens()
      return false
    } finally {
      sessionChecked = null
    }
  })()
  return sessionChecked
}

router.beforeEach(async to => {
  if (to.meta.public) {

    if (to.name === 'login' && getAccessToken() && await verifySession()) {
      return { name: 'chat' }
    }
    return true
  }
  if (!await verifySession()) {
    return { name: 'login', query: { redirect: to.fullPath } }
  }
  return true
})

export default router
