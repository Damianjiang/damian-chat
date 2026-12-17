import type { Message } from '@/types'
import { decryptBytes, decryptText, encryptBytes, encryptText, hasCacheKey } from '@/lib/idb-crypto'

const DB_NAME = 'wx_cache'
const DB_VERSION = 2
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
      }
      for (const r of enc) {
        store.put(r)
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

export async function idbPutUserBg (blob: Blob, ext?: string, contentType?: string): Promise<void> {
  await idbPutMedia(USER_BG_KEY, blob, ext, contentType)
}

export async function idbGetUserBg (): Promise<MediaRecord | null> {
  return idbGetMedia(USER_BG_KEY)
}

export async function idbClearUserBg (): Promise<void> {
  await idbRemoveMedia(USER_BG_KEY)
}
