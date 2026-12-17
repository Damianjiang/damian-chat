import type { ThemeMode } from '@/lib/theme'
import { defineStore } from 'pinia'
import {
  currentPreset,
  getThemeId,
  getThemeMode,
  resolveDark,
  setThemeId,
  setThemeMode,
  THEME_PRESETS,
} from '@/lib/theme'

export const useThemeStore = defineStore('theme', {
  state: () => ({
    themeId: getThemeId(),
    mode: getThemeMode(),
    presets: THEME_PRESETS,
  }),
  getters: {
    preset: state => state.presets.find(p => p.id === state.themeId) ?? currentPreset(),
    isDark: state => resolveDark(state.mode),
  },
  actions: {

    setTheme (id: string) {
      if (!this.presets.some(p => p.id === id)) {
        return
      }
      this.themeId = id
      setThemeId(id)
      void this.rebuild()
    },

    setMode (mode: ThemeMode) {
      this.mode = mode
      setThemeMode(mode)
      void this.rebuild()
    },

    applySystemDark () {
      if (this.mode !== 'system') {
        return
      }
      void this.rebuild()
    },

    async rebuild () {
      try {
        const vuetifyMod = await import('@/plugins/vuetify')
        const vuetify = vuetifyMod.default
        const { buildThemes } = vuetifyMod
        const themes = buildThemes()
        vuetify.theme.themes.value = themes as any
        vuetify.theme.global.name.value = this.isDark ? 'dark' : 'light'
      } catch (error) {
        console.error('[theme] 重建 Vuetify 主题失败：', error)
      }
    },
  },
})
