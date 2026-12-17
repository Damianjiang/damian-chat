import { t } from '@/lib/i18n'

export type PermissionKind = 'microphone' | 'camera' | 'notifications'
export type PermissionState = 'granted' | 'denied' | 'prompt' | 'unsupported' | 'insecure'
export type MediaPermissionErrorCode = 'unsupported' | 'insecure' | 'denied' | 'no-device' | 'busy' | 'constraint' | 'unknown'

export class MediaPermissionError extends Error {
  code: MediaPermissionErrorCode
  constructor (code: MediaPermissionErrorCode, cause?: unknown) {
    super(code)
    this.name = 'MediaPermissionError'
    this.code = code
    if (cause !== undefined) (this as { cause?: unknown }).cause = cause
  }
}

export function hasSecureContext (): boolean {
  if (typeof window === 'undefined') return false
  if (window.isSecureContext) return true
  const host = window.location?.hostname ?? ''
  return host === 'localhost' || host === '127.0.0.1' || host === '::1' || host === '[::1]'
}

function hasGetUserMedia (): boolean {
  return typeof navigator !== 'undefined' && typeof navigator.mediaDevices?.getUserMedia === 'function'
}

export function classifyMediaError (err: unknown): MediaPermissionErrorCode {
  const name = (err as { name?: string } | null)?.name ?? ''
  if (name === 'NotAllowedError' || name === 'PermissionDeniedError' || name === 'SecurityError') return 'denied'
  if (name === 'NotFoundError' || name === 'DevicesNotFoundError') return 'no-device'
  if (name === 'NotReadableError' || name === 'TrackStartError' || name === 'AbortError') return 'busy'
  if (name === 'OverconstrainedError' || name === 'ConstraintNotSatisfiedError') return 'constraint'
  return 'unknown'
}

export async function requestMicrophoneStream (): Promise<MediaStream> {
  if (!hasSecureContext()) throw new MediaPermissionError('insecure')
  if (!hasGetUserMedia()) throw new MediaPermissionError('unsupported')
  try {
    return await navigator.mediaDevices.getUserMedia({
      audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
      video: false,
    })
  } catch (err) {
    const code = classifyMediaError(err)
    if (code === 'constraint') {
      try {
        return await navigator.mediaDevices.getUserMedia({ audio: true, video: false })
      } catch (retryErr) {
        throw new MediaPermissionError(classifyMediaError(retryErr), retryErr)
      }
    }
    throw new MediaPermissionError(code, err)
  }
}

export async function requestCameraStream (): Promise<MediaStream> {
  if (!hasSecureContext()) throw new MediaPermissionError('insecure')
  if (!hasGetUserMedia()) throw new MediaPermissionError('unsupported')
  try {
    return await navigator.mediaDevices.getUserMedia({
      video: { facingMode: { ideal: 'environment' }, width: { ideal: 1280 } },
      audio: false,
    })
  } catch (err) {
    const code = classifyMediaError(err)
    if (code === 'constraint') {
      try {
        return await navigator.mediaDevices.getUserMedia({ video: true, audio: false })
      } catch (retryErr) {
        throw new MediaPermissionError(classifyMediaError(retryErr), retryErr)
      }
    }
    throw new MediaPermissionError(code, err)
  }
}

export async function queryPermissionState (kind: PermissionKind): Promise<PermissionState> {
  if (!hasSecureContext()) return 'insecure'
  if (kind === 'notifications') {
    if (typeof Notification === 'undefined') return 'unsupported'
    if (Notification.permission === 'granted') return 'granted'
    if (Notification.permission === 'denied') return 'denied'
    return 'prompt'
  }
  if (!hasGetUserMedia()) return 'unsupported'
  try {
    if (typeof navigator.permissions?.query === 'function') {
      const status = await navigator.permissions.query({ name: kind as PermissionName })
      if (status.state === 'granted' || status.state === 'denied' || status.state === 'prompt') {
        return status.state
      }
    }
  } catch {
    // 某些浏览器（旧 Safari / Firefox）不支持 microphone/camera 的 permissions.query，降级为 prompt
  }
  return 'prompt'
}

export async function requestNotificationPermission (): Promise<PermissionState> {
  if (!hasSecureContext()) return 'insecure'
  if (typeof Notification === 'undefined') return 'unsupported'
  if (Notification.permission === 'granted') return 'granted'
  if (Notification.permission === 'denied') return 'denied'
  return new Promise<PermissionState>(resolve => {
    let settled = false
    const done = (result?: NotificationPermission) => {
      if (settled) return
      settled = true
      const cur = result ?? Notification.permission
      resolve(cur === 'granted' ? 'granted' : cur === 'denied' ? 'denied' : 'prompt')
    }
    try {
      const ret = Notification.requestPermission(done)
      if (ret && typeof (ret as Promise<NotificationPermission>).then === 'function') {
        ;(ret as Promise<NotificationPermission>).then(r => done(r)).catch(() => done())
      }
    } catch {
      done()
    }
  })
}

export function translateMediaError (code: MediaPermissionErrorCode, kind: 'mic' | 'cam'): string {
  const key = kind === 'mic'
    ? ({
        insecure: 'input.mic.insecure',
        denied: 'input.mic.denied',
        'no-device': 'input.mic.nodevice',
        busy: 'input.mic.busy',
        unsupported: 'input.no.rec',
        constraint: 'input.mic.deny',
        unknown: 'input.mic.deny',
      } as const)[code]
    : ({
        insecure: 'scan.cam.insecure',
        denied: 'scan.cam.denied',
        'no-device': 'scan.cam.nodevice',
        busy: 'scan.cam.busy',
        unsupported: 'scan.cam.unsupported',
        constraint: 'scan.cam.fail',
        unknown: 'scan.cam.fail',
      } as const)[code]
  return t(key)
}
