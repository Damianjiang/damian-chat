import type { Message } from '@/types'
import { hasCacheKey } from '@/lib/idb-crypto'
import {
  idbCountMedia,
  idbCountMessages,
  idbDumpMedia,
  idbDumpMessages,
  idbGetUserBg,
  idbPutUserBg,
  idbImportMedia,
  idbImportMessages,
  type BackupMediaRecord,
} from '@/lib/idb'
import { t } from '@/lib/i18n'
import { initPersonalize } from '@/lib/personalize'

const FORMAT = 'damian-chat-local-backup'
const VERSION = 1

const EXCLUDE_EXACT = new Set([
  'wx_access_token',
  'wx_refresh_token',
  'wx_last_uid',
  'wx_browser_confirmed',
  'wx_dev_mode',
  'wx_ck',
])
const EXCLUDE_PREFIX = ['wx_upload_']

function isAllowedSettingKey (k: string): boolean {
  if (!k || k.length > 256) return false
  if (EXCLUDE_EXACT.has(k)) return false
  for (const p of EXCLUDE_PREFIX) {
    if (k.startsWith(p)) return false
  }
  return true
}

export interface BackupProgress {
  percent: number
  text: string
}

export interface BackupStats {
  settings: number
  messages: number
  media: number
}

export interface BackupMediaEntry {
  fileId: string
  ext?: string
  contentType?: string
  at?: number
  data: string
}

interface BackupFile {
  format: string
  version: number
  exportedAt: string
  appVersion?: string
  settings: Record<string, string>
  messages: Message[]
  media: BackupMediaEntry[]
  background?: { data: string; contentType?: string; ext?: string } | null
}

export interface ImportResult {
  stats: BackupStats
  warning?: string
}

function collectSettings (): Record<string, string> {
  const out: Record<string, string> = {}
  try {
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i)
      if (!k || !isAllowedSettingKey(k)) continue
      const v = localStorage.getItem(k)
      if (v != null) out[k] = v
    }
  } catch {  }
  return out
}

function yieldTask (): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, 0))
}

function blobToBase64 (blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const fr = new FileReader()
    fr.onload = () => {
      const s = String(fr.result || '')
      const idx = s.indexOf(',')
      resolve(idx >= 0 ? s.slice(idx + 1) : s)
    }
    fr.onerror = () => reject(fr.error ?? new Error('read blob failed'))
    fr.readAsDataURL(blob)
  })
}

function base64ToBlob (b64: string, type: string): Blob {
  const raw = b64.includes(',') ? b64.slice(b64.indexOf(',') + 1) : b64
  const bin = atob(raw)
  const len = bin.length
  const bytes = new Uint8Array(len)
  for (let i = 0; i < len; i++) bytes[i] = bin.charCodeAt(i)
  return new Blob([bytes], { type: type || 'application/octet-stream' })
}

function makeFilename (): string {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `damian-chat-backup-${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}.json`
}

export async function getLocalBackupSummary (): Promise<BackupStats> {
  const [messages, media] = await Promise.all([
    idbCountMessages().catch(() => 0),
    idbCountMedia().catch(() => 0),
  ])
  return {
    settings: Object.keys(collectSettings()).length,
    messages,
    media,
  }
}

export async function exportLocalBackup (onProgress?: (p: BackupProgress) => void): Promise<{ blob: Blob; filename: string; stats: BackupStats; warning?: string }> {
  const report = (percent: number, text: string) => onProgress?.({ percent: Math.max(0, Math.min(100, Math.round(percent))), text })
  report(1, t('backup.stage.scan'))
  await yieldTask()

  const settings = collectSettings()
  const settingCount = Object.keys(settings).length
  const cacheReady = hasCacheKey()
  let warning = ''
  let messages: Message[] = []
  let media: BackupMediaRecord[] = []

  if (cacheReady) {
    report(4, t('backup.stage.messages', { done: 0, total: await idbCountMessages().catch(() => 0) }))
    messages = await idbDumpMessages((done, total) => {
      const p = total > 0 ? (done / total) : 1
      report(4 + p * 26, t('backup.stage.messages', { done, total }))
    })
    report(32, t('backup.stage.media', { done: 0, total: await idbCountMedia().catch(() => 0) }))
    media = await idbDumpMedia((done, total) => {
      const p = total > 0 ? (done / total) : 1
      report(32 + p * 24, t('backup.stage.media', { done, total }))
    })
  } else {
    warning = t('backup.warnNoCache')
    report(56, t('backup.stage.building'))
  }

  report(58, t('backup.stage.building'))
  await yieldTask()

  let background: { data: string; contentType?: string; ext?: string } | null = null
  try {
    const bg = await idbGetUserBg()
    if (bg && bg.blob) {
      background = {
        data: await blobToBase64(bg.blob),
        contentType: bg.contentType || bg.blob.type || 'image/webp',
        ext: bg.ext,
      }
    }
  } catch {  }

  const parts: BlobPart[] = []
  const meta = {
    format: FORMAT,
    version: VERSION,
    exportedAt: new Date().toISOString(),
    appVersion: (globalThis as unknown as { __APP_VERSION__?: string }).__APP_VERSION__ || '',
    settings,
    background,
  }
  parts.push(JSON.stringify(meta).slice(0, -1) + ',"messages":[')
  for (let i = 0; i < messages.length; i++) {
    parts.push((i > 0 ? ',' : '') + JSON.stringify(messages[i]))
    if (i % 200 === 199) {
      const p = messages.length > 0 ? i / messages.length : 1
      report(58 + p * 10, t('backup.stage.building'))
      await yieldTask()
    }
  }
  parts.push('],"media":[')
  let mediaOut = 0
  for (let i = 0; i < media.length; i++) {
    const m = media[i]!
    let data = ''
    try {
      data = await blobToBase64(m.blob)
    } catch {
      data = ''
    }
    if (data) {
      const entry: BackupMediaEntry = {
        fileId: m.fileId,
        ext: m.ext,
        contentType: m.contentType || m.blob.type || 'application/octet-stream',
        at: m.at,
        data,
      }
      parts.push((mediaOut++ > 0 ? ',' : '') + JSON.stringify(entry))
    }
    const p = media.length > 0 ? (i + 1) / media.length : 1
    report(68 + p * 28, t('backup.stage.packingMedia', { done: i + 1, total: media.length }))
    if (i % 4 === 3) await yieldTask()
  }
  parts.push(']}')
  report(100, t('backup.stage.done'))

  const blob = new Blob(parts, { type: 'application/json' })
  return {
    blob,
    filename: makeFilename(),
    stats: { settings: settingCount, messages: messages.length, media: media.length },
    warning,
  }
}

export async function importLocalBackup (file: File, onProgress?: (p: BackupProgress) => void): Promise<ImportResult> {
  const report = (percent: number, text: string) => onProgress?.({ percent: Math.max(0, Math.min(100, Math.round(percent))), text })
  report(2, t('backup.stage.parsing'))
  await yieldTask()

  let parsed: BackupFile
  try {
    const text = await file.text()
    parsed = JSON.parse(text) as BackupFile
  } catch {
    throw new Error(t('backup.err.parse'))
  }
  if (!parsed || parsed.format !== FORMAT || typeof parsed.version !== 'number' || parsed.version > VERSION) {
    throw new Error(t('backup.err.format'))
  }

  const settings = parsed.settings && typeof parsed.settings === 'object' ? parsed.settings : {}
  const messages = Array.isArray(parsed.messages) ? parsed.messages : []
  const mediaRaw = Array.isArray(parsed.media) ? parsed.media : []

  // 1) settings
  const settingEntries = Object.entries(settings).filter(([k, v]) => isAllowedSettingKey(k) && typeof v === 'string')
  let settingDone = 0
  for (const [k, v] of settingEntries) {
    try { localStorage.setItem(k, v) } catch {  }
    settingDone++
    if (settingDone % 20 === 0) {
      report(10 + (settingEntries.length > 0 ? (settingDone / settingEntries.length) * 8 : 8), t('backup.stage.settings', { done: settingDone, total: settingEntries.length }))
      await yieldTask()
    }
  }
  report(18, t('backup.stage.settings', { done: settingEntries.length, total: settingEntries.length }))

  // 背景图独立于加密缓存，HTTP 环境也可恢复
  if (parsed.background && typeof parsed.background.data === 'string' && parsed.background.data) {
    try {
      const bgType = typeof parsed.background.contentType === 'string' && parsed.background.contentType
        ? parsed.background.contentType
        : 'image/webp'
      const bgBlob = base64ToBlob(parsed.background.data, bgType)
      await idbPutUserBg(bgBlob, parsed.background.ext, bgType)
    } catch {  }
  }

  const cacheReady = hasCacheKey()
  let storedMessages = 0
  let storedMedia = 0
  let warning = ''
  if (!cacheReady) warning = t('backup.warnNoCache')

  // 2) chat cache
  if (cacheReady && messages.length > 0) {
    report(20, t('backup.stage.importingMessages', { done: 0, total: messages.length }))
    storedMessages = await idbImportMessages(messages, (done, total) => {
      const p = total > 0 ? (done / total) : 1
      report(20 + p * 40, t('backup.stage.importingMessages', { done, total }))
    })
  } else {
    storedMessages = 0
    report(60, t('backup.stage.importingMessages', { done: messages.length, total: messages.length }))
  }

  // 3) media cache + custom background
  const validMedia = mediaRaw.filter(x => x && typeof x.fileId === 'string' && x.fileId && typeof x.data === 'string' && x.data)
  if (cacheReady && validMedia.length > 0) {
    report(62, t('backup.stage.importingMedia', { done: 0, total: validMedia.length }))
    let done = 0
    const CHUNK = 4
    for (let i = 0; i < validMedia.length; i += CHUNK) {
      const slice = validMedia.slice(i, i + CHUNK)
      const items = []
      for (const m of slice) {
        try {
          const type = typeof m.contentType === 'string' && m.contentType ? m.contentType : 'application/octet-stream'
          items.push({
            fileId: m.fileId,
            blob: base64ToBlob(m.data, type),
            ext: m.ext,
            contentType: type,
            at: typeof m.at === 'number' ? m.at : Date.now(),
          })
        } catch {  }
      }
      if (items.length > 0) {
        const n = await idbImportMedia(items)
        storedMedia += n
      }
      done += slice.length
      report(62 + (validMedia.length > 0 ? (done / validMedia.length) * 36 : 36), t('backup.stage.importingMedia', { done, total: validMedia.length }))
      await yieldTask()
    }
  } else {
    report(98, t('backup.stage.importingMedia', { done: validMedia.length, total: validMedia.length }))
  }

  try { initPersonalize() } catch {  }
  report(100, t('backup.stage.done'))
  return {
    stats: { settings: settingEntries.length, messages: storedMessages, media: storedMedia },
    warning,
  }
}

export function downloadBackupBlob (blob: Blob, filename: string): void {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  a.rel = 'noopener'
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
