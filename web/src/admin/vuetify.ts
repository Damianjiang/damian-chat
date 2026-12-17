import { createVuetify } from 'vuetify'
import { aliases } from 'vuetify/iconsets/mdi'
import { en as vEn, zhHans as vZhHans, zhHant as vZhHant } from 'vuetify/locale'
import { MdiSvgIcon } from '@/lib/mdi-svg'
import { themePalettes } from './theme'
import { locale } from './i18n'
import 'vuetify/styles'

const initialVuetifyLocale = locale.value === 'en' ? 'en' : locale.value === 'zh-Hant' ? 'zhHant' : 'zhHans'

export default createVuetify({
  locale: {
    locale: initialVuetifyLocale,
    fallback: 'en',
    messages: { zhHans: vZhHans, zhHant: vZhHant, en: vEn },
  },
  display: {
    thresholds: {
      xs: 0,
      sm: 600,
      md: 768,
      lg: 1024,
      xl: 1440,
      xxl: 1920,
    },
    mobileBreakpoint: 1024,
  },
  icons: {
    defaultSet: 'mdi',
    aliases,
    sets: {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      mdi: { component: MdiSvgIcon as any },
    },
  },
  defaults: {
    VBtn: { rounded: 'lg' },
    VCard: { rounded: 'lg' },
    VTextField: { variant: 'outlined', density: 'comfortable', color: 'primary', hideDetails: 'auto' },
    VSelect: { variant: 'outlined', density: 'comfortable', color: 'primary', hideDetails: 'auto' },
    VTextarea: { variant: 'outlined', density: 'comfortable', color: 'primary', hideDetails: 'auto' },
    VSwitch: { color: 'primary', density: 'comfortable', hideDetails: true, inset: true, class: 'admin-switch' },
    VCheckbox: { color: 'primary', density: 'comfortable', hideDetails: true },
    VChip: { rounded: 'lg' },
  },
  theme: {
    defaultTheme: 'light',
    themes: {
      light: {
        dark: false,
        colors: themePalettes.light,
        variables: {
          'border-radius': '8px',
          'border-color': '#000000',
          'border-opacity': 0.16,
          'shadow-color': '#000000',
          'high-emphasis-opacity': 0.92,
          'medium-emphasis-opacity': 0.72,
          'disabled-opacity': 0.45,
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
        },
      },
      dark: {
        dark: true,
        colors: themePalettes.dark,
        variables: {
          'border-radius': '8px',
          'border-color': '#FFFFFF',
          'border-opacity': 0.24,
          'shadow-color': '#000000',
          'high-emphasis-opacity': 0.94,
          'medium-emphasis-opacity': 0.74,
          'disabled-opacity': 0.45,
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
        },
      },
    },
  },
})
