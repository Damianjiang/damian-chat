import type { Message } from '@/types'
import { messageSummary } from '@/lib/utils'
import { siteName } from '@/lib/site'

export interface NotifyPrefs {
  sound: boolean
  desktop: boolean
  vibrate: boolean
}

export function readNotifyPrefs (): NotifyPrefs {
  const def: NotifyPrefs = { sound: true, desktop: false, vibrate: true }
  try {
    const raw = JSON.parse(localStorage.getItem('wx_notify') ?? 'null')
    if (!raw || typeof raw !== 'object') return def
    return {
      sound: raw.sound !== false,
      desktop: raw.desktop === true,
      vibrate: raw.vibrate !== false,
    }
  } catch {
    return def
  }
}

export function notifyIncomingMessage (message: Message, title: string): void {
  if (!message || message.recalled) return
  const prefs = readNotifyPrefs()

  if (prefs.desktop && typeof Notification !== 'undefined' && Notification.permission === 'granted') {
    try {
      const body = messageSummary(message)
      const n = new Notification(title || siteName.value || '大面聊天', {
        body,
        tag: `wx-conv-${message.conversationId}`,
        renotify: true,
      } as NotificationOptions)
      n.onclick = () => {
        try { window.focus() } catch {  }
        n.close()
      }
    } catch {
      // 某些移动浏览器不允许直接构造 Notification，忽略即可
    }
  }

  if (prefs.vibrate && typeof document !== 'undefined' && document.visibilityState === 'hidden') {
    try {
      if (typeof navigator.vibrate === 'function') navigator.vibrate(180)
    } catch {  }
  }
}
