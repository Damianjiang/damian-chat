import { dateLocaleTag } from './i18n'

export function formatTime (raw: string | number | undefined | null): string {
  if (raw === undefined || raw === null || raw === '') return '—'
  // 后端有的时间字段是 "2006-01-02 15:04:05" 本地格式：直接解析在部分浏览器上可能失败，先兜底
  const d = new Date(raw)
  if (Number.isNaN(d.getTime())) return String(raw)
  try {
    return d.toLocaleString(dateLocaleTag(), {
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    })
  } catch {
    return d.toLocaleString()
  }
}

export async function copyText (text: string): Promise<boolean> {
  try {
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
      return true
    }
  } catch {  }
  try {
    const ta = document.createElement('textarea')
    ta.value = text
    ta.style.position = 'fixed'
    ta.style.opacity = '0'
    document.body.appendChild(ta)
    ta.select()
    const ok = document.execCommand('copy')
    document.body.removeChild(ta)
    return ok
  } catch {
    return false
  }
}
