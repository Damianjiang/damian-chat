import { detectDevice } from '@/lib/device'

export type PerfLevel = 'full' | 'low'

let cached: PerfLevel | null = null

function lowEndDesktop (): boolean {
  const cores = typeof navigator !== 'undefined' ? (navigator.hardwareConcurrency ?? 0) : 0
  const memGB = typeof navigator !== 'undefined' ? (navigator as unknown as { deviceMemory?: number }).deviceMemory : undefined
  if (cores > 0 && cores <= 4) return true
  if (memGB != null && memGB <= 4) return true
  return false
}

function isTouchMobile (): boolean {
  try {
    return window.matchMedia('(pointer: coarse)').matches
      || window.matchMedia('(hover: none) and (max-width: 1024px)').matches
  } catch {
    return false
  }
}

export function resolvePerfLevel (): PerfLevel {
  if (typeof window === 'undefined' || typeof navigator === 'undefined') return 'full'
  const kind = detectDevice(window.innerWidth)

  if (kind === 'phone' || kind === 'pad') return 'low'
  if (isTouchMobile()) return 'low'

  if (lowEndDesktop()) return 'low'
  return 'full'
}

export function getPerf (): PerfLevel {
  if (cached) return cached
  try {
    cached = resolvePerfLevel()
  } catch {
    cached = 'full'
  }
  return cached
}

export function isLowPerf (): boolean {
  return getPerf() === 'low'
}

export function applyPerf (root: HTMLElement = document.documentElement): void {
  const level = getPerf()
  try {
    root.dataset.perf = level
    root.classList.toggle('wx-low-perf', level === 'low')
    root.classList.toggle('wx-high-perf', level === 'full')
  } catch {  }
}
