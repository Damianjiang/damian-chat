import { t } from '@/lib/i18n'
import { idbPutUserBg, idbGetUserBg, idbClearUserBg } from '@/lib/idb'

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

export interface GlassSettings {
  enabled: boolean
  alpha: number
  blur: number
}

const GLASS_KEY = 'dm_glass_settings'
export const GLASS_DEFAULTS: GlassSettings = { enabled: false, alpha: 72, blur: 14 }

function clampGlass (raw: Partial<GlassSettings> | null | undefined): GlassSettings {
  const alpha = Number(raw?.alpha)
  const blur = Number(raw?.blur)
  return {
    enabled: raw?.enabled === true,
    alpha: Number.isFinite(alpha) ? Math.min(100, Math.max(30, Math.round(alpha))) : GLASS_DEFAULTS.alpha,
    blur: Number.isFinite(blur) ? Math.min(30, Math.max(0, Math.round(blur))) : GLASS_DEFAULTS.blur,
  }
}

export function getGlassSettings (): GlassSettings {
  try {
    const raw = localStorage.getItem(GLASS_KEY)
    if (!raw) return { ...GLASS_DEFAULTS }
    return clampGlass(JSON.parse(raw) as Partial<GlassSettings>)
  } catch {
    return { ...GLASS_DEFAULTS }
  }
}

export function applyGlassSettings (cfg: GlassSettings, root: HTMLElement = document.documentElement): void {
  const c = clampGlass(cfg)
  root.classList.toggle('dm-glass', c.enabled)
  root.style.setProperty('--dm-glass-alpha', String(Math.round((c.alpha / 100) * 100) / 100))
  root.style.setProperty('--dm-glass-blur', `${c.blur}px`)
}

export function saveGlassSettings (cfg: GlassSettings): void {
  const c = clampGlass(cfg)
  applyGlassSettings(c)
  try {
    localStorage.setItem(GLASS_KEY, JSON.stringify(c))
  } catch {  }
}

let bgObjectUrl = ''
const BG_FALLBACK_KEY = 'dm_user_bg_data'

function readFallbackBg (): string {
  try {
    return localStorage.getItem(BG_FALLBACK_KEY) || ''
  } catch {
    return ''
  }
}

export async function ensureUserBgUrl (): Promise<string> {
  if (bgObjectUrl) return bgObjectUrl
  const rec = await idbGetUserBg().catch(() => null)
  if (rec && rec.blob) {
    bgObjectUrl = URL.createObjectURL(rec.blob)
    return bgObjectUrl
  }
  const fallback = readFallbackBg()
  if (fallback) {
    bgObjectUrl = fallback
    return bgObjectUrl
  }
  return ''
}

export async function applyUserBg (): Promise<boolean> {
  const url = await ensureUserBgUrl()
  const root = document.documentElement
  if (url) {
    root.style.setProperty('--dm-user-bg', `url("${url}")`)
    root.classList.add('dm-has-bg')
  } else {
    root.style.removeProperty('--dm-user-bg')
    root.classList.remove('dm-has-bg')
  }
  return !!url
}

export async function hasUserBg (): Promise<boolean> {
  const rec = await idbGetUserBg().catch(() => null)
  return !!(rec && rec.blob) || !!readFallbackBg()
}

export async function setUserBg (file: File): Promise<{ ok: boolean; error?: string }> {
  if (!file.type.startsWith('image/')) return { ok: false, error: t('personalize.bg.notImage') }
  if (file.size > 15 * 1024 * 1024) return { ok: false, error: t('personalize.bg.tooLarge') }
  try {
    const src = URL.createObjectURL(file)
    let img: HTMLImageElement
    try {
      img = await loadImage(src)
    } finally {
      URL.revokeObjectURL(src)
    }
    const out = downscale(img, 1920)
    const encoded = await toBlob(out)
    const blob = encoded ?? file
    if (!blob) return { ok: false, error: t('personalize.bg.processFail') }
    const ext = blob.type.includes('webp') ? 'webp' : blob.type.includes('jpeg') ? 'jpg' : 'img'
    let saved = false
    try {
      await idbPutUserBg(blob, ext, blob.type || 'image/jpeg')
      saved = true
      try { localStorage.removeItem(BG_FALLBACK_KEY) } catch {  }
    } catch {  }
    if (!saved) {
      // IndexedDB 不可用（部分手机隐身模式/受限 WebView）时退回 localStorage 保存压缩后的壁纸
      if (blob.size > 1200 * 1024) return { ok: false, error: t('personalize.bg.processFail') }
      const dataUrl = await blobToDataUrl(blob)
      try {
        localStorage.setItem(BG_FALLBACK_KEY, dataUrl)
        saved = true
      } catch {  }
    }
    if (!saved) return { ok: false, error: t('personalize.bg.processFail') }
    if (bgObjectUrl && bgObjectUrl.startsWith('blob:')) URL.revokeObjectURL(bgObjectUrl)
    bgObjectUrl = ''
    await applyUserBg()
    return { ok: true }
  } catch {
    return { ok: false, error: t('personalize.bg.processFail') }
  }
}

export async function removeUserBg (): Promise<void> {
  await idbClearUserBg().catch(() => {})
  try { localStorage.removeItem(BG_FALLBACK_KEY) } catch {  }
  if (bgObjectUrl && bgObjectUrl.startsWith('blob:')) URL.revokeObjectURL(bgObjectUrl)
  bgObjectUrl = ''
  const root = document.documentElement
  root.style.removeProperty('--dm-user-bg')
  root.classList.remove('dm-has-bg')
}

export function initPersonalize (): void {
  try {
    applyFontLevel(getFontLevel())
    applyGlassSettings(getGlassSettings())
  } catch {  }
  void applyUserBg().catch(() => {})
}

function blobToDataUrl (blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const fr = new FileReader()
    fr.onload = () => resolve(String(fr.result || ''))
    fr.onerror = () => reject(fr.error || new Error('read failed'))
    fr.readAsDataURL(blob)
  })
}

function loadImage (src: string): Promise<HTMLImageElement> {
  return new Promise((resolve, reject) => {
    const img = new Image()
    img.decoding = 'async'
    img.onload = () => resolve(img)
    img.onerror = () => reject(new Error('image load failed'))
    img.src = src
  })
}

interface CanvasWithBlob extends HTMLCanvasElement { toBlob(cb: (b: Blob | null) => void, type?: string, q?: number): void }

function downscale (img: HTMLImageElement, maxSide: number): HTMLCanvasElement {
  const iw = img.naturalWidth || img.width || 1
  const ih = img.naturalHeight || img.height || 1
  const scale = Math.min(1, maxSide / Math.max(iw, ih))
  const w = Math.max(1, Math.round(iw * scale))
  const h = Math.max(1, Math.round(ih * scale))
  const c = document.createElement('canvas')
  c.width = w
  c.height = h
  const ctx = c.getContext('2d')
  if (ctx) {
    ctx.imageSmoothingEnabled = true
    ctx.drawImage(img, 0, 0, w, h)
  }
  return c
}

function canvasBlob (c: HTMLCanvasElement, type: string, q: number): Promise<Blob | null> {
  return new Promise(resolve => {
    try {
      (c as CanvasWithBlob).toBlob(b => resolve(b), type, q)
    } catch {
      resolve(null)
    }
  })
}

async function toBlob (c: HTMLCanvasElement): Promise<Blob | null> {
  const webp = await canvasBlob(c, 'image/webp', 0.86)
  if (webp && webp.size > 0) return webp
  const jpeg = await canvasBlob(c, 'image/jpeg', 0.88)
  if (jpeg && jpeg.size > 0) return jpeg
  return canvasBlob(c, 'image/png', 1)
}
