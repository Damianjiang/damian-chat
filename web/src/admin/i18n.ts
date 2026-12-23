import { ref } from 'vue'

import common from './dict/common'
import shell from './dict/shell'
import overview from './dict/overview'
import users from './dict/users'
import security from './dict/security'
import limits from './dict/limits'
import assets from './dict/assets'
import feedback from './dict/feedback'
import notices from './dict/notices'
import honeypot from './dict/honeypot'
import logs from './dict/logs'
import login from './dict/login'
import admins from './dict/admins'
import maintenance from './dict/maintenance'

export type Locale = 'zh-Hans' | 'zh-Hant' | 'en'
export type Dict = Record<string, string>
export interface DictPack {
  'zh-Hans': Dict
  'zh-Hant': Dict
  en: Dict
}

export interface LocaleOption {
  value: Locale
  label: string

  short: string
}

export const LOCALES: LocaleOption[] = [
  { value: 'zh-Hans', label: '简体中文', short: '简体' },
  { value: 'zh-Hant', label: '繁體中文', short: '繁體' },
  { value: 'en', label: 'English', short: 'EN' },
]

const LANG_TAG: Record<Locale, string> = {
  'zh-Hans': 'zh-CN',
  'zh-Hant': 'zh-TW',
  en: 'en',
}

const STORAGE_KEY = 'dm_admin_lang'

const PACKS: DictPack[] = [
  common,
  shell,
  overview,
  users,
  security,
  limits,
  assets,
  feedback,
  notices,
  honeypot,
  logs,
  login,
  admins,
  maintenance,
]

const dictionaries: Record<Locale, Dict> = {
  'zh-Hans': {},
  'zh-Hant': {},
  en: {},
}

for (const pack of PACKS) {
  for (const loc of Object.keys(dictionaries) as Locale[]) {
    Object.assign(dictionaries[loc], pack[loc] ?? {})
  }
}

function detectLocale (): Locale {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (raw === 'zh-Hans' || raw === 'zh-Hant' || raw === 'en') return raw
  } catch {  }
  const nav = typeof navigator !== 'undefined' ? (navigator.language || 'zh-CN') : 'zh-CN'
  const lower = nav.toLowerCase()
  if (lower.startsWith('zh')) {
    if (/(tw|hk|mo|hant)/.test(lower)) return 'zh-Hant'
    return 'zh-Hans'
  }
  if (lower.startsWith('en')) return 'en'
  return 'zh-Hans'
}

export const locale = ref<Locale>(detectLocale())

function applyHtmlLang (loc: Locale): void {
  if (typeof document !== 'undefined') {
    document.documentElement.lang = LANG_TAG[loc]
  }
}

export function applyInitialLocale (): void {
  applyHtmlLang(locale.value)
}

export function setLocale (loc: Locale): void {
  locale.value = loc
  try { localStorage.setItem(STORAGE_KEY, loc) } catch {  }
  applyHtmlLang(loc)
}

export function htmlLangTag (loc: Locale = locale.value): string {
  return LANG_TAG[loc]
}

export function dateLocaleTag (loc: Locale = locale.value): string {
  return LANG_TAG[loc]
}

export function t (key: string, vars?: Record<string, string | number>): string {
  const loc = locale.value
  let text = dictionaries[loc]?.[key]
  if (text === undefined) text = dictionaries['zh-Hans']?.[key]
  if (text === undefined) text = dictionaries.en?.[key]
  if (text === undefined) return key
  if (!vars) return text
  return text.replace(/\{(\w+)\}/g, (m, name: string) => {
    const v = vars[name]
    return v === undefined || v === null ? m : String(v)
  })
}

export function localizedOptions (key: string, values: string[]): Array<{ value: string; title: string }> {
  return values.map(v => ({ value: v, title: t(`${key}.${v}`) }))
}
