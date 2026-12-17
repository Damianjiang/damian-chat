import { defineStore } from 'pinia'
import type { Lang } from '@/lib/i18n'

const LANG_KEY = 'wx_lang'

type LangMode = Lang | 'auto'

const MODES: LangMode[] = ['auto', 'zh', 'zhHant', 'en']

function readSavedMode (): LangMode {
  try {
    const saved = localStorage.getItem(LANG_KEY)
    if (saved && (MODES as string[]).includes(saved)) return saved as LangMode
  } catch {  }
  return 'auto'
}

function isHantCode (code: string): boolean {
  const c = code.toLowerCase()
  if (!c.startsWith('zh')) return false
  return /hant|-tw|-hk|-mo\b/.test(c)
}

function detect (): Lang {
  const saved = readSavedMode()
  if (saved !== 'auto') return saved

  const nav = navigator.languages ?? [navigator.language ?? '']
  for (const code of nav) {
    if (!code.toLowerCase().startsWith('zh')) continue
    return isHantCode(code) ? 'zhHant' : 'zh'
  }
  return 'en'
}

function htmlLangOf (lang: Lang): string {
  if (lang === 'zh') return 'zh-CN'
  if (lang === 'zhHant') return 'zh-TW'
  return 'en'
}

export const useLanguageStore = defineStore('language', {
  state: () => ({
    lang: detect() as Lang,
    mode: readSavedMode() as LangMode,
  }),
  getters: {
    isZh: (s) => s.lang === 'zh',
    isZhHant: (s) => s.lang === 'zhHant',
    isEn: (s) => s.lang === 'en',

    langLabel: (s) => (s.lang === 'zh' ? '简体中文' : s.lang === 'zhHant' ? '繁體中文' : 'English'),
  },
  actions: {

    setLang (val: LangMode) {
      if (!(MODES as string[]).includes(val)) return
      this.mode = val
      if (val === 'auto') {
        try { localStorage.removeItem(LANG_KEY) } catch {  }
        this.lang = detect()
      } else {
        this.lang = val
        try { localStorage.setItem(LANG_KEY, val) } catch {  }
      }
      document.documentElement.lang = htmlLangOf(this.lang)
    },
  },
})

document.documentElement.lang = htmlLangOf(detect())
