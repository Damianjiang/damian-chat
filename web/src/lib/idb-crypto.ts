const KEY_STORAGE = 'wx_ck'
const KEY_STORAGE_LOCAL = 'wx_ck'
const CHUNK = 8 * 1024 * 1024
const IV_LEN = 12

let memKeyBase: string | null = null
let cryptoKey: CryptoKey | null = null

export function setCacheKey (base64: string): void {
  // 同时写入 localStorage：聊天缓存（IndexedDB）本身是持久化的，密钥只存在 sessionStorage
  // 会在关闭标签/浏览器后丢失，导致 HTTPS 下重新打开页面时缓存无法解密、备份也导不出聊天记录。
  try { sessionStorage.setItem(KEY_STORAGE, base64) } catch {  }
  try { localStorage.setItem(KEY_STORAGE_LOCAL, base64) } catch {  }
  if (memKeyBase !== base64) {
    memKeyBase = base64
    cryptoKey = null
  }
}

export function clearCacheKey (): void {
  try { sessionStorage.removeItem(KEY_STORAGE) } catch {  }
  try { localStorage.removeItem(KEY_STORAGE_LOCAL) } catch {  }
  memKeyBase = null
  cryptoKey = null
}

function readStoredKey (): string | null {
  try {
    const raw = localStorage.getItem(KEY_STORAGE_LOCAL)
    if (raw) return raw
  } catch {  }
  try {
    const raw = sessionStorage.getItem(KEY_STORAGE)
    if (raw) {
      // 旧版本只存了 sessionStorage：迁移到 localStorage，下次重开浏览器仍可用
      try { localStorage.setItem(KEY_STORAGE_LOCAL, raw) } catch {  }
      return raw
    }
  } catch {  }
  return null
}

function keyBase64 (): string | null {
  if (memKeyBase) return memKeyBase
  const raw = readStoredKey()
  if (raw) memKeyBase = raw
  return raw
}

async function getKey (): Promise<CryptoKey | null> {
  const b64 = keyBase64()
  if (!b64) return null
  // 非安全上下文（如手机通过局域网 http:// 访问）下浏览器不提供 crypto.subtle：直接返回 null 走「未启用加密」分支，不让调用方反复抛 TypeError。
  if (!crypto?.subtle) return null
  if (!cryptoKey) {
    const bin = atob(b64)
    const raw = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) raw[i] = bin.charCodeAt(i)
    cryptoKey = await crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt'])
  }
  return cryptoKey
}

export function cacheCryptoAvailable (): boolean {
  return typeof crypto !== 'undefined' && !!crypto.subtle
}

function toB64 (buf: ArrayBuffer | Uint8Array): string {
  const bytes = buf instanceof Uint8Array ? buf : new Uint8Array(buf)
  let s = ''
  for (let i = 0; i < bytes.length; i++) s += String.fromCharCode(bytes[i]!)
  return btoa(s)
}

function fromB64 (b64: string): Uint8Array {
  const bin = atob(b64)
  const out = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i)
  return out
}

function chunkIv (base: Uint8Array, index: number): Uint8Array {
  const iv = new Uint8Array(16)
  iv.set(base, 0)
  new DataView(iv.buffer).setUint32(12, index)
  return iv
}

export function hasCacheKey (): boolean {
  return !!keyBase64() && cacheCryptoAvailable()
}

export async function encryptBytes (plain: ArrayBuffer): Promise<{ iv: string, data: ArrayBuffer }> {
  const key = await getKey()
  if (!key) throw new Error('cache-key-missing')
  const base = crypto.getRandomValues(new Uint8Array(IV_LEN))
  const parts: ArrayBuffer[] = []
  for (let off = 0, idx = 0; off < plain.byteLength || (off === 0 && plain.byteLength === 0); off += CHUNK, idx++) {
    const end = Math.min(plain.byteLength, off + CHUNK)
    const slice = plain.slice(off, end)
    parts.push(await crypto.subtle.encrypt({ name: 'AES-GCM', iv: chunkIv(base, idx) as BufferSource }, key, slice))
    if (end >= plain.byteLength) break
  }
  return { iv: toB64(base), data: join(parts) }
}

export async function decryptBytes (ivB64: string, data: ArrayBuffer): Promise<ArrayBuffer> {
  const key = await getKey()
  if (!key) throw new Error('cache-key-missing')
  const base = fromB64(ivB64)
  const total = data.byteLength

  const plainCap = CHUNK + 16
  const chunkCount = Math.max(1, Math.ceil(total / plainCap))
  const out = new Uint8Array(total - chunkCount * 16)
  let inOff = 0
  let outOff = 0
  for (let idx = 0; idx < chunkCount; idx++) {
    const remaining = total - inOff
    const plainLen = Math.min(CHUNK, remaining - 16)
    const slice = data.slice(inOff, inOff + plainLen + 16)
    const part = await crypto.subtle.decrypt({ name: 'AES-GCM', iv: chunkIv(base, idx) as BufferSource }, key, slice)
    out.set(new Uint8Array(part), outOff)
    outOff += part.byteLength
    inOff += plainLen + 16
  }
  return out.buffer.slice(0, outOff)
}

export async function encryptText (text: string): Promise<{ iv: string, data: ArrayBuffer }> {
  return encryptBytes(new TextEncoder().encode(text) as unknown as ArrayBuffer)
}

export async function decryptText (iv: string, data: ArrayBuffer): Promise<string> {
  const plain = await decryptBytes(iv, data)
  return new TextDecoder().decode(plain)
}

function join (parts: ArrayBuffer[]): ArrayBuffer {
  const total = parts.reduce((s, p) => s + p.byteLength, 0)
  const out = new Uint8Array(total)
  let off = 0
  for (const p of parts) {
    out.set(new Uint8Array(p), off)
    off += p.byteLength
  }
  return out.buffer
}
