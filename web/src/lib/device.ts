import { computed, ref } from 'vue'
import { t } from '@/lib/i18n'

export type DeviceKind = 'phone' | 'pad' | 'pc'

const width = ref(typeof window === 'undefined' ? 1280 : window.innerWidth)

if (typeof window !== 'undefined') {
  let timer: ReturnType<typeof setTimeout> | undefined
  window.addEventListener('resize', () => {
    clearTimeout(timer)
    timer = setTimeout(() => {
      width.value = window.innerWidth
    }, 100)
  })
}

export function detectDevice (w: number): DeviceKind {
  const ua = navigator.userAgent
  const platform = navigator.platform
  const touch = navigator.maxTouchPoints ?? 0

  if (/\biPad\b/.test(ua)) {
    return 'pad'
  }

  if (platform === 'MacIntel' && touch > 1) {
    return 'pad'
  }

  if (/\b(?:iPhone|iPod)\b/.test(ua)) {
    return 'phone'
  }
  if (/Android/i.test(ua) && /Mobile/i.test(ua)) {
    return 'phone'
  }
  if (/Windows Phone|IEMobile|Opera Mini/i.test(ua)) {
    return 'phone'
  }
  if (/HarmonyOS/i.test(ua) && /Mobile/i.test(ua)) {
    return 'phone'
  }

  if (/Android/i.test(ua)) {
    return 'pad'
  }
  // 桌面系统（Windows / 桌面 macOS / Linux / ChromeOS）：窗口不窄时一律电脑排版。修：远程桌面等窄窗口曾被宽度兜底误判成手机（PC 上显示 iPhone 界面）
  if (w >= 480 && /\b(?:Windows NT|Mac OS X|X11; (?:Linux|CrOS))\b/.test(ua)) {
    return 'pc'
  }
  // 无明确标识：按宽度兜底
  if (w < 768) {
    return 'phone'
  }
  if (w < 1200) {
    return 'pad'
  }
  return 'pc'
}

export const deviceKind = computed<DeviceKind>(() => detectDevice(width.value))

export const deviceWidth = computed(() => width.value)

export const layoutMode = computed<'page' | 'two' | 'three'>(() => {
  const kind = deviceKind.value
  const w = width.value
  if (kind === 'phone') {
    return 'page'
  }
  if (kind === 'pad') {
    return w < 768 ? 'page' : 'two'
  }
  if (w >= 1024) {
    return 'three'
  }
  if (w >= 768) {
    return 'two'
  }
  return 'page'
})

export const isPageMode = computed(() => layoutMode.value === 'page')

export function deviceLabel (kind: DeviceKind): string {
  return kind === 'phone' ? t('device.phone') : (kind === 'pad' ? t('device.pad') : t('device.pc'))
}
