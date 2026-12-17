import { computed, ref, watch, type Ref } from 'vue'
import type { ThemeInstance } from 'vuetify'

export interface ThemeColors {
  [key: string]: string
  primary: string
  'on-primary': string
  secondary: string
  'on-secondary': string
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
}

export const themePalettes: Record<'light' | 'dark', ThemeColors> = {
  light: {
    primary: '#0B9D58',
    'on-primary': '#FFFFFF',
    secondary: '#4B5563',
    'on-secondary': '#FFFFFF',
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
    'surface-variant': '#ECEFF2',
    'on-surface-variant': '#667085',
  },
  dark: {
    primary: '#3CCB7F',
    'on-primary': '#062414',
    secondary: '#9AA3AF',
    'on-secondary': '#111827',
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

export function applyInitialTheme (): void {
  document.documentElement.style.colorScheme = isDark.value ? 'dark' : 'light'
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
    document.documentElement.style.colorScheme = dark ? 'dark' : 'light'
    try {
      if (instance?.global?.name) instance.global.name.value = dark ? 'dark' : 'light'
    } catch {  }
  }, { immediate: true })
}