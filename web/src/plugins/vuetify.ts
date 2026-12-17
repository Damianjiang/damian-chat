import { createVuetify } from 'vuetify'
import { aliases } from 'vuetify/iconsets/mdi'
import { en as vEn, zhHans as vZhHans, zhHant as vZhHant } from 'vuetify/locale'

import { currentPreset, getThemeId, getThemeMode, prefersDark, resolveDark } from '@/lib/theme'
import { isLowPerf } from '@/lib/perf'
// 图标：改用内联 SVG（@mdi/js 矢量路径，fill: currentColor）。不再引入 @mdi/font webfont（3.6MB 字体在旧设备未应用时 PUA 字形回退成黑豆腐块）。
import { MdiSvgIcon } from '@/lib/mdi-svg'
import 'vuetify/styles'

function buildTheme (dark: boolean) {
  const p = currentPreset()
  const adapt = (hex: string, amt: number) => {
    const n = Number.parseInt(hex.slice(1), 16)
    const clamp = (v: number) => Math.min(255, Math.max(0, v))
    const r = clamp((n >> 16) + amt)
    const g = clamp(((n >> 8) & 0xff) + amt)
    const b = clamp((n & 0xff) + amt)
    return '#' + ((1 << 24) + (r << 16) + (g << 8) + b).toString(16).slice(1)
  }

  const primary = dark ? adapt(p.primary, 30) : p.primary

  const bubbleMe = (() => {
    const n = Number.parseInt(p.primary.slice(1), 16)
    const mix = (v: number) => Math.round(v + (255 - v) * 0.65)
    return '#' + ((1 << 24) + (mix(n >> 16) << 16) + (mix((n >> 8) & 0xff) << 8) + mix(n & 0xff)).toString(16).slice(1)
  })()

  const vars = dark
    ? {
        'border-radius': '10px',
        'border-color': '#FFFFFF',
        'border-opacity': 0.12,
        'shadow-color': '#000000',
        'high-emphasis-opacity': 1,
        'medium-emphasis-opacity': 0.7,
        'disabled-opacity': 0.5,
        'idle-opacity': 0.1,
        'hover-opacity': 0.04,
        'focus-opacity': 0.12,
        'selected-opacity': 0.08,
        'activated-opacity': 0.12,
        'pressed-opacity': 0.16,
        'dragged-opacity': 0.08,
        'theme-kbd': '#424242',
        'theme-on-kbd': '#FFFFFF',
        'theme-code': '#343434',
        'theme-on-code': '#CCCCCC',
        'theme-on-dark': '#FFFFFF',
        'theme-on-light': '#000000',
        'elevation-overlay-color': 'white',
        'elevation-overlay-opacity-step': '2%',
        'highlight-opacity': '20%',
      }
    : {
        'border-radius': '10px',
        'border-color': '#000000',
        'border-opacity': 0.12,
        'shadow-color': '#000000',
        'high-emphasis-opacity': 0.87,
        'medium-emphasis-opacity': 0.6,
        'disabled-opacity': 0.38,
        'idle-opacity': 0.04,
        'hover-opacity': 0.04,
        'focus-opacity': 0.12,
        'selected-opacity': 0.08,
        'activated-opacity': 0.12,
        'pressed-opacity': 0.12,
        'dragged-opacity': 0.08,
        'theme-kbd': '#EEEEEE',
        'theme-on-kbd': '#000000',
        'theme-code': '#F5F5F5',
        'theme-on-code': '#000000',
        'theme-on-dark': '#FFFFFF',
        'theme-on-light': '#000000',
        'elevation-overlay-color': 'black',
        'elevation-overlay-opacity-step': '2%',
        'highlight-opacity': '8%',
      }

  return dark
    ? {
        dark: true,
        colors: {
          primary,
          'on-primary': '#FFFFFF',
          'secondary': adapt(p.secondary, 24),
          'on-secondary': '#FFFFFF',
          'success': '#51CF66',
          'warning': '#FFD43B',
          'error': '#FF6B6B',
          'on-error': '#1A1A1A',
          'info': '#4DABF7',
          'on-info': '#1A1A1A',
          'on-success': '#1A1A1A',
          'on-warning': '#1A1A1A',
          'background': '#111214',
          'surface': '#1C1D20',
          'on-background': '#E9ECEF',
          'on-surface': '#E9ECEF',
          'wechat-chat-bg': '#0E0F11',
          'wechat-bubble-me': '#2B5E3F',
          'wechat-bubble-other': '#26282C',
          'wechat-divider': '#303238',
          'wechat-unread': '#FF6B6B',
          'wechat-text-primary': '#E9ECEF',
          'wechat-text-secondary': '#9BA1A6',
        },
        variables: vars,
      }
    : {
        dark: false,
        colors: {
          primary,
          'on-primary': '#FFFFFF',
          'secondary': p.secondary,
          'on-secondary': '#FFFFFF',
          'success': p.primary,
          'warning': p.accent,
          'error': '#FA5151',
          'on-error': '#FFFFFF',
          'info': '#10AEFF',
          'on-info': '#FFFFFF',
          'on-success': '#FFFFFF',
          'on-warning': '#FFFFFF',
          'background': p.surfaceTint,
          'surface': '#FFFFFF',
          'on-background': '#181818',
          'on-surface': '#181818',
          'wechat-chat-bg': p.surfaceTint,
          'wechat-bubble-me': bubbleMe,
          'wechat-bubble-other': '#FFFFFF',
          'wechat-divider': '#E5E5E5',
          'wechat-unread': '#FA5151',
          'wechat-text-primary': '#181818',
          'wechat-text-secondary': '#888888',
        },
        variables: vars,
      }
}

const darkNow = resolveDark()

export function buildThemes () {
  return { light: buildTheme(false), dark: buildTheme(true) }
}

const light = buildTheme(false)
const dark = buildTheme(true)

const lowPerf = isLowPerf()

export default createVuetify({

  locale: {
    locale: 'zhHans',
    fallback: 'en',
    messages: { zhHans: vZhHans, zhHant: vZhHant, en: vEn },
  },
  defaults: lowPerf
    ? {
        VBtn: { ripple: false },
        VListItem: { ripple: false },
        VChip: { ripple: false },
        VTab: { ripple: false },
        VExpansionPanel: { ripple: false },
      }
    : {},
  display: {
    thresholds: {
      xs: 0,
      sm: 640,
      md: 768,
      lg: 1024,
      xl: 1440,
      xxl: 1920,
    },
    mobileBreakpoint: 768,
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
      light,
      dark,
    },
  },
})
