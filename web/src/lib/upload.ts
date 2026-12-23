import { api } from '@/lib/api'
import { t } from '@/lib/i18n'
import { notifyDialog } from '@/lib/confirm'
import { ensurePolicy, precheckUpload } from '@/lib/policy'

export interface UploadProgress {
  loaded: number
  total: number
  percent: number
}

export interface UploadResult {
  id: string
  url: string
  kind?: string
  ext?: string
  size?: number
  deduplicated?: boolean
  note?: string
}

export interface UploadOptions {
  kind?: string
  // 文件用途：chat（默认，聊天/资料/头像）/ moment（朋友圈图片），决定服务端落盘目录与清理策略
  scope?: 'chat' | 'moment'
  fileName?: string
  onProgress?: (p: UploadProgress) => void
  signal?: AbortSignal
}

const SINGLE_LIMIT = 4 * 1024 * 1024

const CHUNK_CONCURRENCY = 3

const CHUNK_MAX_RETRY = 2

const RETRY_BACKOFF = [500, 1500]

const LONG_TIMEOUT = 120_000

interface InitResponse {
  uploadId: string
  chunkSize: number
  totalChunks: number
  uploaded: number[]
  name: string
  size: number
}

interface StatusResponse {
  uploadId: string
  chunkSize: number
  totalChunks: number
  size: number
  name: string
  kind?: string
  scope?: string
  uploaded: number[]
}

interface CompleteErrorBody {
  error?: string
  missing?: number[]
}

function readErrorBody (error: unknown): CompleteErrorBody | undefined {
  const e = error as { response?: { data?: CompleteErrorBody } } | null
  return e?.response?.data
}

function errorMessage (error: unknown): string {
  const body = readErrorBody(error)
  const e = error as { message?: string } | null
  return body?.error || e?.message || t('upload.fail')
}

function sleep (ms: number): Promise<void> {
  return new Promise(resolve => setTimeout(resolve, ms))
}

function resolveFileName (file: File | Blob, opts: UploadOptions): string {
  return opts.fileName ?? (file as File).name ?? 'file'
}

function cacheKey (fileName: string, size: number, lastModified: number, scope?: string): string {
  return `wx_upload_${scope ?? 'chat'}_${fileName}_${size}_${lastModified ?? 0}`
}

export function isChunkedUpload (file: File | Blob): boolean {
  return file.size > SINGLE_LIMIT
}

async function uploadSingle (file: File | Blob, opts: UploadOptions): Promise<UploadResult> {
  const form = new FormData()
  if (opts.kind) form.append('kind', opts.kind)
  if (opts.scope) form.append('scope', opts.scope)
  form.append('file', file, resolveFileName(file, opts))
  const res = await api.post('/files/upload', form, {
    params: {
      ...(opts.kind ? { kind: opts.kind } : {}),
      ...(opts.scope ? { scope: opts.scope } : {}),
    },
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: LONG_TIMEOUT,
    signal: opts.signal,
    onUploadProgress: e => {
      if (!opts.onProgress) return
      const total = e.total ?? file.size
      opts.onProgress({
        loaded: e.loaded,
        total,
        percent: total > 0 ? Math.min(100, Math.round((e.loaded * 100) / total)) : 0,
      })
    },
  })
  return res.data as UploadResult
}

async function uploadChunked (file: File | Blob, opts: UploadOptions): Promise<UploadResult> {
  const size = file.size
  const name = resolveFileName(file, opts)
  const lastModified = (file as File).lastModified ?? 0
  const key = cacheKey(name, size, lastModified, opts.scope)

  let uploadId = localStorage.getItem(key) ?? ''
  let chunkSize = 0
  let totalChunks = 0
  const uploaded = new Set<number>()

  // a) 复用本地缓存的上传会话：拉 status 校验仍有效则续传，失效则重新 init
  if (uploadId) {
    try {
      const res = await api.get<StatusResponse>('/files/upload/status', {
        params: { uploadId },
        timeout: LONG_TIMEOUT,
        signal: opts.signal,
      })
      const st = res.data
      const valid = st && st.uploadId && Array.isArray(st.uploaded) && st.totalChunks > 0
        && (!st.size || st.size === size)
        && (st.scope ?? 'chat') === (opts.scope ?? 'chat')
      if (valid) {
        uploadId = st.uploadId
        chunkSize = st.chunkSize
        totalChunks = st.totalChunks
        for (const i of st.uploaded) uploaded.add(i)
      } else {
        uploadId = ''
      }
    } catch {

      uploadId = ''
    }
  }

  if (!uploadId) {
    const initRes = await api.post<InitResponse>('/files/upload/init', {
      fileName: name,
      size,
      ...(opts.kind ? { kind: opts.kind } : {}),
      ...(opts.scope ? { scope: opts.scope } : {}),
    }, { timeout: LONG_TIMEOUT, signal: opts.signal })
    const init = initRes.data
    uploadId = init.uploadId
    chunkSize = init.chunkSize
    totalChunks = init.totalChunks
    for (const i of init.uploaded) uploaded.add(i)
    localStorage.setItem(key, uploadId)
  }

  try {

    let loaded = 0
    for (const i of uploaded) {
      loaded += Math.max(0, Math.min(size, (i + 1) * chunkSize) - i * chunkSize)
    }
    const report = () => {
      opts.onProgress?.({
        loaded,
        total: size,
        percent: size > 0 ? Math.min(100, Math.round((loaded * 100) / size)) : 0,
      })
    }
    report()

    const sendChunk = async (index: number): Promise<void> => {
      if (opts.signal?.aborted) {
        throw opts.signal.reason ?? new DOMException(t('upload.cancelled'), 'AbortError')
      }
      const start = index * chunkSize
      const end = Math.min(size, (index + 1) * chunkSize)
      const blob = file.slice(start, end)
      let lastError: unknown
      for (let attempt = 0; attempt <= CHUNK_MAX_RETRY; attempt++) {
        try {
          const res = await api.put('/files/upload/chunk', blob, {
            params: { uploadId, index },
            headers: { 'Content-Type': 'application/octet-stream' },
            timeout: LONG_TIMEOUT,
            signal: opts.signal,
          })
          const body = res.data as { uploaded?: number[] } | null
          if (body && Array.isArray(body.uploaded)) {
            for (const n of body.uploaded) uploaded.add(n)
          }
          loaded += end - start
          report()
          return
        } catch (err) {
          lastError = err
          if (opts.signal?.aborted) throw err
          if (attempt < CHUNK_MAX_RETRY) {
            await sleep(RETRY_BACKOFF[attempt] ?? 1500)
          }
        }
      }
      throw lastError
    }

    const runWithPool = async (indexes: number[]): Promise<void> => {
      const queue = [...indexes]
      const workers = Array.from(
        { length: Math.min(CHUNK_CONCURRENCY, queue.length) },
        async () => {
          for (;;) {
            const index = queue.shift()
            if (index === undefined) break
            await sendChunk(index)
          }
        },
      )
      await Promise.all(workers)
    }

    const pending: number[] = []
    for (let i = 0; i < totalChunks; i++) {
      if (!uploaded.has(i)) pending.push(i)
    }
    await runWithPool(pending)

    const completeOnce = async (): Promise<UploadResult> => {
      const res = await api.post('/files/upload/complete', { uploadId }, {
        timeout: LONG_TIMEOUT,
        signal: opts.signal,
      })
      return res.data as UploadResult
    }

    let result: UploadResult
    try {
      result = await completeOnce()
    } catch (firstErr) {
      if (opts.signal?.aborted) throw firstErr
      const body = readErrorBody(firstErr)
      const missing = (body?.missing ?? []).filter(
        i => Number.isInteger(i) && i >= 0 && i < totalChunks,
      )
      if (missing.length === 0) throw firstErr
      await runWithPool(missing)
      result = await completeOnce()
    }

    localStorage.removeItem(key)
    return result
  } catch (error) {

    if (!opts.signal?.aborted) {
      await api.delete(`/files/upload/${uploadId}`, { timeout: LONG_TIMEOUT }).catch(() => {})
      localStorage.removeItem(key)
    }
    throw error instanceof Error ? error : new Error(errorMessage(error))
  }
}

export async function uploadSmart (
  file: File | Blob,
  opts: UploadOptions = {},
): Promise<UploadResult> {
  await ensurePolicy()
  const reject = precheckUpload(file, opts)
  if (reject) {
    notifyDialog(reject, t('upload.reject.title'))
    throw new Error(reject)
  }
  if (isChunkedUpload(file)) {
    return uploadChunked(file, opts)
  }
  return uploadSingle(file, opts)
}
