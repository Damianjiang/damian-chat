<template>
  <v-sheet class="wx-about-root bg-background d-flex flex-column overflow-hidden" color="background" style="height: 100dvh">
    <v-toolbar flat border="b" color="surface" density="compact">
      <v-btn icon="mdi-arrow-left" variant="text" :aria-label="t('about.back')" :title="t('about.back')" @click="goBack" />
      <v-toolbar-title class="text-subtitle-1 font-weight-medium">{{ t('about.title') }}</v-toolbar-title>
      <v-spacer />
      <v-menu location="bottom end">
        <template #activator="{ props }">
          <v-btn v-bind="props" size="small" variant="tonal" class="mr-1">
            <v-icon class="mr-1" icon="mdi-web" size="18" />
            <span class="text-body-2">{{ langStore.langLabel }}</span>
          </v-btn>
        </template>
        <v-list density="compact" lines="one" nav min-width="168">
          <v-list-item
            v-for="opt in langOptions"
            :key="opt.value"
            :active="langStore.lang === opt.value"
            active-color="primary"
            @click="langStore.setLang(opt.value)"
          >
            <v-list-item-title>{{ opt.label }}</v-list-item-title>
          </v-list-item>
        </v-list>
      </v-menu>
      <v-btn
        icon
        size="small"
        variant="tonal"
        class="mr-2"
        :aria-label="t('about.theme')"
        :title="t('about.theme')"
        @click="toggleTheme"
      >
        <v-icon :icon="theme.isDark ? 'mdi-weather-sunny' : 'mdi-weather-night'" size="18" />
      </v-btn>
    </v-toolbar>

    <div class="flex-grow-1 overflow-y-auto wx-about-scroll">
    <v-container style="max-width: 920px" class="py-6">
      <v-card variant="outlined" rounded="lg" class="mb-4">
        <v-card-text class="d-flex flex-column flex-sm-row align-center ga-4">
          <v-avatar size="76" rounded="lg">
            <v-img :alt="siteName || t('about.systemName')" src="/icon-192.png" cover />
          </v-avatar>
          <div class="flex-grow-1 text-center text-sm-left">
            <div class="text-h6 font-weight-medium">{{ siteName || t('about.systemName') }}</div>
            <p class="text-body-2 text-medium-emphasis my-1">{{ t('about.desc') }}</p>
            <div class="d-flex flex-wrap justify-center justify-sm-start ga-2">
              <v-chip size="small" color="primary" variant="tonal">v{{ appVersion }}</v-chip>
              <v-chip size="small" variant="tonal">{{ formatBuild(currentBuildVersion) }}</v-chip>
            </div>
          </div>
        </v-card-text>
        <v-divider />
        <v-card-text>
          <v-row dense>
            <v-col cols="12" sm="4">
              <div class="text-caption text-medium-emphasis">{{ t('about.device') }}</div>
              <div class="text-body-2">{{ deviceLabel(deviceKind) }}</div>
            </v-col>
            <v-col cols="12" sm="4">
              <div class="text-caption text-medium-emphasis">{{ t('about.stack') }}</div>
              <div class="text-body-2">Vue 3 · Vuetify 4 · Go</div>
            </v-col>
            <v-col cols="12" sm="4">
              <div class="text-caption text-medium-emphasis">{{ t('about.serverAddr') }}</div>
              <div class="text-body-2 text-truncate">{{ origin }}</div>
            </v-col>
          </v-row>
        </v-card-text>
        <v-divider />
        <v-card-actions class="flex-wrap ga-2 pa-4">
          <v-btn :href="repo" rel="noopener noreferrer" target="_blank" prepend-icon="mdi-github" size="small" variant="text">{{ t('about.github') }}</v-btn>
          <v-btn :href="`${repo}/releases`" rel="noopener noreferrer" target="_blank" prepend-icon="mdi-tag-outline" size="small" variant="text">{{ t('about.releases') }}</v-btn>
          <v-btn :href="`${repo}/issues`" rel="noopener noreferrer" target="_blank" prepend-icon="mdi-bug-outline" size="small" variant="text">{{ t('about.issues') }}</v-btn>
        </v-card-actions>
        <v-card-text class="text-caption text-medium-emphasis pt-0">{{ t('about.license') }}</v-card-text>
      </v-card>

      <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-3">
        <div>
          <div class="text-subtitle-1 font-weight-medium">{{ t('about.oss.title') }}</div>
          <div class="text-body-2 text-medium-emphasis">{{ t('about.oss.subtitle') }}</div>
        </div>
        <v-btn
          density="comfortable"
          size="small"
          variant="tonal"
          :prepend-icon="allExpanded ? 'mdi-unfold-less-horizontal' : 'mdi-unfold-more-horizontal'"
          @click="toggleAll"
        >
          {{ allExpanded ? t('about.oss.collapseAll') : t('about.oss.expandAll') }}
        </v-btn>
      </div>

      <div v-for="group in visibleGroups" :key="group.key" class="mb-4 wx-about-group">
        <div class="d-flex align-center ga-2 mb-2">
          <v-icon :icon="group.icon" size="18" />
          <span class="text-subtitle-2 font-weight-medium">{{ t(`about.group.${group.key}`) }}</span>
          <v-chip size="x-small" variant="tonal">{{ group.items.length }}</v-chip>
        </div>

        <v-card v-for="item in group.items" :key="item.id" variant="outlined" rounded="lg" class="mb-2">
          <v-list-item
            :aria-expanded="isExpanded(item.id)"
            :aria-controls="`oss-body-${item.id}`"
            :append-icon="isExpanded(item.id) ? 'mdi-chevron-up' : 'mdi-chevron-down'"
            @click="toggle(item.id)"
          >
            <template #title>
              <div class="d-flex flex-wrap align-center ga-2">
                <span class="text-body-1 font-weight-medium">{{ item.name }}</span>
                <v-chip size="x-small" variant="tonal">{{ item.version }}</v-chip>
                <v-chip size="x-small" variant="tonal" color="secondary">{{ item.license }}</v-chip>
              </div>
            </template>
          </v-list-item>
          <v-expand-transition>
            <div v-if="isExpanded(item.id)" :id="`oss-body-${item.id}`">
              <v-divider />
              <v-card-text>
                <p class="text-body-2">{{ item.desc[langStore.lang] }}</p>
                <v-btn :href="item.repo" rel="noopener noreferrer" target="_blank" prepend-icon="mdi-github" append-icon="mdi-open-in-new" size="small" variant="text">
                  {{ t('about.oss.source') }}
                </v-btn>
              </v-card-text>
            </div>
          </v-expand-transition>
        </v-card>
      </div>

      <div class="mb-3">
        <div class="text-subtitle-1 font-weight-medium">{{ t('about.readme.title') }}</div>
        <div class="text-body-2 text-medium-emphasis">{{ t('about.readme.subtitle') }}</div>
      </div>
      <v-card variant="outlined" rounded="lg" class="wx-about-readme">
        <v-card-text>
          <div v-html="readmeHtml" />
        </v-card-text>
      </v-card>
    </v-container>
    </div>
  </v-sheet>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import readmeRaw from 'virtual:readme'
  import { api, getAccessToken } from '@/lib/api'
  import { deviceKind, deviceLabel } from '@/lib/device'
  import { t, type Lang } from '@/lib/i18n'
  import { componentsByGroup, OSS_COMPONENTS, type OssGroup } from '@/lib/ossComponents'
  import { extractReadmeSection, renderReadmeMarkdown } from '@/lib/readme'
  import { formatBuild, RUNNING_VERSION } from '@/lib/updater'
  import { setSiteName, siteName } from '@/lib/site'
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

  const INITIAL_ITEMS = 8
  const visibleCount = ref(INITIAL_ITEMS)
  const allVisible = computed(() => visibleCount.value >= OSS_COMPONENTS.length)
  const visibleGroups = computed(() => {
    let left = visibleCount.value
    const out: typeof grouped = []
    for (const g of grouped) {
      if (left <= 0) break
      const items = g.items.slice(0, left)
      out.push({ ...g, items })
      left -= items.length
    }
    return out
  })
  let fillTimer: number | undefined
  function fillRest (): void {
    if (allVisible.value) return
    visibleCount.value = Math.min(OSS_COMPONENTS.length, visibleCount.value + INITIAL_ITEMS)
    if (!allVisible.value) fillTimer = window.setTimeout(fillRest, 60)
  }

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
    if (allExpanded.value) {
      expanded.value = new Set()
      return
    }
    if (fillTimer !== undefined) {
      clearTimeout(fillTimer)
      fillTimer = undefined
    }
    visibleCount.value = OSS_COMPONENTS.length
    expanded.value = new Set(OSS_COMPONENTS.map(c => c.id))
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

  onMounted(() => {
    fillTimer = window.setTimeout(fillRest, 120)
    void api.get('/auth/policy', { timeout: 5000 })
      .then(res => { if (res.data?.siteName) setSiteName(res.data.siteName) })
      .catch(() => {})
  })

  onBeforeUnmount(() => {
    if (fillTimer !== undefined) clearTimeout(fillTimer)
  })
</script>

<style scoped>
.wx-about-scroll {
  -webkit-overflow-scrolling: touch;
  overscroll-behavior: contain;
}
.wx-about-group,
.wx-about-readme {
  content-visibility: auto;
  contain-intrinsic-size: auto 220px;
}
</style>
