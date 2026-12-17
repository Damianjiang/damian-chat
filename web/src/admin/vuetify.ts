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
  defaults: {
    VBtn: { ripple: true },
    VListItem: { ripple: true },
    VChip: { ripple: true },
    VTab: { ripple: true },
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
    defaultTheme: 'light',
    themes: {
      light: {
        dark: false,
        colors: themePalettes.light,
      },
      dark: {
        dark: true,
        colors: themePalettes.dark,
      },
    },
  },
})