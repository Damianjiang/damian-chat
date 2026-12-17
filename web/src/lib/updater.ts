import { computed, ref } from 'vue'

export const RUNNING_VERSION: string = typeof __BUILD_VERSION__ !== 'undefined' ? __BUILD_VERSION__ : 'local'

export interface UpdateState {

  available: boolean

  applying: boolean

  progress: number

  latest: string

  running: string

  ignoredVersion: string

  checkedAt: number
}

export const updateState = ref<UpdateState>({
  available: false,
  applying: false,
  progress: 0,
  latest: '',
  running: RUNNING_VERSION,
  ignoredVersion: '',
  checkedAt: 0,
})

export const showUpdatePrompt = computed(() =>
  updateState.value.available
  && !updateState.value.applying
  && updateState.value.latest !== updateState.value.ignoredVersion)

const IGNORE_KEY = 'wx_update_ignored'
const CHECK_INTERVAL_MS = 10 * 60 * 1000

let started = false
let registration: ServiceWorkerRegistration | null = null
let applying = false
let reloading = false

function readIgnored (): string {
  try { return localStorage.getItem(IGNORE_KEY) ?? '' } catch { return '' }
}

function canUseSw (): boolean {
  return 'serviceWorker' in navigator && window.isSecureContext
}

function sleep (ms: number) {
  return new Promise<void>(resolve => setTimeout(resolve, ms))
}

export async function fetchServerVersion (): Promise<string> {
  try {
    const res = await fetch(`/version.json?t=${Date.now()}`, { cache: 'no-store' })
    if (!res.ok) return ''
    const data = await res.json() as { version?: string }
    return data?.version ?? ''
  } catch {
    return ''
  }
}

async function waitForWaiting (reg: ServiceWorkerRegistration | null, timeoutMs: number): Promise<ServiceWorker | null> {
  if (!reg) return null
  if (reg.waiting) return reg.waiting
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    await sleep(200)
    if (reg.waiting) return reg.waiting

    if (!reg.installing && !reg.waiting) {

      await sleep(200)
      if (reg.waiting) return reg.waiting
    }
  }
  return reg.waiting ?? null
}

function markAvailable (latest: string) {
  updateState.value.latest = latest
  updateState.value.running = RUNNING_VERSION
  updateState.value.checkedAt = Date.now()
  updateState.value.ignoredVersion = readIgnored()

  const hasController = !!navigator.serviceWorker?.controller
  updateState.value.available = hasController && !!latest && latest !== RUNNING_VERSION && latest !== updateState.value.ignoredVersion
}

function watchRegistration (reg: ServiceWorkerRegistration) {
  registration = reg
  const onUpdateFound = () => {
    const installing = reg.installing
    if (!installing) return
    installing.addEventListener('statechange', () => {
      if (installing.state !== 'installed') return
      if (!navigator.serviceWorker.controller) return

      updateState.value.ignoredVersion = readIgnored()
      void fetchServerVersion().then(v => {
        updateState.value.latest = v || updateState.value.latest
        updateState.value.available = true
      })
    })
  }
  reg.addEventListener('updatefound', onUpdateFound)
  if (reg.waiting && navigator.serviceWorker.controller) {
    void fetchServerVersion().then(v => { if (v) markAvailable(v) })
  }
}

export async function checkForUpdate (fetchSw = false): Promise<boolean> {
  updateState.value.running = RUNNING_VERSION
  const latest = await fetchServerVersion()
  if (latest) {
    updateState.value.latest = latest
    updateState.value.checkedAt = Date.now()
    updateState.value.ignoredVersion = readIgnored()
  }

  if (canUseSw()) {
    try {
      if (!registration) registration = await navigator.serviceWorker.getRegistration('/') ?? null
      if (registration && fetchSw) await registration.update()
    } catch {  }
  }

  const hasNew = !!latest && latest !== RUNNING_VERSION
  // 版本不同但浏览器还没拿到新 SW：仍然提示（用户点击后走兜底强制刷新）
  updateState.value.available = hasNew && latest !== readIgnored() && !!navigator.serviceWorker?.controller
  return updateState.value.available
}

export async function applyUpdate (): Promise<void> {
  if (applying) return
  applying = true
  updateState.value.applying = true
  updateState.value.progress = 15

  // 总兜底：8 秒还没刷新 → 无脑硬重置（注销 SW + 清 UI 缓存 + 刷新）
  const watchdog = window.setTimeout(() => { void hardReset() }, 8000)

  try {
    let reg = registration
    if (!reg && canUseSw()) reg = await navigator.serviceWorker.getRegistration('/') ?? null

    if (reg) {
      try { await reg.update() } catch {  }
      updateState.value.progress = 35
      const waiting = await waitForWaiting(reg, 4000)
      if (waiting) {
        const controllerChanged = new Promise<void>(resolve => {
          const onChange = () => {
            navigator.serviceWorker.removeEventListener('controllerchange', onChange)
            resolve()
          }
          navigator.serviceWorker.addEventListener('controllerchange', onChange)
          setTimeout(() => {
            navigator.serviceWorker.removeEventListener('controllerchange', onChange)
            resolve()
          }, 4000)
        })
        waiting.postMessage({ type: 'SKIP_WAITING' })
        updateState.value.progress = 70
        await controllerChanged
        updateState.value.progress = 100
        window.clearTimeout(watchdog)
        hardReload()
        return
      }
    }

    updateState.value.progress = 70
    window.clearTimeout(watchdog)
    await hardReset()
  } catch {
    window.clearTimeout(watchdog)
    await hardReset()
  }
}

export function snoozeUpdate () {
  updateState.value.available = false
}

export function ignoreUpdate () {
  const v = updateState.value.latest
  if (v) {
    try { localStorage.setItem(IGNORE_KEY, v) } catch {  }
  }
  updateState.value.ignoredVersion = v
  updateState.value.available = false
}

function hardReload () {
  if (reloading) return
  reloading = true
  // 用 replace 避免用户点返回又回到旧页面；加时间戳参数绕过任何中间层缓存
  try {
    const url = new URL(location.href)
    url.searchParams.set('_v', String(Date.now()))
    location.replace(url.toString())
  } catch {
    location.reload()
  }
}

async function hardReset () {
  if (reloading) return
  try {
    if ('serviceWorker' in navigator) {
      const regs = await navigator.serviceWorker.getRegistrations()
      await Promise.all(regs.map(r => r.unregister()))
    }
  } catch {  }
  try {
    if ('caches' in window) {
      const keys = await caches.keys()
      await Promise.all(keys.filter(k => k.startsWith('wxui-')).map(k => caches.delete(k)))
    }
  } catch {  }
  updateState.value.progress = 100
  hardReload()
}

export function formatBuild (v: string): string {
  if (!v) return '--'
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/.exec(v)
  if (!m) return v.length > 18 ? v.slice(0, 18) + '…' : v
  const d = new Date(`${m[1]}T${m[2]}:00Z`)
  if (Number.isNaN(d.getTime())) return `${m[1]} ${m[2]}`
  const p = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

export function initUpdater () {
  if (started) return
  started = true

  if (!canUseSw()) return

  // 带构建版本查询参数：绕开 CDN 对 /sw.js 的旧缓存，新版本一定拿到新的 SW
  const swUrl = `/sw.js?v=${encodeURIComponent(RUNNING_VERSION)}`
  navigator.serviceWorker.register(swUrl, { updateViaCache: 'none' })
    .then(reg => {
      watchRegistration(reg)
      try {
        ;(window as unknown as Record<string, unknown>).__swVersion = reg.active?.scriptURL ?? ''
      } catch {  }

      void checkForUpdate(false)
    })
    .catch(() => {  })

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') void checkForUpdate(true)
  })
  window.setInterval(() => { void checkForUpdate(true) }, CHECK_INTERVAL_MS)
}
