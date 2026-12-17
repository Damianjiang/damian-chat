<template>
  <v-container class="about-page" fluid>
    <div class="about-shell">
      <header class="about-topbar">
        <v-btn icon variant="text" :aria-label="t('about.back')" :title="t('about.back')" @click="goBack">
          <v-icon icon="mdi-arrow-left" />
        </v-btn>
        <div class="about-topbar__title">{{ t('about.title') }}</div>
        <div class="about-topbar__actions">
          <v-menu location="bottom end">
            <template #activator="{ props }">
              <v-btn v-bind="props" density="comfortable" size="small" variant="tonal">
                <v-icon class="mr-1" icon="mdi-web" size="18" />
                <span class="about-btn-label">{{ langStore.langLabel }}</span>
              </v-btn>
            </template>
            <v-card width="168">
              <v-list density="compact" lines="one" nav>
                <v-list-item
                  v-for="opt in langOptions"
                  :key="opt.value"
                  :active="langStore.lang === opt.value"
                  color="primary"
                  @click="langStore.setLang(opt.value)"
                >
                  <v-list-item-title>{{ opt.label }}</v-list-item-title>
                </v-list-item>
              </v-list>
            </v-card>
          </v-menu>
          <v-btn
            icon
            size="small"
            variant="tonal"
            :aria-label="t('about.theme')"
            :title="t('about.theme')"
            @click="toggleTheme"
          >
            <v-icon :icon="theme.isDark ? 'mdi-weather-sunny' : 'mdi-weather-night'" size="18" />
          </v-btn>
        </div>
      </header>

      <v-card class="about-hero" variant="flat">
        <div class="about-hero__main">
          <img alt="大面聊天" class="about-logo" src="/icon-192.png" />
          <div class="about-hero__text">
            <h1 class="about-name">{{ t('about.systemName') }}</h1>
            <p class="about-desc">{{ t('about.desc') }}</p>
            <div class="about-chips">
              <span class="about-chip about-chip--primary">v{{ appVersion }}</span>
              <span class="about-chip">{{ formatBuild(currentBuildVersion) }}</span>
            </div>
          </div>
        </div>

        <div class="about-facts">
          <div class="about-fact">
            <span class="about-fact__label">{{ t('about.device') }}</span>
            <span class="about-fact__value">{{ deviceLabel(deviceKind) }}</span>
          </div>
          <div class="about-fact">
            <span class="about-fact__label">{{ t('about.stack') }}</span>
            <span class="about-fact__value">Vue 3 · Vuetify 4 · Go</span>
          </div>
          <div class="about-fact">
            <span class="about-fact__label">{{ t('about.serverAddr') }}</span>
            <span class="about-fact__value">{{ origin }}</span>
          </div>
        </div>

        <div class="about-links">
          <a class="about-link" :href="repo" rel="noopener noreferrer" target="_blank">
            <v-icon icon="mdi-github" size="16" />{{ t('about.github') }}
          </a>
          <a class="about-link" :href="`${repo}/releases`" rel="noopener noreferrer" target="_blank">
            <v-icon icon="mdi-tag-outline" size="16" />{{ t('about.releases') }}
          </a>
          <a class="about-link" :href="`${repo}/issues`" rel="noopener noreferrer" target="_blank">
            <v-icon icon="mdi-bug-outline" size="16" />{{ t('about.issues') }}
          </a>
        </div>

        <div class="about-license">{{ t('about.license') }}</div>
      </v-card>

      <section class="about-section">
        <div class="about-section__head">
          <div>
            <h2 class="about-section__title">{{ t('about.oss.title') }}</h2>
            <p class="about-section__sub">{{ t('about.oss.subtitle') }}</p>
          </div>
          <v-btn density="comfortable" size="small" variant="tonal" @click="toggleAll">
            <v-icon class="mr-1" :icon="allExpanded ? 'mdi-unfold-less-horizontal' : 'mdi-unfold-more-horizontal'" size="18" />
            {{ allExpanded ? t('about.oss.collapseAll') : t('about.oss.expandAll') }}
          </v-btn>
        </div>

        <div v-for="group in grouped" :key="group.key" class="about-group">
          <div class="about-group__head">
            <v-icon :icon="group.icon" size="18" />
            <span class="about-group__name">{{ t(`about.group.${group.key}`) }}</span>
            <span class="about-group__count">{{ group.items.length }}</span>
          </div>

          <v-card
            v-for="item in group.items"
            :key="item.id"
            class="oss-card"
            :class="{ 'oss-card--open': isExpanded(item.id) }"
            variant="flat"
          >
            <button
              class="oss-head"
              type="button"
              :aria-expanded="isExpanded(item.id)"
              :aria-controls="`oss-body-${item.id}`"
              @click="toggle(item.id)"
            >
              <span class="oss-head__main">
                <span class="oss-name">{{ item.name }}</span>
                <span class="oss-ver">{{ item.version }}</span>
                <span class="oss-license">{{ item.license }}</span>
              </span>
              <v-icon class="oss-chevron" icon="mdi-chevron-down" size="20" />
            </button>

            <v-expand-transition>
              <div v-if="isExpanded(item.id)" :id="`oss-body-${item.id}`" class="oss-body">
                <p class="oss-desc">{{ item.desc[langStore.lang] }}</p>
                <a class="oss-link" :href="item.repo" rel="noopener noreferrer" target="_blank">
                  <v-icon icon="mdi-github" size="16" />
                  <span>{{ t('about.oss.source') }}</span>
                  <v-icon icon="mdi-open-in-new" size="13" />
                </a>
              </div>
            </v-expand-transition>
          </v-card>
        </div>
      </section>

      <section class="about-section">
        <div class="about-section__head">
          <div>
            <h2 class="about-section__title">{{ t('about.readme.title') }}</h2>
            <p class="about-section__sub">{{ t('about.readme.subtitle') }}</p>
          </div>
        </div>
        <v-card class="about-readme" variant="flat">
          <div class="about-md" v-html="readmeHtml" />
        </v-card>
      </section>
    </div>
  </v-container>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import readmeRaw from 'virtual:readme'
  import { getAccessToken } from '@/lib/api'
  import { deviceKind, deviceLabel } from '@/lib/device'
  import { t, type Lang } from '@/lib/i18n'
  import { componentsByGroup, OSS_COMPONENTS, type OssGroup } from '@/lib/ossComponents'
  import { extractReadmeSection, renderReadmeMarkdown } from '@/lib/readme'
  import { formatBuild, RUNNING_VERSION } from '@/lib/updater'
  import { APP_VERSION } from '@/lib/version'
  import { useLanguageStore } from '@/stores/language'
  import { useThemeStore } from '@/stores/theme'

  const router = useRouter()
  const langStore = useLanguageStore()
  const theme = useThemeStore()

  const repo = 'https://github.com/Damianjiang/damian-chat'
  const appVersion = APP_VERSION
  const currentBuildVersion = RUNNING_VERSION
  const origin = typeof location !== 'undefined' ? location.origin : ''

  const langOptions: Array<{ value: Lang; label: string }> = [
    { value: 'zh', label: '简体中文' },
    { value: 'zhHant', label: '繁體中文' },
    { value: 'en', label: 'English' },
  ]

  const groupDefs: Array<{ key: OssGroup; icon: string }> = [
    { key: 'frontend', icon: 'mdi-monitor-dashboard' },
    { key: 'build', icon: 'mdi-hammer-wrench' },
    { key: 'backend', icon: 'mdi-server-outline' },
  ]
  const grouped = groupDefs.map(g => ({ ...g, items: componentsByGroup(g.key) }))

  const expanded = ref<Set<string>>(new Set())
  const allExpanded = computed(() => expanded.value.size === OSS_COMPONENTS.length)
  function isExpanded (id: string): boolean {
    return expanded.value.has(id)
  }
  function toggle (id: string) {
    const next = new Set(expanded.value)
    if (next.has(id)) next.delete(id)
    else next.add(id)
    expanded.value = next
  }
  function toggleAll () {
    expanded.value = allExpanded.value ? new Set() : new Set(OSS_COMPONENTS.map(c => c.id))
  }

  const readmeHtml = computed(() => {
    const section = extractReadmeSection(readmeRaw, langStore.lang)
    return renderReadmeMarkdown(section, repo)
  })

  function toggleTheme () {
    theme.setMode(theme.isDark ? 'light' : 'dark')
  }

  function goBack () {
    const state = window.history.state as { back?: unknown } | null
    const back = state && typeof state.back === 'string' ? state.back : ''
    if (back && back !== '/about') {
      router.back()
      return
    }
    if (getAccessToken()) router.replace({ name: 'settings' })
    else router.replace({ name: 'login' })
  }
</script>

<style scoped>
.about-page {
  min-height: 100dvh;
  padding: 0 !important;
  background: rgb(var(--v-theme-background));
  color: rgb(var(--v-theme-on-surface));
}

.about-shell {
  max-width: 920px;
  margin: 0 auto;
  padding: 0 16px 48px;
}

.about-topbar {
  position: sticky;
  top: 0;
  z-index: 10;
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 56px;
  background: rgba(var(--v-theme-background), 0.9);
  backdrop-filter: blur(12px);
}

.about-topbar__title {
  flex: 1;
  min-width: 0;
  font-size: 1.05rem;
  font-weight: 600;
}

.about-topbar__actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.about-btn-label {
  max-width: 88px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 0.8rem;
}

.about-hero,
.about-readme,
.oss-card {
  background: rgb(var(--v-theme-surface));
  border: 1px solid rgba(var(--v-theme-on-surface), 0.1);
  border-radius: 14px !important;
}

.about-hero {
  padding: 20px;
}

.about-hero__main {
  display: flex;
  align-items: center;
  gap: 14px;
}

.about-logo {
  width: 58px;
  height: 58px;
  border-radius: 14px;
  flex: none;
}

.about-hero__text {
  min-width: 0;
}

.about-name {
  margin: 0;
  font-size: 1.3rem;
  font-weight: 650;
  line-height: 1.3;
}

.about-desc {
  margin: 4px 0 0;
  font-size: 0.86rem;
  line-height: 1.5;
  color: rgba(var(--v-theme-on-surface), 0.64);
}

.about-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 8px;
}

.about-chip {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 0.72rem;
  line-height: 1.5;
  background: rgba(var(--v-theme-on-surface), 0.07);
  color: rgba(var(--v-theme-on-surface), 0.72);
}

.about-chip--primary {
  background: rgba(var(--v-theme-primary), 0.12);
  color: rgb(var(--v-theme-primary));
  font-weight: 600;
}

.about-facts {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 18px;
  margin-top: 18px;
  padding: 14px;
  border-radius: 10px;
  background: rgba(var(--v-theme-on-surface), 0.04);
}

.about-fact {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.about-fact__label {
  font-size: 0.72rem;
  color: rgba(var(--v-theme-on-surface), 0.55);
}

.about-fact__value {
  font-size: 0.82rem;
  font-weight: 500;
  word-break: break-all;
}

.about-links {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 14px;
}

.about-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 6px 11px;
  border-radius: 8px;
  font-size: 0.78rem;
  text-decoration: none;
  color: rgb(var(--v-theme-primary));
  background: rgba(var(--v-theme-primary), 0.08);
  transition: background 0.18s ease;
}

.about-link:hover {
  background: rgba(var(--v-theme-primary), 0.16);
}

.about-license {
  margin-top: 14px;
  font-size: 0.76rem;
  color: rgba(var(--v-theme-on-surface), 0.58);
}

.about-section {
  margin-top: 28px;
}

.about-section__head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 12px;
}

.about-section__title {
  margin: 0;
  font-size: 1.05rem;
  font-weight: 650;
}

.about-section__sub {
  margin: 3px 0 0;
  font-size: 0.78rem;
  line-height: 1.5;
  color: rgba(var(--v-theme-on-surface), 0.58);
}

.about-group {
  margin-top: 16px;
}

.about-group__head {
  display: flex;
  align-items: center;
  gap: 6px;
  margin-bottom: 8px;
  font-size: 0.8rem;
  font-weight: 600;
  color: rgba(var(--v-theme-on-surface), 0.72);
}

.about-group__count {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 20px;
  height: 18px;
  padding: 0 6px;
  border-radius: 999px;
  font-size: 0.68rem;
  background: rgba(var(--v-theme-on-surface), 0.08);
}

.oss-card {
  margin-bottom: 8px;
  overflow: hidden;
  transition: border-color 0.18s ease, box-shadow 0.18s ease;
}

.oss-card--open {
  border-color: rgba(var(--v-theme-primary), 0.38);
}

.oss-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  padding: 11px 14px;
  border: 0;
  background: transparent;
  color: inherit;
  font: inherit;
  text-align: left;
  cursor: pointer;
}

.oss-head:hover {
  background: rgba(var(--v-theme-on-surface), 0.035);
}

.oss-head__main {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 8px;
  min-width: 0;
}

.oss-name {
  font-size: 0.88rem;
  font-weight: 600;
  word-break: break-word;
}

.oss-ver,
.oss-license {
  padding: 1px 6px;
  border-radius: 5px;
  font-size: 0.68rem;
  line-height: 1.5;
  color: rgba(var(--v-theme-on-surface), 0.6);
  background: rgba(var(--v-theme-on-surface), 0.06);
}

.oss-license {
  color: rgb(var(--v-theme-primary));
  background: rgba(var(--v-theme-primary), 0.08);
}

.oss-chevron {
  flex: none;
  opacity: 0.55;
  transition: transform 0.22s ease, opacity 0.18s ease;
}

.oss-card--open .oss-chevron {
  transform: rotate(180deg);
  opacity: 0.9;
}

.oss-body {
  padding: 0 14px 13px;
}

.oss-desc {
  margin: 0 0 10px;
  font-size: 0.82rem;
  line-height: 1.65;
  color: rgba(var(--v-theme-on-surface), 0.72);
}

.oss-link {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 0.78rem;
  font-weight: 500;
  color: rgb(var(--v-theme-primary));
  text-decoration: none;
}

.oss-link:hover {
  text-decoration: underline;
}

.about-readme {
  padding: 6px 18px 16px;
}

.about-md {
  font-size: 0.86rem;
  line-height: 1.7;
  color: rgba(var(--v-theme-on-surface), 0.82);
  overflow-wrap: anywhere;
}

.about-md :deep(h3) {
  margin: 16px 0 6px;
  font-size: 1rem;
  font-weight: 650;
  color: rgb(var(--v-theme-on-surface));
}

.about-md :deep(h4) {
  margin: 14px 0 5px;
  font-size: 0.9rem;
  font-weight: 650;
  color: rgb(var(--v-theme-on-surface));
}

.about-md :deep(h5) {
  margin: 12px 0 4px;
  font-size: 0.86rem;
  font-weight: 600;
}

.about-md :deep(p) {
  margin: 8px 0;
}

.about-md :deep(ul) {
  margin: 8px 0;
  padding-left: 1.25em;
}

.about-md :deep(li) {
  margin: 4px 0;
}

.about-md :deep(a) {
  color: rgb(var(--v-theme-primary));
  text-decoration: none;
}

.about-md :deep(a:hover) {
  text-decoration: underline;
}

.about-md :deep(code) {
  padding: 1px 5px;
  border-radius: 4px;
  font-size: 0.84em;
  background: rgba(var(--v-theme-on-surface), 0.07);
}

.about-md :deep(pre) {
  margin: 10px 0;
  padding: 12px;
  border-radius: 8px;
  overflow-x: auto;
  background: rgba(var(--v-theme-on-surface), 0.06);
}

.about-md :deep(pre code) {
  padding: 0;
  background: none;
  font-size: 0.8rem;
  line-height: 1.55;
}

@media (max-width: 600px) {
  .about-shell {
    padding: 0 12px 36px;
  }

  .about-hero {
    padding: 16px;
  }

  .about-facts {
    grid-template-columns: minmax(0, 1fr);
  }

  .about-section__head {
    flex-direction: column;
  }

  .about-btn-label {
    display: none;
  }

  .about-readme {
    padding: 4px 14px 14px;
  }
}
</style>
