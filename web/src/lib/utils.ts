import { t } from '@/lib/i18n'
import { localizeSystemMessage } from '@/lib/systemMsg'
import { useLanguageStore } from '@/stores/language'

export function formatFileSize (bytes?: number | null): string {
  if (!bytes) {
    return ''
  }
  if (bytes < 1024) {
    return `${bytes}B`
  }
  if (bytes < 1024 * 1024) {
    return `${(bytes / 1024).toFixed(1)}KB`
  }
  if (bytes < 1024 * 1024 * 1024) {
    return `${(bytes / 1024 / 1024).toFixed(1)}MB`
  }
  return `${(bytes / 1024 / 1024 / 1024).toFixed(1)}GB`
}

const timeLabelCache = new Map<string, string>()
let timeLabelDay = -1

export function timeLabel (iso: string): string {
  const d = new Date(iso)
  const now = new Date()
  const lang = useLanguageStore().lang
  if (now.getDate() !== timeLabelDay) {
    timeLabelDay = now.getDate()
    timeLabelCache.clear()
  }
  const cacheKey = `${lang}|${iso}`
  const hit = timeLabelCache.get(cacheKey)
  if (hit !== undefined) {
    return hit
  }
  const startToday = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const startYesterday = new Date(startToday.getTime() - 86_400_000)
  const hm = `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  let label: string
  if (d >= startToday) {
    label = hm
  } else if (d >= startYesterday) {
    label = `${t('msg.time.yesterday')} ${hm}`
  } else if (d.getFullYear() === now.getFullYear()) {
    label = `${t('time.monthDay', { m: d.getMonth() + 1, d: d.getDate() })} ${hm}`
  } else {
    label = t('time.yearMonthDay', { y: d.getFullYear(), m: d.getMonth() + 1, d: d.getDate() })
  }
  if (timeLabelCache.size < 4096) {
    timeLabelCache.set(cacheKey, label)
  }
  return label
}

export function sessionTimeLabel (iso?: string): string {
  if (!iso) {
    return ''
  }
  const d = new Date(iso)
  const now = new Date()
  if (d.toDateString() === now.toDateString()) {
    return `${String(d.getHours()).padStart(2, '0')}:${String(d.getMinutes()).padStart(2, '0')}`
  }
  const yest = new Date(now.getTime() - 86_400_000)
  if (d.toDateString() === yest.toDateString()) {
    return t('msg.time.yesterday')
  }
  return t('time.monthDay', { m: d.getMonth() + 1, d: d.getDate() })
}

export const AVATAR_COLORS = [
  '#5B8FF9', '#61DDAA', '#65789B', '#F6BD16', '#7262FD',
  '#78D3F8', '#9661BC', '#F6903D', '#008685', '#E86452',
]

export function avatarColor (nameOrId: string): string {
  const s = (nameOrId || '').trim() || '?'
  let hash = 0
  for (const c of s) {
    hash = Math.trunc(hash * 31 + (c.codePointAt(0) ?? 0))
  }
  return AVATAR_COLORS[Math.abs(hash) % AVATAR_COLORS.length] ?? '#5B8FF9'
}

export function avatarInitial (nickname?: string | null): string {
  const s = (nickname ?? '').trim()
  if (!s) {
    return '?'
  }
  const first = [...s][0] ?? '?'
  return /[a-z]/i.test(first) ? first.toUpperCase() : first
}

export function avatarGradient (nickname?: string | null): string {
  const c = avatarColor(nickname ?? '?')
  return `linear-gradient(135deg, ${c} 0%, ${shade(c, -22)} 100%)`
}

function shade (hex: string, percent: number): string {
  const n = Number.parseInt(hex.slice(1), 16)
  const amt = Math.round(2.55 * percent)
  const r = Math.min(255, Math.max(0, (n >> 16) + amt))
  const g = Math.min(255, Math.max(0, ((n >> 8) & 0xff) + amt))
  const b = Math.min(255, Math.max(0, (n & 0xff) + amt))
  return `#${((1 << 24) + (r << 16) + (g << 8) + b).toString(16).slice(1)}`
}

export function unescapeEntities (s?: string | null): string {
  return (s ?? '').replace(/&(amp|lt|gt);/g, (_, e) => (e === 'amp' ? '&' : e === 'lt' ? '<' : '>'))
}

export function messageSummary (m: { type: string, content: string, fileName?: string, stickerEmoji?: string, voiceSeconds?: number, recalled?: boolean } | undefined): string {
  if (!m) {
    return t('chat.preview.none')
  }
  if (m.recalled) {
    return t('chat.preview.recalled')
  }
  // 预览是单行场景（会话列表/多选摘要）：换行折叠成空格，避免行高被撑乱
  const text = (s: string) => unescapeEntities(s).replace(/\s*\n\s*/g, ' ')
  switch (m.type) {
    case 'image': { return t('chat.preview.image')
    }
    case 'voice': { return t('chat.preview.voice', { n: m.voiceSeconds ?? 0 })
    }
    case 'file': { return t('chat.preview.file', { name: m.fileName ?? '' })
    }
    case 'sticker': { return m.stickerEmoji ?? t('chat.preview.sticker')
    }
    case 'pat': { return t('chat.preview.pat')
    }
    case 'poll': { return t('chat.preview.poll')
    }
    case 'solitaire': { return t('chat.preview.solitaire')
    }
    case 'forward': { return t('chat.forward.title')
    }
    case 'system': { return text(localizeSystemMessage(m.content))
    }
    case 'text': { return text(m.content)
    }
    case 'quote': { return text(m.content)
    }
    default: { return text(m.content)
    }
  }
}
