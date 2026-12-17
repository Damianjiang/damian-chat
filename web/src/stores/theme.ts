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

    applyCssVars () {
      const p = this.preset
      const root = document.documentElement
      root.style.setProperty('--dm-primary', p.primary)
      root.style.setProperty('--dm-secondary', p.secondary)
      root.style.setProperty('--dm-accent', p.accent)
      root.style.setProperty('--dm-tint', p.surfaceTint)
      root.dataset.dmTheme = p.id
      root.dataset.dmMode = this.isDark ? 'dark' : 'light'
    },

    setTheme (id: string) {
      if (!this.presets.some(p => p.id === id)) {
        return
      }
      this.themeId = id
      setThemeId(id)
      this.applyCssVars()
      void this.rebuild()
    },

    setMode (mode: ThemeMode) {
      this.mode = mode
      setThemeMode(mode)
      this.applyCssVars()
      void this.rebuild()
    },

    applySystemDark () {
      if (this.mode !== 'system') {
        return
      }
      this.applyCssVars()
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
        // 兜底：重建失败时至少把主色写到 CSS 变量，避免完全不动
        this.applyCssVars()
      }
    },
  },
})
