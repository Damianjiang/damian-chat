export const ALL_EMOJIS: string[] = [
  '😀', '😃', '😄', '😁', '😆', '😅', '🤣', '😂', '🙂', '😉',
  '😊', '😍', '😘', '😎', '🤔', '🙄', '😳', '🥺', '😇', '🤗',
  '👍', '🙏', '💪', '🤝', '👏', '🎉', '❤️', '🔥', '🚀', '☕',
  '🍺', '⚽', '🏀', '🎮', '📚', '✈️', '🌹', '⭐', '🌈', '🍀',
]

const USED_KEY = 'wx_used_emojis'

export function usedEmojis (): string[] {
  try {
    const raw = JSON.parse(localStorage.getItem(USED_KEY) ?? '[]')
    if (!Array.isArray(raw)) {
      return []
    }
    return raw.filter(e => typeof e === 'string' && ALL_EMOJIS.includes(e)).slice(0, 40)
  } catch {
    return []
  }
}

export function markEmojiUsed (emoji: string) {
  if (!ALL_EMOJIS.includes(emoji)) {
    return
  }
  const list = usedEmojis().filter(e => e !== emoji)
  list.unshift(emoji)
  try {
    localStorage.setItem(USED_KEY, JSON.stringify(list.slice(0, 40)))
  } catch {  }
}

export function removeUsedEmoji (emoji: string) {
  const list = usedEmojis().filter(e => e !== emoji)
  try {
    localStorage.setItem(USED_KEY, JSON.stringify(list))
  } catch {  }
}
