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
const VERSION = 2
// 加密备份文件：第一行魔数 + 第二行 JSON 头（PBKDF2 参数/盐/IV/明文长度），之后为按块 AES-GCM 密文
const MAGIC = 'DAMIAN-CHAT-BACKUP/2'
const KDF_ITERATIONS = 310_000
const CHUNK_SIZE = 4 * 1024 * 1024
const SALT_LEN = 16
const IV_PREFIX_LEN = 8
const GCM_TAG_LEN = 16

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

interface BackupHeader {
  v: number
  kdf: string
  iter: number
  cipher: string
  salt: string
  iv: string
  chunk: number
  size: number
  createdAt?: string
  appVersion?: string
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

function bytesToBase64 (bytes: Uint8Array): string {
  let out = ''
  const STEP = 0x4000
  for (let i = 0; i < bytes.length; i += STEP) {
    out += String.fromCharCode(...bytes.subarray(i, i + STEP))
  }
  return btoa(out)
}

function base64ToBytes (b64: string): Uint8Array {
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

function subtleAvailable (): boolean {
  return typeof crypto !== 'undefined' && !!crypto.subtle
}

function randomBytes (len: number): Uint8Array {
  const out = new Uint8Array(len)
  crypto.getRandomValues(out)
  return out
}

function chunkIv (prefix: Uint8Array, index: number): Uint8Array {
  const iv = new Uint8Array(12)
  iv.set(prefix.subarray(0, 8), 0)
  new DataView(iv.buffer).setUint32(8, index, false)
  return iv
}

async function deriveBackupKey (password: string, salt: Uint8Array, iterations: number): Promise<CryptoKey> {
  const subtle = crypto.subtle
  const base = await subtle.importKey(
    'raw',
    new TextEncoder().encode(password) as unknown as BufferSource,
    'PBKDF2',
    false,
    ['deriveKey'],
  )
  return subtle.deriveKey(
    { name: 'PBKDF2', salt: salt as unknown as BufferSource, iterations, hash: 'SHA-256' },
    base,
    { name: 'AES-GCM', length: 256 },
    false,
    ['encrypt', 'decrypt'],
  )
}

function makeFilename (): string {
  const d = new Date()
  const p = (n: number) => String(n).padStart(2, '0')
  return `damian-chat-backup-${d.getFullYear()}${p(d.getMonth() + 1)}${p(d.getDate())}-${p(d.getHours())}${p(d.getMinutes())}${p(d.getSeconds())}.dmbackup`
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

// 判断是否为新版加密备份（旧版明文 JSON 备份仍支持导入）
export async function isEncryptedBackupFile (file: File): Promise<boolean> {
  try {
    const head = await file.slice(0, MAGIC.length + 1).text()
    return head === MAGIC + '\n'
  } catch {
    return false
  }
}

export async function exportLocalBackup (
  password: string,
  onProgress?: (p: BackupProgress) => void,
): Promise<{ blob: Blob; filename: string; stats: BackupStats; warning?: string }> {
  const report = (percent: number, text: string) => onProgress?.({ percent: Math.max(0, Math.min(100, Math.round(percent))), text })
  if (!password) throw new Error(t('backup.err.passwordRequired'))
  if (!subtleAvailable()) throw new Error(t('backup.err.noCrypto'))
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
      report(4 + p * 18, t('backup.stage.messages', { done, total }))
    })
    report(22, t('backup.stage.media', { done: 0, total: await idbCountMedia().catch(() => 0) }))
    media = await idbDumpMedia((done, total) => {
      const p = total > 0 ? (done / total) : 1
      report(22 + p * 18, t('backup.stage.media', { done, total }))
    })
  } else {
    warning = t('backup.warnNoCache')
    report(40, t('backup.stage.building'))
  }

  report(40, t('backup.stage.building'))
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

  const appVersion = (globalThis as unknown as { __APP_VERSION__?: string }).__APP_VERSION__ || ''
  const parts: BlobPart[] = []
  const meta = {
    format: FORMAT,
    version: VERSION,
    exportedAt: new Date().toISOString(),
    appVersion,
    settings,
    background,
  }
  parts.push(JSON.stringify(meta).slice(0, -1) + ',"messages":[')
  for (let i = 0; i < messages.length; i++) {
    parts.push((i > 0 ? ',' : '') + JSON.stringify(messages[i]))
    if (i % 200 === 199) {
      const p = messages.length > 0 ? i / messages.length : 1
      report(40 + p * 4, t('backup.stage.building'))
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
    report(44 + p * 24, t('backup.stage.packingMedia', { done: i + 1, total: media.length }))
    if (i % 4 === 3) await yieldTask()
  }
  parts.push(']}')
  const plainBlob = new Blob(parts, { type: 'application/json' })
  parts.length = 0

  // 使用账号密码派生密钥（PBKDF2-SHA256）后按 4MB 分块 AES-GCM 加密
  const salt = randomBytes(SALT_LEN)
  const ivPrefix = randomBytes(IV_PREFIX_LEN)
  const key = await deriveBackupKey(password, salt, KDF_ITERATIONS)
  const chunkCount = Math.max(1, Math.ceil(plainBlob.size / CHUNK_SIZE))
  const header: BackupHeader = {
    v: 2,
    kdf: 'PBKDF2-SHA256',
    iter: KDF_ITERATIONS,
    cipher: 'AES-GCM',
    salt: bytesToBase64(salt),
    iv: bytesToBase64(ivPrefix),
    chunk: CHUNK_SIZE,
    size: plainBlob.size,
    createdAt: new Date().toISOString(),
    appVersion,
  }
  const out: BlobPart[] = [new TextEncoder().encode(MAGIC + '\n' + JSON.stringify(header) + '\n')]
  try {
    for (let i = 0; i < chunkCount; i++) {
      const start = i * CHUNK_SIZE
      const end = Math.min(plainBlob.size, start + CHUNK_SIZE)
      const plain = await plainBlob.slice(start, end).arrayBuffer()
      const cipher = await crypto.subtle.encrypt(
        { name: 'AES-GCM', iv: chunkIv(ivPrefix, i) as unknown as BufferSource },
        key,
        plain,
      )
      out.push(cipher)
      report(68 + ((i + 1) / chunkCount) * 31, t('backup.stage.encrypting', { done: i + 1, total: chunkCount }))
      await yieldTask()
    }
  } catch {
    throw new Error(t('backup.err.encryptFail'))
  }
  report(100, t('backup.stage.done'))

  const blob = new Blob(out, { type: 'application/octet-stream' })
  return {
    blob,
    filename: makeFilename(),
    stats: { settings: settingCount, messages: messages.length, media: mediaOut },
    warning,
  }
}

async function readEncryptedHeader (file: File): Promise<{ header: BackupHeader; dataOffset: number }> {
  const probeLen = Math.min(file.size, 64 * 1024)
  const buf = new Uint8Array(await file.slice(0, probeLen).arrayBuffer())
  let first = -1
  let second = -1
  for (let i = 0; i < buf.length; i++) {
    if (buf[i] !== 10) continue
    if (first < 0) first = i
    else {
      second = i
      break
    }
  }
  if (first < 0 || second < 0) throw new Error(t('backup.err.format'))
  const dec = new TextDecoder()
  if (dec.decode(buf.subarray(0, first)) !== MAGIC) throw new Error(t('backup.err.format'))
  let header: BackupHeader
  try {
    header = JSON.parse(dec.decode(buf.subarray(first + 1, second))) as BackupHeader
  } catch {
    throw new Error(t('backup.err.format'))
  }
  if (!header || header.v !== 2 || header.kdf !== 'PBKDF2-SHA256' || header.cipher !== 'AES-GCM') {
    throw new Error(t('backup.err.format'))
  }
  const iter = Number(header.iter)
  const chunk = Number(header.chunk)
  const size = Number(header.size)
  if (!Number.isInteger(iter) || iter < 10_000 || iter > 5_000_000) throw new Error(t('backup.err.format'))
  if (!Number.isInteger(chunk) || chunk < 64 * 1024 || chunk > 16 * 1024 * 1024) throw new Error(t('backup.err.format'))
  if (!Number.isFinite(size) || size < 0 || size > 8 * 1024 * 1024 * 1024) throw new Error(t('backup.err.format'))
  header.iter = iter
  header.chunk = chunk
  header.size = size
  return { header, dataOffset: second + 1 }
}

async function decryptBackupFile (
  file: File,
  password: string,
  report: (percent: number, text: string) => void,
): Promise<BackupFile> {
  if (!subtleAvailable()) throw new Error(t('backup.err.noCrypto'))
  const { header, dataOffset } = await readEncryptedHeader(file)
  let salt: Uint8Array
  let ivPrefix: Uint8Array
  try {
    salt = base64ToBytes(header.salt)
    ivPrefix = base64ToBytes(header.iv)
  } catch {
    throw new Error(t('backup.err.format'))
  }
  if (salt.length < 8 || ivPrefix.length < 8) throw new Error(t('backup.err.format'))
  const key = await deriveBackupKey(password, salt, header.iter)
  const chunkSize = header.chunk
  const size = header.size
  const chunkCount = Math.max(1, Math.ceil(size / chunkSize))
  const expectedBytes = size + chunkCount * GCM_TAG_LEN
  if (file.size - dataOffset !== expectedBytes) throw new Error(t('backup.err.format'))
  const parts: ArrayBuffer[] = []
  let pos = dataOffset
  let remaining = size
  for (let i = 0; i < chunkCount; i++) {
    const plainLen = Math.min(chunkSize, remaining)
    const ctLen = plainLen + GCM_TAG_LEN
    const ct = await file.slice(pos, pos + ctLen).arrayBuffer()
    pos += ctLen
    remaining -= plainLen
    let plain: ArrayBuffer
    try {
      plain = await crypto.subtle.decrypt(
        { name: 'AES-GCM', iv: chunkIv(ivPrefix, i) as unknown as BufferSource },
        key,
        ct,
      )
    } catch {
      // AES-GCM 认证失败：密码错误或文件被篡改/损坏
      throw new Error(t('backup.err.decrypt'))
    }
    parts.push(plain)
    report(2 + ((i + 1) / chunkCount) * 6, t('backup.stage.decrypting', { done: i + 1, total: chunkCount }))
    if (i % 2 === 1) await yieldTask()
  }
  try {
    const text = await new Blob(parts).text()
    return JSON.parse(text) as BackupFile
  } catch {
    throw new Error(t('backup.err.format'))
  }
}

export async function importLocalBackup (
  file: File,
  password: string | null,
  onProgress?: (p: BackupProgress) => void,
): Promise<ImportResult> {
  const report = (percent: number, text: string) => onProgress?.({ percent: Math.max(0, Math.min(100, Math.round(percent))), text })
  report(2, t('backup.stage.parsing'))
  await yieldTask()

  let parsed: BackupFile
  if (await isEncryptedBackupFile(file)) {
    if (!password) throw new Error(t('backup.err.passwordRequired'))
    parsed = await decryptBackupFile(file, password, report)
  } else {
    try {
      const text = await file.text()
      parsed = JSON.parse(text) as BackupFile
    } catch {
      throw new Error(t('backup.err.parse'))
    }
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
