import { api } from '@/lib/api'
import { idbClearMedia, idbGetMedia, idbPutMedia } from '@/lib/idb'

const blobCache = new Map<string, string>()

let cacheEpoch = 0

async function cachedMediaUrl (fileId: string): Promise<string> {
  const hot = blobCache.get(fileId)
  if (hot) {
    return hot
  }
  const rec = await idbGetMedia(fileId).catch(() => null)
  if (!rec || !rec.blob || rec.blob.size === 0) {
    return ''
  }
  const url = URL.createObjectURL(rec.blob)
  blobCache.set(fileId, url)

  evictHotIfNeeded()
  return url
}

export async function clearMediaCache (): Promise<void> {
  cacheEpoch++
  // 先 revoke 热层 objectURL，防泄漏
  for (const url of blobCache.values()) {
    try {
      URL.revokeObjectURL(url)
    } catch {  }
  }
  blobCache.clear()
  await idbClearMedia()
}

export function mediaCacheCount (): number {
  return blobCache.size
}

const pending = new Map<string, Promise<string>>()

const MAX_HOT = 2000

const MAX_PARALLEL_FETCH = 6
let activeFetch = 0
const fetchWaiters: Array<() => void> = []

function acquireFetchSlot (): Promise<void> {
  if (activeFetch < MAX_PARALLEL_FETCH) {
    activeFetch++
    return Promise.resolve()
  }
  return new Promise<void>(resolve => fetchWaiters.push(resolve)).then(() => { activeFetch++ })
}

function releaseFetchSlot (): void {
  activeFetch--
  const next = fetchWaiters.shift()
  if (next) next()
}

export async function fileUrl (id?: string | null): Promise<string> {
  if (!id) {
    return ''
  }

  const hot = blobCache.get(id)
  if (hot) {
    return hot
  }

  const local = await cachedMediaUrl(id)
  if (local) {
    return local
  }

  const inflight = pending.get(id)
  if (inflight) {
    return inflight
  }

  const myEpoch = cacheEpoch
  const task = (async () => {

    await acquireFetchSlot()
    try {

      const res = await api.get(`/files/${id}`, { responseType: 'blob', timeout: 0 })
      // 下载期间登出/清缓存（cacheEpoch 变化）→ 丢弃结果，不回写缓存（防跨账号媒体残留）
      if (myEpoch !== cacheEpoch) return ''
      const blob = res.data as Blob
      if (!blob || blob.size === 0) {
        return ''
      }
      const url = URL.createObjectURL(blob)
      blobCache.set(id, url)
      evictHotIfNeeded()
      void idbPutMedia(id, blob, undefined, blob.type).catch(() => {})
      return url
    } catch {

      return ''
    } finally {
      releaseFetchSlot()
      pending.delete(id)
    }
  })()

  pending.set(id, task)
  return task
}

export async function isFileExpired (id?: string | null): Promise<boolean> {
  if (!id) {
    return false
  }
  if (blobCache.has(id)) {
    return false
  }
  const rec = await idbGetMedia(id).catch(() => null)
  if (rec?.blob && rec.blob.size > 0) {
    return false
  }
  try {
    await api.get(`/files/${id}/ticket`, { timeout: 10_000 })
    return false
  } catch (error: any) {
    const status = error?.response?.status
    return status === 404 || status === 410
  }
}

function evictHotIfNeeded () {
  if (blobCache.size <= MAX_HOT) {
    return
  }
  const overflow = blobCache.size - MAX_HOT
  const keys = Array.from(blobCache.keys()).slice(0, overflow)
  for (const k of keys) {
    blobCache.delete(k)
  }
}

export interface DownloadProgress {
  loaded: number
  total: number | null
  percent: number | null
  speed: number | null
  done: boolean
}

const inFlight = new Map<string, { task: Promise<Blob | null>, listeners: Set<(p: DownloadProgress) => void> }>()

function cacheFileBlob (id: string, blob: Blob) {
  if (!blob || blob.size <= 0) return
  if (blobCache.has(id)) return
  const url = URL.createObjectURL(blob)
  blobCache.set(id, url)
  evictHotIfNeeded()
}

async function startDownload (id: string, onProgress?: (p: DownloadProgress) => void): Promise<Blob | null> {
  let lastLoaded = 0
  let lastTime = 0
  let total: number | null = null
  let speed: number | null = null
  const myEpoch = cacheEpoch
  try {
    const res = await api.get(`/files/${id}`, {
      responseType: 'blob',
      timeout: 0,
      onDownloadProgress: (e: any) => {
        const loaded = e.loaded ?? 0
        if (e.total != null) total = e.total
        const now = Date.now()
        if (lastTime) {
          const dt = (now - lastTime) / 1000
          if (dt > 0) {
            const inst = (loaded - lastLoaded) / dt
            speed = speed == null ? inst : speed * 0.6 + inst * 0.4
            lastLoaded = loaded
            lastTime = now
          }
        } else {
          lastTime = now
        }
        const percent = total ? Math.min(100, (loaded / total) * 100) : null
        onProgress?.({ loaded, total, percent, speed, done: false })
      },
    })
    const blob = res.data as Blob | null
    if (blob && blob.size > 0 && myEpoch === cacheEpoch) {
      cacheFileBlob(id, blob)
    }
    onProgress?.({ loaded: blob?.size ?? 0, total: total ?? blob?.size ?? 0, percent: 100, speed, done: true })
    return blob
  } catch {
    onProgress?.({ loaded: 0, total: null, percent: null, speed: null, done: true })
    return null
  }
}

export async function downloadFile (
  id: string,
  fileName?: string,
  onProgress?: (p: DownloadProgress) => void,
): Promise<void> {

  let blob: Blob | null = null
  const hotUrl = blobCache.get(id)
  if (hotUrl) {
    try {
      blob = await (await fetch(hotUrl)).blob()
    } catch { blob = null }
  }

  if (!blob) {
    const rec = await idbGetMedia(id).catch(() => null)
    blob = rec?.blob ?? null
    if (blob && blob.size > 0) cacheFileBlob(id, blob)
  }

  if (!blob) {

    const existing = inFlight.get(id)
    let task: Promise<Blob | null>
    if (existing) {
      if (onProgress) existing.listeners.add(onProgress)
      task = existing.task
    } else {
      const listeners = new Set<(p: DownloadProgress) => void>()
      if (onProgress) listeners.add(onProgress)
      const entry = { task: null as unknown as Promise<Blob | null>, listeners }
      inFlight.set(id, entry)
      entry.task = startDownload(id, (p) => {
        for (const l of entry.listeners) {
          try { l(p) } catch {  }
        }
      })

      entry.task.finally(() => inFlight.delete(id)).catch(() => {})
      task = entry.task
    }
    blob = await task
    if (!blob) throw new Error('download failed')
  } else {

    onProgress?.({ loaded: blob.size, total: blob.size, percent: 100, speed: null, done: true })
  }

  const blobUrl = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = blobUrl
  a.download = fileName || 'download'
  document.body.append(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(blobUrl), 1000)
}
