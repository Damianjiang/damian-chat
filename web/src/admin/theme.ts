import { computed, ref, watch, type Ref } from 'vue'
import type { ThemeInstance } from 'vuetify'

// 管理后台配色保持中性（灰阶为主、品牌绿仅作强调），避免彩色仪表盘观感
export interface ThemeColors {
  [key: string]: string
  primary: string
  'on-primary': string
  'primary-darken-1': string
  'primary-lighten-1': string
  secondary: string
  'on-secondary': string
  'secondary-darken-1': string
  success: string
  'on-success': string
  warning: string
  'on-warning': string
  error: string
  'on-error': string
  info: string
  'on-info': string
  background: string
  'on-background': string
  surface: string
  'on-surface': string
  'surface-variant': string
  'on-surface-variant': string
  'surface-bright': string
  'surface-light': string
  'surface-dark': string
  border: string
  'border-light': string
  'border-dark': string
  'high-emphasis': string
  'medium-emphasis': string
  disabled: string
}

export const themePalettes: Record<'light' | 'dark', ThemeColors> = {
  light: {
    primary: '#0B9D58',
    'on-primary': '#FFFFFF',
    'primary-darken-1': '#087F46',
    'primary-lighten-1': '#3FC487',
    secondary: '#4B5563',
    'on-secondary': '#FFFFFF',
    'secondary-darken-1': '#374151',
    success: '#15803D',
    'on-success': '#FFFFFF',
    warning: '#D97706',
    'on-warning': '#FFFFFF',
    error: '#DC2626',
    'on-error': '#FFFFFF',
    info: '#2563EB',
    'on-info': '#FFFFFF',
    background: '#F4F5F7',
    'on-background': '#1F2328',
    surface: '#FFFFFF',
    'on-surface': '#1F2328',
    'surface-variant': '#F2F4F7',
    'on-surface-variant': '#667085',
    'surface-bright': '#FFFFFF',
    'surface-light': '#F8F9FA',
    'surface-dark': '#ECEFF2',
    border: '#E2E6EC',
    'border-light': '#EEF1F4',
    'border-dark': '#C9D0D8',
    'high-emphasis': '#1F2328',
    'medium-emphasis': '#667085',
    disabled: '#98A2B3',
  },
  dark: {
    primary: '#3CCB7F',
    'on-primary': '#062414',
    'primary-darken-1': '#2FB36C',
    'primary-lighten-1': '#63D99A',
    secondary: '#9AA3AF',
    'on-secondary': '#111827',
    'secondary-darken-1': '#7C8591',
    success: '#3CCB7F',
    'on-success': '#062414',
    warning: '#E3A548',
    'on-warning': '#2A1A00',
    error: '#F16D6D',
    'on-error': '#2C0506',
    info: '#5BA8F5',
    'on-info': '#041E2E',
    background: '#0F1115',
    'on-background': '#E6E8EB',
    surface: '#16191E',
    'on-surface': '#E6E8EB',
    'surface-variant': '#20242B',
    'on-surface-variant': '#9AA3AF',
    'surface-bright': '#22272F',
    'surface-light': '#1B1F25',
    'surface-dark': '#12151A',
    border: '#2B313A',
    'border-light': '#21262D',
    'border-dark': '#3A424D',
    'high-emphasis': '#F1F3F5',
    'medium-emphasis': '#9AA3AF',
    disabled: '#667085',
  },
}

export type ThemeMode = 'system' | 'light' | 'dark'

const STORAGE_KEY = 'dm_admin_theme'
const VALID: ThemeMode[] = ['system', 'light', 'dark']

function readStored (): ThemeMode {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (raw && (VALID as string[]).includes(raw)) return raw as ThemeMode
  } catch {  }
  return 'system'
}

const media = typeof window !== 'undefined' && window.matchMedia
  ? window.matchMedia('(prefers-color-scheme: dark)')
  : null

export const themeMode = ref<ThemeMode>(readStored())
export const systemDark = ref(media?.matches ?? false)

if (media) {
  const onChange = (e: MediaQueryListEvent): void => { systemDark.value = e.matches }
  if (typeof media.addEventListener === 'function') media.addEventListener('change', onChange)
  else if (typeof media.addListener === 'function') media.addListener(onChange)
}

export const isDark = computed<boolean>(() => {
  if (themeMode.value === 'dark') return true
  if (themeMode.value === 'light') return false
  return systemDark.value
})

export function resolvedTheme (): 'light' | 'dark' {
  return isDark.value ? 'dark' : 'light'
}

function paintDocument (dark: boolean): void {
  const root = document.documentElement
  root.dataset.theme = dark ? 'dark' : 'light'
  root.style.colorScheme = dark ? 'dark' : 'light'
}

export function applyInitialTheme (): void {
  paintDocument(isDark.value)
}

export function setThemeMode (mode: ThemeMode): void {
  themeMode.value = mode
  try { localStorage.setItem(STORAGE_KEY, mode) } catch {  }
}

export function toggleDark (): void {
  setThemeMode(isDark.value ? 'light' : 'dark')
}

export function bindVuetifyTheme (vuetifyTheme: Ref<ThemeInstance> | ThemeInstance): void {
  const instance = (vuetifyTheme as Ref<ThemeInstance>)?.value ?? (vuetifyTheme as ThemeInstance)
  watch(isDark, (dark) => {
    paintDocument(dark)
    try {
      if (instance?.global?.name) instance.global.name.value = dark ? 'dark' : 'light'
    } catch {  }
  }, { immediate: true })
}
