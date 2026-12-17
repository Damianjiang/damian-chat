import { t } from '@/lib/i18n'
import { idbGetUserBg, idbClearUserBg, idbPutUserBg } from '@/lib/idb'

export interface FxFlags {

  ripple: boolean

  motion: boolean
}

const FX_KEY = 'wx_fx_flags'

export const FX_DEFAULTS: FxFlags = { ripple: true, motion: true }

function safeGet (): FxFlags {
  try {
    const raw = localStorage.getItem(FX_KEY)
    if (!raw) return { ...FX_DEFAULTS }
    const p = JSON.parse(raw) as Partial<FxFlags>
    return {
      ripple: p.ripple !== false,
      motion: p.motion !== false,
    }
  } catch {
    return { ...FX_DEFAULTS }
  }
}

export function getFx (): FxFlags {
  return safeGet()
}

export function applyFx (fx: FxFlags, root: HTMLElement = document.documentElement): void {
  root.dataset.fxMotion = fx.motion ? 'on' : 'off'

  if (fx.motion) root.classList.remove('wx-no-motion')
  else root.classList.add('wx-no-motion')
}

export function saveFx (fx: FxFlags): void {
  applyFx(fx)
  try {
    localStorage.setItem(FX_KEY, JSON.stringify(fx))
  } catch {  }
  dispatchFxChanged()
}

function dispatchFxChanged (): void {
  try {
    window.dispatchEvent(new CustomEvent('wx:fx-changed'))
  } catch {  }
}

const ALPHA_KEY = 'wx_alpha'

export function getAlpha (): number {
  try {
    const n = Number(localStorage.getItem(ALPHA_KEY))
    if (Number.isFinite(n)) return Math.min(100, Math.max(0, Math.round(n)))
  } catch {  }
  return 100
}

export function applyAlpha (n: number, root: HTMLElement = document.documentElement): void {
  const v = Math.min(100, Math.max(0, Math.round(n)))
  root.style.setProperty('--wx-alpha', String(v))
  if (v < 100) root.classList.add('wx-glass')
  else root.classList.remove('wx-glass')
}

export function saveAlpha (n: number): void {
  applyAlpha(n)
  try {
    localStorage.setItem(ALPHA_KEY, String(Math.min(100, Math.max(0, Math.round(n)))))
  } catch {  }
}

export function initPersonalize (): void {
  try {
    applyFx(getFx())
    applyAlpha(getAlpha())
    applyFontLevel(getFontLevel())
  } catch {  }
  void applyUserBg()
}

let bgObjectUrl = ''

export async function ensureUserBgUrl (): Promise<string> {
  if (bgObjectUrl) return bgObjectUrl
  const rec = await idbGetUserBg().catch(() => null)
  if (!rec || !rec.blob) return ''
  bgObjectUrl = URL.createObjectURL(rec.blob)
  return bgObjectUrl
}

export async function applyUserBg (): Promise<boolean> {
  const url = await ensureUserBgUrl()
  const body = document.body
  if (url) {
    body.style.setProperty('--wx-user-bg', `url("${url}")`)
    body.classList.add('wx-has-user-bg')
  } else {
    body.style.removeProperty('--wx-user-bg')
    body.classList.remove('wx-has-user-bg')
  }
  return !!url
}

export async function setUserBg (file: File): Promise<{ ok: boolean, error?: string }> {
  const okType = file.type.startsWith('image/')
  if (!okType) return { ok: false, error: t('personalize.bg.notImage') }
  if (file.size > 10 * 1024 * 1024) return { ok: false, error: t('personalize.bg.tooLarge') }
  try {
    const dataUrl = await readAsDataURL(file)
    const img = await loadImage(dataUrl)
    const out = downscale(img, 1600)
    const blob = await toBlob(out) ?? file
    if (!blob) return { ok: false, error: t('personalize.bg.processFail') }
    const ext = blob.type.includes('webp') ? 'webp' : 'png'
    await idbPutUserBg(blob, ext, blob.type || 'image/webp')

    if (bgObjectUrl) { URL.revokeObjectURL(bgObjectUrl); bgObjectUrl = '' }
    await applyUserBg()
    return { ok: true }
  } catch {
    return { ok: false, error: t('personalize.bg.processFail') }
  }
}

export async function removeUserBg (): Promise<void> {
  await idbClearUserBg().catch(() => {})
  if (bgObjectUrl) { URL.revokeObjectURL(bgObjectUrl); bgObjectUrl = '' }
  document.body.classList.remove('wx-has-user-bg')
  document.body.style.removeProperty('--wx-user-bg')
}

export const FONT_KEY = 'wx_font_level'
export const FONT_SCALES = [0.9, 1, 1.15, 1.3]

export const FONT_LABELS = ['font.s', 'font.m', 'font.l', 'font.xl']

export function getFontLevel (): number {
  try {
    const n = Number(localStorage.getItem(FONT_KEY))
    if (Number.isInteger(n) && n >= 0 && n < FONT_SCALES.length) return n
  } catch {  }
  return 1
}

export function applyFontLevel (level: number, root: HTMLElement = document.documentElement): void {
  const lv = Number.isInteger(level) && level >= 0 && level < FONT_SCALES.length ? level : 1
  root.style.fontSize = (16 * FONT_SCALES[lv]!).toFixed(1) + 'px'
}

export function saveFontLevel (level: number): void {
  applyFontLevel(level)
  try {
    localStorage.setItem(FONT_KEY, String(Math.min(FONT_SCALES.length - 1, Math.max(0, Math.round(level)))))
  } catch {  }
}

function readAsDataURL (f: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const fr = new FileReader()
    fr.onload = () => resolve(String(fr.result))
    fr.onerror = () => reject(fr.error)
    fr.readAsDataURL(f)
  })
}

function loadImage (src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('图片加载失败'))
    img.src = src
  })
}

interface CanvasWithBlob extends HTMLCanvasElement { toBlob(cb: (b: Blob | null) => void, type?: string, q?: number): void }

function downscale (img: HTMLImageElement, maxW: number): CanvasWithBlob {
  const scale = Math.min(1, maxW / img.width)
  const w = Math.max(1, Math.round(img.width * scale))
  const h = Math.max(1, Math.round(img.height * scale))
  const c = document.createElement('canvas') as CanvasWithBlob
  c.width = w
  c.height = h
  const ctx = c.getContext('2d')
  if (ctx) ctx.drawImage(img, 0, 0, w, h)
  return c
}

async function toBlob (c: HTMLCanvasElement): Promise<Blob | null> {
  return new Promise(resolve => {
    const cv = c as CanvasWithBlob
    cv.toBlob(b => resolve(b), 'image/webp', 0.82)
  })
}
