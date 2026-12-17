export function randomNonceHex (): string {
  const bytes = new Uint8Array(16)
  try {
    crypto.getRandomValues(bytes)
  } catch {
    for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256)
  }
  let out = ''
  for (let i = 0; i < bytes.length; i++) out += (bytes[i] ?? 0).toString(16).padStart(2, '0')
  return out
}

const WRITE_METHODS = new Set(['post', 'put', 'patch', 'delete'])

export function replayHeaderValues (method: string): Record<string, string> {
  const m = String(method || 'get').toLowerCase()
  if (!WRITE_METHODS.has(m)) return {}
  return {
    'X-Request-Nonce': randomNonceHex(),
    'X-Request-Timestamp': String(Math.floor(Date.now() / 1000)),
  }
}

export function attachReplayHeaders (headers: Record<string, unknown>, method: string): void {
  const vals = replayHeaderValues(method)
  for (const k of Object.keys(vals)) headers[k] = vals[k]
}
