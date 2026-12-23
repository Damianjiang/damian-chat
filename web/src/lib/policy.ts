import { ref } from 'vue'

import { api } from '@/lib/api'
import { t } from '@/lib/i18n'

export interface FeatureFlags {
  enableRegistration: boolean
  enableMoments: boolean
  enableFileTransfer: boolean
  enableVoice: boolean
  enableGroups: boolean
  enableFriendAdd: boolean
  enableFavorites: boolean
  enableProfileEdit: boolean
}

export interface UploadLimits {
  maxFileBytes: number
  maxAvatarBytes: number
  maxVoiceBytes: number
  maxImageBytes: number
}

const defaultFeatures: FeatureFlags = {
  enableRegistration: true,
  enableMoments: true,
  enableFileTransfer: true,
  enableVoice: true,
  enableGroups: true,
  enableFriendAdd: true,
  enableFavorites: true,
  enableProfileEdit: true,
}

const defaultLimits: UploadLimits = {
  maxFileBytes: 1024 * 1024 * 1024,
  maxAvatarBytes: 10 * 1024 * 1024,
  maxVoiceBytes: 10 * 1024 * 1024,
  maxImageBytes: 1024 * 1024 * 1024,
}

export const features = ref<FeatureFlags>({ ...defaultFeatures })
export const uploadLimits = ref<UploadLimits>({ ...defaultLimits })

let loaded = false
let inflight: Promise<void> | null = null

function positiveNumber (v: unknown, fallback: number): number {
  const n = Number(v)
  return Number.isFinite(n) && n > 0 ? n : fallback
}

export function applyPolicy (data: any): void {
  if (!data || typeof data !== 'object') return
  if (data.features && typeof data.features === 'object') {
    const next = { ...defaultFeatures }
    for (const key of Object.keys(defaultFeatures) as (keyof FeatureFlags)[]) {
      if (typeof data.features[key] === 'boolean') next[key] = data.features[key]
    }
    features.value = next
  }
  uploadLimits.value = {
    maxFileBytes: positiveNumber(data.maxFileBytes, defaultLimits.maxFileBytes),
    maxAvatarBytes: positiveNumber(data.maxAvatarBytes, defaultLimits.maxAvatarBytes),
    maxVoiceBytes: positiveNumber(data.maxVoiceBytes, defaultLimits.maxVoiceBytes),
    maxImageBytes: positiveNumber(data.maxImageBytes, defaultLimits.maxImageBytes),
  }
  loaded = true
}

export async function ensurePolicy (): Promise<void> {
  if (loaded) return
  if (inflight) return inflight
  inflight = api.get('/auth/policy', { timeout: 5000 })
    .then(res => applyPolicy(res.data))
    .catch(() => {})
    .finally(() => { inflight = null })
  return inflight
}

export function capForKind (kind?: string): number {
  const l = uploadLimits.value
  switch (kind) {
    case 'avatar':
      return Math.min(l.maxFileBytes, l.maxAvatarBytes)
    case 'voice':
      return Math.min(l.maxFileBytes, l.maxVoiceBytes)
    case 'image':
      return Math.min(l.maxFileBytes, l.maxImageBytes)
    default:
      return l.maxFileBytes
  }
}

export function formatCap (bytes: number): string {
  if (bytes >= 1024 * 1024 * 1024) {
    return `${Math.round(bytes / 1024 / 1024 / 1024 * 10) / 10}GB`
  }
  return `${Math.round(bytes / 1024 / 1024)}MB`
}

export function precheckUpload (file: File | Blob, opts: { kind?: string, scope?: string } = {}): string {
  const f = features.value
  if (!f.enableFileTransfer) return t('upload.blocked.files')
  if (opts.scope === 'moment' && !f.enableMoments) return t('upload.blocked.moments')
  if (opts.kind === 'voice' && !f.enableVoice) return t('upload.blocked.voice')
  if (!file || file.size <= 0) return t('upload.empty')
  if (file.size > capForKind(opts.kind)) {
    return t('upload.tooBig', { n: formatCap(capForKind(opts.kind)) })
  }
  return ''
}
