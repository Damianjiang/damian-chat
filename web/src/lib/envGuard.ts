import { api } from '@/lib/api'
import { notifyDialog } from '@/lib/confirm'
import { t } from '@/lib/i18n'

export interface EnvCheckResult {
  signals: string[]
  score: number
  page: string
}

function globals (): Record<string, unknown> {
  return window as unknown as Record<string, unknown>
}

export function inspectBrowserEnv (): EnvCheckResult {
  const signals: string[] = []
  let score = 0
  const g = globals()
  const add = (name: string, weight: number): void => {
    signals.push(name)
    score += weight
  }
  const nav = navigator as unknown as Record<string, unknown>
  if (nav.webdriver === true) add('webdriver', 4)
  for (const key of ['__nightmare', '_phantom', '__phantomas', 'callPhantom', '__selenium', 'selenium', '__webdriver_evaluate', '__driver_evaluate', '_Selenium_IDE_Recorder', 'cdc_adoQpoasnfa76pfcJLmcfl_Array', 'domAutomation', 'domAutomationController']) {
    if (key in g || key in nav) { add('automation-global:' + key, 3); break }
  }
  const ua = (navigator.userAgent || '').toLowerCase()
  if (/headless|phantomjs|electron\/|puppeteer|playwright|selenium/.test(ua)) add('ua-suspect', 3)
  if (!navigator.languages || navigator.languages.length === 0) add('no-languages', 2)
  if (typeof navigator.plugins !== 'undefined' && navigator.plugins.length === 0) add('no-plugins', 1)
  if (window.outerWidth === 0 || window.outerHeight === 0) add('no-outer-size', 2)
  if (screen.width < 200 || screen.height < 200) add('tiny-screen', 2)
  if (!('crypto' in window) || typeof crypto?.subtle === 'undefined') add('no-webcrypto', 1)
  if (typeof Notification !== 'undefined' && Notification.permission === 'denied' && navigator.permissions === undefined) add('permissions-anomaly', 1)
  try {
    const p = navigator.permissions as unknown as { query?: (o: unknown) => Promise<{ state: string }> } | undefined
    if (p && typeof p.query === 'function') {
      void p.query({ name: 'notifications' }).then(res => {
        if (res && res.state === 'prompt' && Notification.permission === 'denied') {
          signals.push('permission-mismatch')
          score += 2
        }
      }).catch(() => {})
    }
  } catch {  }
  return { signals, score, page: location.pathname + location.hash }
}

let reported = false

export async function reportBrowserEnv (): Promise<boolean> {
  if (reported) return true
  reported = true
  const result = inspectBrowserEnv()
  try {
    const res = await api.post('/env-check', result, { timeout: 8000 })
    return res.data?.allowed !== false
  } catch (e) {
    const status = (e as { response?: { status?: number } } | null)?.response?.status
    if (status === 403) {
      notifyDialog(t('envGuard.blocked'), t('envGuard.title'))
      return false
    }
    return true
  }
}

export function scheduleEnvCheck (): void {
  const run = (): void => { void reportBrowserEnv() }
  const idle = (window as unknown as { requestIdleCallback?: (cb: () => void, o?: { timeout: number }) => void }).requestIdleCallback
  if (idle) idle(run, { timeout: 1500 })
  else setTimeout(run, 300)
}
