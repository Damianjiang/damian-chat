import { createVuetify } from 'vuetify'
import { aliases } from 'vuetify/iconsets/mdi'
import { en as vEn, zhHans as vZhHans, zhHant as vZhHant } from 'vuetify/locale'

import { currentPreset, resolveDark } from '@/lib/theme'
import { MdiSvgIcon } from '@/lib/mdi-svg'
import 'vuetify/styles'

function buildTheme (dark: boolean) {
  const p = currentPreset()
  const bubbleMe = (() => {
    const n = Number.parseInt(p.primary.slice(1), 16)
    const mix = (v: number) => Math.round(v + (255 - v) * 0.65)
    return '#' + ((1 << 24) + (mix(n >> 16) << 16) + (mix((n >> 8) & 0xff) << 8) + mix(n & 0xff)).toString(16).slice(1)
  })()
  return dark
    ? {
        dark: true,
        colors: {
          primary: p.primary,
          'on-primary': '#FFFFFF',
          secondary: p.secondary,
          'on-secondary': '#FFFFFF',
          success: '#66BB6A',
          'on-success': '#1A1A1A',
          warning: '#FFA726',
          'on-warning': '#1A1A1A',
          error: '#EF5350',
          'on-error': '#1A1A1A',
          info: '#29B6F6',
          'on-info': '#1A1A1A',
          background: '#111214',
          'on-background': '#E9ECEF',
          surface: '#1C1D20',
          'on-surface': '#E9ECEF',
          'surface-variant': '#2A2D33',
          'on-surface-variant': '#CAC4D0',
          'wechat-chat-bg': '#0E0F11',
          'wechat-bubble-me': '#2B5E3F',
          'wechat-bubble-other': '#26282C',
          'wechat-divider': '#303238',
          'wechat-unread': '#FF6B6B',
          'wechat-text-primary': '#E9ECEF',
          'wechat-text-secondary': '#9BA1A6',
        },
      }
    : {
        dark: false,
        colors: {
          primary: p.primary,
          'on-primary': '#FFFFFF',
          secondary: p.secondary,
          'on-secondary': '#FFFFFF',
          success: '#2E7D32',
          'on-success': '#FFFFFF',
          warning: '#ED6C02',
          'on-warning': '#FFFFFF',
          error: '#D32F2F',
          'on-error': '#FFFFFF',
          info: '#0288D1',
          'on-info': '#FFFFFF',
          background: p.surfaceTint,
          'on-background': '#181818',
          surface: '#FFFFFF',
          'on-surface': '#181818',
          'surface-variant': '#ECEFF2',
          'on-surface-variant': '#49454F',
          'wechat-chat-bg': p.surfaceTint,
          'wechat-bubble-me': bubbleMe,
          'wechat-bubble-other': '#FFFFFF',
          'wechat-divider': '#E5E5E5',
          'wechat-unread': '#FA5151',
          'wechat-text-primary': '#181818',
          'wechat-text-secondary': '#888888',
        },
      }
}

const darkNow = resolveDark()

export function buildThemes () {
  return { light: buildTheme(false), dark: buildTheme(true) }
}

export default createVuetify({
  locale: {
    locale: 'zhHans',
    fallback: 'en',
    messages: { zhHans: vZhHans, zhHant: vZhHant, en: vEn },
  },
  defaults: {
    VBtn: { ripple: true },
    VListItem: { ripple: true },
    VChip: { ripple: true },
    VTab: { ripple: true },
    VExpansionPanel: { ripple: true },
  },
  icons: {
    defaultSet: 'mdi',
    aliases,
    sets: {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      mdi: { component: MdiSvgIcon as any },
    },
  },
  theme: {
    defaultTheme: darkNow ? 'dark' : 'light',
    themes: {
      light: buildTheme(false),
      dark: buildTheme(true),
    },
  },
})