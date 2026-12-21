import type { Message } from '@/types'
import { decryptBytes, decryptText, encryptBytes, encryptText, hasCacheKey } from '@/lib/idb-crypto'

const DB_NAME = 'wx_cache'
const DB_VERSION = 4
const MEDIA_MAX_COUNT = 500 // 媒体 blob 上限：超限淘汰最旧，避免无界占用磁盘
const MEDIA_MAX_BYTES = 512 * 1024 * 1024 // 媒体总量上限 512MB（视频大）

let dbPromise: Promise<IDBDatabase> | null = null

function supported (): boolean {
  return typeof indexedDB !== 'undefined'
}

function openDB (): Promise<IDBDatabase> {
  if (!supported()) {
    return Promise.reject(new Error('indexedDB 不可用'))
  }
  if (!dbPromise) {
    dbPromise = new Promise((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, DB_VERSION)
      req.onupgradeneeded = ev => {
        const db = req.result
        // v1 → v2：明文缓存整库清空（不做明文/密文双格式兼容，缓存可从服务端重建）
        const oldVersion = (ev as IDBVersionChangeEvent).oldVersion
        if (oldVersion < 2) {
          if (db.objectStoreNames.contains('messages')) db.deleteObjectStore('messages')
          if (db.objectStoreNames.contains('media')) db.deleteObjectStore('media')
        }
        if (!db.objectStoreNames.contains('messages')) {
          const m = db.createObjectStore('messages', { keyPath: 'id' })
          m.createIndex('byConv', 'conversationId', { unique: false })
        }
        if (!db.objectStoreNames.contains('media')) {
          db.createObjectStore('media', { keyPath: 'fileId' })
        }
        if (!db.objectStoreNames.contains('userbg')) {
          db.createObjectStore('userbg', { keyPath: 'id' })
        }
      }
      req.onsuccess = () => resolve(req.result)
      req.onerror = () => reject(req.error ?? new Error('IDB 打开失败'))
    })
  }
  return dbPromise
}

function tx (db: IDBDatabase, store: string, mode: IDBTransactionMode): IDBObjectStore {
  return db.transaction(store, mode).objectStore(store)
}

interface EncMessage {
  id: string
  conversationId: string
  iv: string
  data: ArrayBuffer
}

export async function idbPutMessages (conversationId: string, msgs: Message[]): Promise<void> {
  if (!supported() || !hasCacheKey()) {
    return
  }
  try {
    // 事务外逐条加密（crypto 是异步的，不能进 IDB 事务内 await）
    const enc: EncMessage[] = []
    for (const m of msgs) {
      const { iv, data } = await encryptText(JSON.stringify(m))
      enc.push({ id: m.id, conversationId, iv, data })
    }
    const db = await openDB()
    return new Promise((resolve, reject) => {
      const t = db.transaction('messages', 'readwrite')
      const store = t.objectStore('messages')
      const byConv = store.index('byConv')
      const keysReq = byConv.getAllKeys(conversationId)
      keysReq.onsuccess = () => {
        for (const k of keysReq.result) {
          store.delete(k)
        }
        // put 必须排在 delete 之后：IDB 按请求入队顺序执行，
        // 若 put 在前，onsuccess 里的 delete 会把刚写入的同 id 消息删掉，缓存整段丢失。
        for (const r of enc) {
          store.put(r)
        }
      }
      t.oncomplete = () => resolve()
      t.onerror = () => reject(t.error)
    })
  } catch {  }
}

export async function idbGetMessages (conversationId: string): Promise<Message[]> {
  if (!supported() || !hasCacheKey()) {
    return []
  }
  try {
    const db = await openDB()
    const rows = await new Promise<EncMessage[]>((resolve, reject) => {
      const store = db.transaction('messages', 'readonly').objectStore('messages')
      const byConv = store.index('byConv')
      const req = byConv.getAll(conversationId)
      req.onsuccess = () => resolve(req.result as EncMessage[])
      req.onerror = () => reject(req.error)
    })
    const out: Message[] = []
    for (const r of rows) {
      try {
        out.push(JSON.parse(await decryptText(r.iv, r.data)) as Message)
      } catch {  }
    }
    // getAll 按主键 id（随机串）排序，直接回填会让历史消息乱序；统一按时间升序
    out.sort((a, b) => (a.createdAt ?? '').localeCompare(b.createdAt ?? ''))
    return out
  } catch {
    return []
  }
}

export async function idbRemoveMessage (messageId: string): Promise<void> {
  if (!supported() || !messageId) {
    return
  }
  try {
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const t = db.transaction('messages', 'readwrite')
      t.objectStore('messages').delete(messageId)
      t.oncomplete = () => resolve()
      t.onerror = () => reject(t.error)
    })
  } catch {  }
}

export async function idbCountMessages (): Promise<number> {
  if (!supported()) {
    return 0
  }
  try {
    const db = await openDB()
    return await new Promise((resolve, reject) => {
      const store = db.transaction('messages', 'readonly').objectStore('messages')
      const req = store.count()
      req.onsuccess = () => resolve(req.result)
      req.onerror = () => reject(req.error)
    })
  } catch {
    return 0
  }
}

export async function idbClearMessages (): Promise<void> {
  if (!supported()) {
    return
  }
  try {
    const db = await openDB()
    await new Promise((resolve, reject) => {
      const t = db.transaction('messages', 'readwrite')
      t.objectStore('messages').clear()
      t.oncomplete = () => resolve(undefined)
      t.onerror = () => reject(t.error)
    })
  } catch {  }
}

export interface MediaRecord {
  fileId: string
  blob: Blob
  ext?: string
  contentType?: string
  at: number
}

interface EncMedia {
  fileId: string
  at: number
  ext?: string
  contentType?: string
  size: number
  iv: string
  data: ArrayBuffer
}

export async function idbPutMedia (fileId: string, blob: Blob, ext?: string, contentType?: string): Promise<void> {
  if (!supported() || !hasCacheKey()) {
    return
  }
  try {
    const plain = await blob.arrayBuffer()
    const { iv, data } = await encryptBytes(plain)
    const rec: EncMedia = { fileId, at: Date.now(), ext, contentType, size: blob.size, iv, data }
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const t = db.transaction('media', 'readwrite')
      const store = t.objectStore('media')
      store.put(rec)

      const countReq = store.count()
      countReq.onsuccess = async () => {
        try {
          let toRemove = 0
          let bytes = 0
          const cur: EncMedia[] = await new Promise((res, rej) => {
            const all = store.getAll()
            all.onsuccess = () => res(all.result as EncMedia[])
            all.onerror = () => rej(all.error)
          })
          // cur 是同事务 put 之后取的 getAll，已包含刚写入的记录：计数/字节都不能再 +1/+size（双计会每次插入多淘汰 1 条）
          bytes = cur.reduce((s, r) => s + (r.size ?? 0), 0)
          if (countReq.result > MEDIA_MAX_COUNT) {
            toRemove = countReq.result - MEDIA_MAX_COUNT
          }
          if (bytes > MEDIA_MAX_BYTES) {
            const sorted = cur.slice().sort((a, b) => a.at - b.at)
            for (const r of sorted) {
              if (bytes <= MEDIA_MAX_BYTES) {
                break
              }
              bytes -= r.size ?? 0
              toRemove++
            }
          }
          if (toRemove > 0) {
            const sorted = cur.slice().sort((a, b) => a.at - b.at)
            for (const r of sorted.slice(0, toRemove)) {
              store.delete(r.fileId)
            }
          }
        } catch {  }
        resolve()
      }
      t.oncomplete = () => resolve()
      t.onerror = () => reject(t.error)
    })
  } catch {  }
}

export async function idbGetMedia (fileId: string): Promise<MediaRecord | null> {
  if (!supported() || !hasCacheKey()) {
    return null
  }
  try {
    const db = await openDB()
    const rec = await new Promise<EncMedia | null>((resolve, reject) => {
      const store = db.transaction('media', 'readonly').objectStore('media')
      const req = store.get(fileId)
      req.onsuccess = () => resolve((req.result as EncMedia) ?? null)
      req.onerror = () => reject(req.error)
    })
    if (!rec) return null
    const plain = await decryptBytes(rec.iv, rec.data)
    return {
      fileId: rec.fileId,
      blob: new Blob([plain], { type: rec.contentType || 'application/octet-stream' }),
      ext: rec.ext,
      contentType: rec.contentType,
      at: rec.at,
    }
  } catch {
    return null
  }
}

export async function idbClearMedia (): Promise<void> {
  if (!supported()) {
    return
  }
  try {
    const db = await openDB()
    await new Promise((resolve, reject) => {
      const t = db.transaction('media', 'readwrite')
      t.objectStore('media').clear()
      t.oncomplete = () => resolve(undefined)
      t.onerror = () => reject(t.error)
    })
  } catch {  }
}

export async function idbEstimateBytes (): Promise<number> {
  // 注意：不能用 navigator.storage.estimate / webkitTemporaryStorage ——
  if (!supported()) return 0
  try {
    const db = await openDB()
    let bytes = 0
    await new Promise<void>((resolve, reject) => {
      const t = db.transaction(['messages', 'media'], 'readonly')
      const walk = (storeName: 'messages' | 'media', sizeOf: (v: unknown) => number) => {
        const req = t.objectStore(storeName).openCursor()
        req.onsuccess = () => {
          const c = req.result
          if (!c) return
          bytes += sizeOf(c.value)
          c.continue()
        }
      }

      walk('messages', (v: any) => (v?.data?.byteLength ?? 0) + ((v?.id?.length ?? 0) + (v?.conversationId?.length ?? 0) + (v?.iv?.length ?? 0)) * 2)
      const mediaSize = (v: any) => (v?.data?.byteLength ?? 0)
        + ((v?.fileId?.length ?? 0) + (v?.ext?.length ?? 0) + (v?.contentType?.length ?? 0) + (v?.iv?.length ?? 0)) * 2 + 8
      walk('media', mediaSize)
      t.oncomplete = () => resolve()
      t.onerror = () => reject(t.error)
      t.onabort = () => reject(t.error ?? new Error('idb transaction aborted'))
    })
    return bytes
  } catch {  }
  return 0
}

export async function idbRemoveMedia (fileId: string): Promise<void> {
  if (!supported() || !fileId) return
  try {
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const t = db.transaction('media', 'readwrite')
      t.objectStore('media').delete(fileId)
      t.oncomplete = () => resolve()
      t.onerror = () => reject(t.error)
    })
  } catch {  }
}

const USER_BG_KEY = '__user_bg__'

interface UserBgRecord {
  id: string
  blob: Blob
  ext?: string
  contentType?: string
  at: number
}

// 背景图属于用户本机偏好：使用独立明文仓库，不依赖登录态和 HTTPS WebCrypto，
// 这样 HTTP 部署也能上传、保存并在重启浏览器后继续生效。
export async function idbPutUserBg (blob: Blob, ext?: string, contentType?: string): Promise<void> {
  if (!supported()) throw new Error('indexedDB 不可用')
  const db = await openDB()
  const rec: UserBgRecord = {
    id: 'bg',
    blob,
    ext,
    contentType: contentType || blob.type || 'image/webp',
    at: Date.now(),
  }
  await new Promise<void>((resolve, reject) => {
    const t = db.transaction('userbg', 'readwrite')
    t.objectStore('userbg').put(rec)
    t.oncomplete = () => resolve()
    t.onerror = () => reject(t.error ?? new Error('背景保存失败'))
    t.onabort = () => reject(t.error ?? new Error('背景保存失败'))
  })
  // 清掉旧版本可能存在的加密媒体记录，避免重复占空间
  await idbRemoveMedia(USER_BG_KEY).catch(() => {})
}

export async function idbGetUserBg (): Promise<MediaRecord | null> {
  if (!supported()) return null
  try {
    const db = await openDB()
    const rec = await new Promise<UserBgRecord | null>((resolve, reject) => {
      const req = db.transaction('userbg', 'readonly').objectStore('userbg').get('bg')
      req.onsuccess = () => resolve((req.result as UserBgRecord) ?? null)
      req.onerror = () => reject(req.error)
    })
    if (rec && rec.blob) {
      return {
        fileId: USER_BG_KEY,
        blob: rec.blob,
        ext: rec.ext,
        contentType: rec.contentType || rec.blob.type || 'image/webp',
        at: rec.at || Date.now(),
      }
    }
  } catch {  }
  // 兼容旧版：背景曾保存在加密媒体库中
  try {
    return await idbGetMedia(USER_BG_KEY)
  } catch {
    return null
  }
}

export async function idbClearUserBg (): Promise<void> {
  if (supported()) {
    try {
      const db = await openDB()
      await new Promise<void>((resolve, reject) => {
        const t = db.transaction('userbg', 'readwrite')
        t.objectStore('userbg').delete('bg')
        t.oncomplete = () => resolve()
        t.onerror = () => reject(t.error)
      })
    } catch {  }
  }
  await idbRemoveMedia(USER_BG_KEY).catch(() => {})
}


export async function idbCountMedia (): Promise<number> {
  if (!supported()) return 0
  try {
    const db = await openDB()
    return await new Promise((resolve, reject) => {
      const req = db.transaction('media', 'readonly').objectStore('media').count()
      req.onsuccess = () => resolve(req.result)
      req.onerror = () => reject(req.error)
    })
  } catch {
    return 0
  }
}

export interface BackupMediaRecord {
  fileId: string
  blob: Blob
  ext?: string
  contentType?: string
  at: number
}

const yieldTask = () => new Promise<void>(resolve => setTimeout(resolve, 0))

export async function idbDumpMessages (onProgress?: (done: number, total: number) => void): Promise<Message[]> {
  if (!supported() || !hasCacheKey()) return []
  let rows: EncMessage[] = []
  try {
    const db = await openDB()
    rows = await new Promise<EncMessage[]>((resolve, reject) => {
      const req = db.transaction('messages', 'readonly').objectStore('messages').getAll()
      req.onsuccess = () => resolve(req.result as EncMessage[])
      req.onerror = () => reject(req.error)
    })
  } catch {
    return []
  }
  const total = rows.length
  const out: Message[] = []
  const CHUNK = 12
  for (let i = 0; i < total; i += CHUNK) {
    const chunk = rows.slice(i, i + CHUNK)
    const decoded = await Promise.all(chunk.map(async r => {
      try {
        const raw = await decryptText(r.iv, r.data)
        const m = JSON.parse(raw) as Message
        if (!m || !m.id || !m.conversationId) return null
        if (m.pending || m.failed) return null
        return m
      } catch {
        return null
      }
    }))
    for (const m of decoded) if (m) out.push(m)
    onProgress?.(Math.min(total, i + chunk.length), total)
    await yieldTask()
  }
  return out
}

export async function idbDumpMedia (onProgress?: (done: number, total: number) => void): Promise<BackupMediaRecord[]> {
  if (!supported() || !hasCacheKey()) return []
  let rows: EncMedia[] = []
  try {
    const db = await openDB()
    rows = await new Promise<EncMedia[]>((resolve, reject) => {
      const req = db.transaction('media', 'readonly').objectStore('media').getAll()
      req.onsuccess = () => resolve(req.result as EncMedia[])
      req.onerror = () => reject(req.error)
    })
  } catch {
    return []
  }
  const total = rows.length
  const out: BackupMediaRecord[] = []
  const CHUNK = 4
  for (let i = 0; i < total; i += CHUNK) {
    const chunk = rows.slice(i, i + CHUNK)
    const decoded = await Promise.all(chunk.map(async r => {
      try {
        const plain = await decryptBytes(r.iv, r.data)
        return {
          fileId: r.fileId,
          blob: new Blob([plain], { type: r.contentType || 'application/octet-stream' }),
          ext: r.ext,
          contentType: r.contentType,
          at: r.at || Date.now(),
        } as BackupMediaRecord
      } catch {
        return null
      }
    }))
    for (const m of decoded) if (m) out.push(m)
    onProgress?.(Math.min(total, i + chunk.length), total)
    await yieldTask()
  }
  return out
}

export async function idbImportMessages (msgs: Message[], onProgress?: (done: number, total: number) => void): Promise<number> {
  if (!supported() || !hasCacheKey() || msgs.length === 0) return 0
  const valid = msgs.filter(m => m && typeof m.id === 'string' && m.id && typeof m.conversationId === 'string' && m.conversationId)
  if (valid.length === 0) return 0
  const total = valid.length
  const enc: EncMessage[] = []
  const CHUNK = 12
  for (let i = 0; i < total; i += CHUNK) {
    const chunk = valid.slice(i, i + CHUNK)
    const items = await Promise.all(chunk.map(async m => {
      try {
        const clean: Message = { ...m }
        delete clean.pending
        delete clean.failed
        delete clean.localKey
        const { iv, data } = await encryptText(JSON.stringify(clean))
        return { id: clean.id, conversationId: clean.conversationId, iv, data } as EncMessage
      } catch {
        return null
      }
    }))
    for (const it of items) if (it) enc.push(it)
    onProgress?.(Math.min(total, i + chunk.length), total)
    await yieldTask()
  }
  if (enc.length === 0) return 0
  try {
    const db = await openDB()
    await new Promise<void>((resolve, reject) => {
      const t = db.transaction('messages', 'readwrite')
      const store = t.objectStore('messages')
      for (const r of enc) store.put(r)
      t.oncomplete = () => resolve()
      t.onerror = () => reject(t.error)
      t.onabort = () => reject(t.error)
    })
    return enc.length
  } catch {
    return 0
  }
}

export interface ImportMediaItem {
  fileId: string
  blob: Blob
  ext?: string
  contentType?: string
  at?: number
}

export async function idbImportMedia (items: ImportMediaItem[], onProgress?: (done: number, total: number) => void): Promise<number> {
  if (!supported() || !hasCacheKey() || items.length === 0) return 0
  const valid = items.filter(x => x && x.fileId && x.blob)
  if (valid.length === 0) return 0
  const total = valid.length
  const db = await openDB()
  let stored = 0
  const CHUNK = 4
  for (let i = 0; i < total; i += CHUNK) {
    const chunk = valid.slice(i, i + CHUNK)
    const recs: EncMedia[] = []
    for (const item of await Promise.all(chunk.map(async item => {
      try {
        const plain = await item.blob.arrayBuffer()
        const { iv, data } = await encryptBytes(plain)
        const rec: EncMedia = {
          fileId: item.fileId,
          at: item.at || Date.now(),
          ext: item.ext,
          contentType: item.contentType || item.blob.type || 'application/octet-stream',
          size: item.blob.size,
          iv,
          data,
        }
        return rec
      } catch {
        return null
      }
    }))) {
      if (item) recs.push(item)
    }
    if (recs.length > 0) {
      try {
        await new Promise<void>((resolve, reject) => {
          const t = db.transaction('media', 'readwrite')
          const store = t.objectStore('media')
          for (const r of recs) store.put(r)
          t.oncomplete = () => resolve()
          t.onerror = () => reject(t.error)
          t.onabort = () => reject(t.error)
        })
        stored += recs.length
      } catch {  }
    }
    onProgress?.(Math.min(total, i + chunk.length), total)
    await yieldTask()
  }
  return stored
}
