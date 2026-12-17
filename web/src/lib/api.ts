import axios from 'axios'
import { setCacheKey } from '@/lib/idb-crypto'
import { attachReplayHeaders, replayHeaderValues } from '@/lib/replayHeaders'

const TOKEN_KEY = 'wx_access_token'

const LEGACY_REFRESH_KEY = 'wx_refresh_token'

export function currentRequestLang (): string {
  let saved = ''
  try { saved = localStorage.getItem('wx_lang') ?? '' } catch {  }
  let lang: 'zh' | 'zhHant' | 'en' | '' = saved === 'zh' || saved === 'zhHant' || saved === 'en' ? saved : ''
  if (!lang) {
    const nav = typeof navigator !== 'undefined' ? (navigator.languages ?? [navigator.language ?? '']) : []
    let picked = false
    for (const code of nav) {
      const c = String(code || '').toLowerCase()
      if (!c.startsWith('zh')) continue
      lang = /hant|-tw|-hk|-mo\b/.test(c) ? 'zhHant' : 'zh'
      picked = true
      break
    }
    if (!picked) lang = 'en'
  }
  return lang === 'zh' ? 'zh-Hans' : lang === 'zhHant' ? 'zh-Hant' : 'en'
}

function withLangHeaders (headers: Record<string, unknown>): void {
  const lang = currentRequestLang()
  headers['X-Lang'] = lang
  headers['Accept-Language'] = lang === 'zh-Hans' ? 'zh-CN,zh;q=0.9' : lang === 'zh-Hant' ? 'zh-TW,zh;q=0.9' : 'en'
}

export function getAccessToken (): string {
  return localStorage.getItem(TOKEN_KEY) ?? ''
}

export function getRefreshToken (): string {
  return getAccessToken()
}

export function saveTokens (access: string, _refresh?: string) {

  localStorage.setItem(TOKEN_KEY, access)
  localStorage.removeItem(LEGACY_REFRESH_KEY)
}

export function clearTokens () {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(LEGACY_REFRESH_KEY)
  // httpOnly cookie 清不掉（JS 不可写），由后端 /auth/logout 的 Set-Cookie 失效负责；登出端点被调用时服务端 ClearRefreshCookie 会下发过期 cookie。
}

export const api = axios.create({
  baseURL: '/api',
  timeout: 20_000,
})

api.interceptors.request.use(config => {
  const token = getAccessToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  // 写请求统一按 JSON 发送：无请求体的 POST/PUT/PATCH/DELETE 也补一个 {}，
  // 避免浏览器/axios 省略 Content-Type 或不带 JSON 头，被后端请求头守卫拦截（415）。
  const method = String(config.method ?? 'get').toLowerCase()
  if (method === 'post' || method === 'put' || method === 'patch' || method === 'delete') {
    const data = config.data
    const isForm = typeof FormData !== 'undefined' && data instanceof FormData
    const isBlob = typeof Blob !== 'undefined' && data instanceof Blob
    const isBinary = data instanceof ArrayBuffer || (typeof ArrayBuffer !== 'undefined' && ArrayBuffer.isView(data))
    if (!isForm && !isBlob && !isBinary) {
      if (data === undefined || data === null) config.data = {}
      config.headers['Content-Type'] = 'application/json'
    }
  }
  withLangHeaders(config.headers as unknown as Record<string, unknown>)
  attachReplayHeaders(config.headers as unknown as Record<string, unknown>, String(config.method ?? 'get'))
  return config
})

let refreshing: Promise<string> | null = null

api.interceptors.response.use(
  res => res,
  async error => {
    const original = error.config
    if (error.response?.status === 401 && original && !original._retry && getRefreshToken()) {
      original._retry = true
      try {

        refreshing = refreshing ?? axios.post('/api/auth/refresh', {}, {
          timeout: 20_000,
          headers: {
            'Content-Type': 'application/json',
            'X-Lang': currentRequestLang(),
            'Accept-Language': currentRequestLang(),
            ...replayHeaderValues('post'),
          },
        })
          .then(res => {
            saveTokens(res.data.accessToken, res.data.refreshToken ?? res.data.accessToken)

            if (res.data.cacheKey) setCacheKey(res.data.cacheKey)
            return res.data.accessToken as string
          })
          // 失败也要释放共享刷新 promise，finally 统一兜底
          .finally(() => {
            refreshing = null
          })
        const token = await refreshing
        original.headers.Authorization = `Bearer ${token}`
        return api(original)
      } catch (refreshError: any) {

        if (refreshError?.response && [401, 403].includes(refreshError.response.status)) {
          clearTokens()
          // 跨账号隔离：上个账号的 IDB 消息/媒体缓存必须清掉，否则换账号登录后files.ts 的本地缓存会绕过服务端权限校验直接回放旧账号的图片
          try {
            const files = await import('@/lib/files')
            const idb = await import('@/lib/idb')
            await files.clearMediaCache()
            await idb.idbClearMessages()
          } catch {  }
          if (window.location.pathname !== '/login') {
            window.location.href = '/login'
          }
        }
      }
    }
    throw error
  },
)
