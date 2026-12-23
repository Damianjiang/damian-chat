<script setup lang="ts">

import { computed, markRaw, onMounted, reactive, ref, shallowRef, watch, type Component } from 'vue'
import { useDisplay, useLocale, useTheme } from 'vuetify'

import { adminChangePassword } from './api'
import { adminAuth, bootAuth, can, logoutAdmin } from './auth'
import { LOCALES, locale, setLocale, t, type Locale } from './i18n'
import { bindVuetifyTheme, setThemeMode, themeMode, type ThemeMode } from './theme'
import { showToast, toast, toastError } from './toast'

import LoginView from './components/LoginView.vue'

interface MenuItem {
  key: string
  titleKey: string
  icon: string
  sectionKey: string
}

const paneLoaders: Record<string, () => Promise<{ default: Component }>> = {
  overview: () => import('./pages/OverviewPane.vue'),
  users: () => import('./pages/UsersPane.vue'),
  security: () => import('./pages/SecurityPane.vue'),
  limits: () => import('./pages/LimitsPane.vue'),
  feedback: () => import('./pages/FeedbackPane.vue'),
  notices: () => import('./pages/NoticesPane.vue'),
  honeypot: () => import('./pages/HoneypotPane.vue'),
  assets: () => import('./pages/AssetsPane.vue'),
  logs: () => import('./pages/LogsPane.vue'),
  maintenance: () => import('./pages/MaintenancePane.vue'),
  admins: () => import('./pages/AdminsPane.vue'),
}

const menus: MenuItem[] = [
  { key: 'overview', titleKey: 'shell.nav.overview', icon: 'mdi-gauge', sectionKey: 'shell.navSection.main' },
  { key: 'users', titleKey: 'shell.nav.users', icon: 'mdi-account-multiple-outline', sectionKey: 'shell.navSection.manage' },
  { key: 'security', titleKey: 'shell.nav.security', icon: 'mdi-shield-check-outline', sectionKey: 'shell.navSection.manage' },
  { key: 'limits', titleKey: 'shell.nav.limits', icon: 'mdi-broom', sectionKey: 'shell.navSection.manage' },
  { key: 'feedback', titleKey: 'shell.nav.feedback', icon: 'mdi-comment-text-outline', sectionKey: 'shell.navSection.manage' },
  { key: 'notices', titleKey: 'shell.nav.notices', icon: 'mdi-bullhorn-outline', sectionKey: 'shell.navSection.manage' },
  { key: 'honeypot', titleKey: 'shell.nav.honeypot', icon: 'mdi-bug-outline', sectionKey: 'shell.navSection.manage' },
  { key: 'assets', titleKey: 'shell.nav.assets', icon: 'mdi-image-multiple-outline', sectionKey: 'shell.navSection.assets' },
  { key: 'logs', titleKey: 'shell.nav.logs', icon: 'mdi-console-line', sectionKey: 'shell.navSection.assets' },
  { key: 'maintenance', titleKey: 'maintenance.title', icon: 'mdi-database-cog-outline', sectionKey: 'shell.navSection.system' },
  { key: 'admins', titleKey: 'shell.nav.admins', icon: 'mdi-shield-account-outline', sectionKey: 'shell.navSection.system' },
]

const visibleMenus = computed(() => menus.filter(m => can(m.key)))

const menuGroups = computed(() => {
  const groups: Array<{ key: string; titleKey: string; items: MenuItem[] }> = []
  for (const m of visibleMenus.value) {
    let g = groups.find(x => x.key === m.sectionKey)
    if (!g) {
      g = { key: m.sectionKey, titleKey: m.sectionKey, items: [] }
      groups.push(g)
    }
    g.items.push(m)
  }
  return groups
})

const vuetifyTheme = useTheme()
bindVuetifyTheme(vuetifyTheme)

const { current: vuetifyLocale } = useLocale()
watch(locale, loc => {
  vuetifyLocale.value = loc === 'en' ? 'en' : loc === 'zh-Hant' ? 'zhHant' : 'zhHans'
  document.title = t('shell.title')
}, { immediate: true })

const { mobile } = useDisplay()

const current = ref('overview')
const renderedKey = ref('overview')
const loadedPanes = shallowRef<Record<string, Component>>({})
const paneLoading = ref(false)
const drawerOpen = ref(true)
const rail = ref(false)

const activeComponent = computed(() => loadedPanes.value[renderedKey.value] as Component)
const renderedReady = computed(() => Boolean(loadedPanes.value[renderedKey.value]))
// 与 Vuetify 官方内置过渡组件相同的类名与 Material 曲线
const paneTransition = ref<'fade-transition' | 'slide-x-transition' | 'slide-x-reverse-transition'>('fade-transition')

function setPaneTransition (fromKey: string, toKey: string): void {
  if (fromKey === toKey) return
  const fromIndex = visibleMenus.value.findIndex(m => m.key === fromKey)
  const toIndex = visibleMenus.value.findIndex(m => m.key === toKey)
  if (fromIndex < 0 || toIndex < 0 || fromIndex === toIndex) {
    paneTransition.value = 'fade-transition'
  } else if (toIndex > fromIndex) {
    paneTransition.value = 'slide-x-reverse-transition'
  } else {
    paneTransition.value = 'slide-x-transition'
  }
}

const panePromises: Record<string, Promise<Component>> = {}
let switchToken = 0

function ensurePaneLoaded (key: string): Promise<Component> {
  const cached = loadedPanes.value[key]
  if (cached) return Promise.resolve(cached)
  if (!panePromises[key]) {
    const loader = paneLoaders[key]
    if (!loader) return Promise.reject(new Error(`unknown pane: ${key}`))
    panePromises[key] = loader().then(mod => {
      const comp = markRaw(mod.default)
      loadedPanes.value = { ...loadedPanes.value, [key]: comp }
      return comp
    }).catch(err => {
      delete panePromises[key]
      throw err
    })
  }
  return panePromises[key]
}

function prefetchPane (key: string): void {
  if (!loadedPanes.value[key]) void ensurePaneLoaded(key).catch(() => {})
}

async function showPane (key: string): Promise<void> {
  const token = ++switchToken
  if (loadedPanes.value[key]) {
    paneLoading.value = false
    setPaneTransition(renderedKey.value, key)
    renderedKey.value = key
    return
  }
  paneLoading.value = true
  try {
    await ensurePaneLoaded(key)
    if (token !== switchToken) return
    setPaneTransition(renderedKey.value, key)
    renderedKey.value = key
    paneLoading.value = false
  } catch {
    if (token !== switchToken) return
    paneLoading.value = false
    if (current.value === key) current.value = renderedKey.value
    showToast(t('common.loadFailed'), 'error')
  }
}

const themeOptions: Array<{ value: ThemeMode; titleKey: string; icon: string }> = [
  { value: 'system', titleKey: 'shell.theme.system', icon: 'mdi-theme-light-dark' },
  { value: 'light', titleKey: 'shell.theme.light', icon: 'mdi-white-balance-sunny' },
  { value: 'dark', titleKey: 'shell.theme.dark', icon: 'mdi-weather-night' },
]

const currentThemeIcon = computed(() => {
  if (themeMode.value === 'light') return 'mdi-white-balance-sunny'
  if (themeMode.value === 'dark') return 'mdi-weather-night'
  return 'mdi-theme-light-dark'
})

function onPickTheme (mode: ThemeMode): void {
  setThemeMode(mode)
}

function onPickLocale (loc: Locale): void {
  setLocale(loc)
}

const currentLangShort = computed(() => LOCALES.find(l => l.value === locale.value)?.short ?? '')

const account = computed(() => adminAuth.account)
const accountName = computed(() => account.value?.nickname || account.value?.username || '')
const accountInitial = computed(() => (accountName.value.trim().slice(0, 1) || 'A').toUpperCase())
const roleLabel = computed(() => account.value ? t(account.value.role === 'owner' ? 'shell.role.owner' : 'shell.role.sub') : '')

function toggleNav (): void {
  if (mobile.value) {
    drawerOpen.value = !drawerOpen.value
  } else {
    rail.value = !rail.value
  }
}

function onSelect (key: string): void {
  if (mobile.value) drawerOpen.value = false
  if (current.value === key && renderedKey.value === key) return
  current.value = key
  void showPane(key)
}

watch(visibleMenus, (list) => {
  const first = list[0]
  if (!list.some(m => m.key === current.value) && first) {
    current.value = first.key
    void showPane(first.key)
  }
})

watch(() => adminAuth.state, (state) => {
  if (state !== 'authed') return
  void showPane(current.value)
  window.setTimeout(() => {
    for (const m of visibleMenus.value) prefetchPane(m.key)
  }, 350)
}, { immediate: true })

onMounted(() => {
  prefetchPane('overview')
})

const pwdOpen = ref(false)
const pwdBusy = ref(false)
const pwdForm = reactive({ current: '', next: '', confirm: '' })
const pwdError = ref('')

function openPasswordDialog (): void {
  pwdForm.current = ''
  pwdForm.next = ''
  pwdForm.confirm = ''
  pwdError.value = ''
  pwdOpen.value = true
}

async function submitPassword (): Promise<void> {
  if (pwdBusy.value) return
  pwdError.value = ''
  if (!pwdForm.current || !pwdForm.next) {
    pwdError.value = t('common.password.required')
    return
  }
  if (pwdForm.next !== pwdForm.confirm) {
    pwdError.value = t('common.password.mismatch')
    return
  }
  pwdBusy.value = true
  try {
    await adminChangePassword({ currentPassword: pwdForm.current, newPassword: pwdForm.next })
    pwdOpen.value = false
    showToast(t('common.password.done'), 'success')
  } catch (err) {
    pwdError.value = err instanceof Error ? err.message : String(err)
  } finally {
    pwdBusy.value = false
  }
}

async function doLogout (): Promise<void> {
  await logoutAdmin()
  current.value = 'overview'
  showToast(t('login.logoutDone'), 'info')
}

watch(mobile, (isMobile) => {
  if (isMobile) {
    drawerOpen.value = false
    rail.value = false
  } else {
    drawerOpen.value = true
  }
}, { immediate: true })

void bootAuth()
</script>

<template>
  <v-app>
    <LoginView v-if="adminAuth.state !== 'authed'" />

    <template v-else>
      <v-app-bar flat color="surface">
        <v-app-bar-nav-icon :aria-label="t('shell.toggleNav')" :title="t('shell.toggleNav')" @click="toggleNav" />
        <v-app-bar-title>
          <div class="d-flex align-center ga-2">
            <v-icon color="primary" icon="mdi-chat-processing-outline" size="24" />
            <span class="text-subtitle-1 font-weight-medium">{{ t('shell.title') }}</span>
          </div>
        </v-app-bar-title>
        <v-spacer />

        <v-menu location="bottom end">
          <template #activator="{ props }">
            <v-btn
              v-bind="props"
              icon
              variant="text"
              size="small"
              :aria-label="t('shell.theme.label')"
              :title="t('shell.theme.current', { name: t(`shell.theme.${themeMode}`) })"
            >
              <v-icon :icon="currentThemeIcon" size="20" />
            </v-btn>
          </template>
          <v-list density="comfortable" min-width="170">
            <v-list-item
              v-for="opt in themeOptions"
              :key="opt.value"
              :active="themeMode === opt.value"
              :prepend-icon="opt.icon"
              :title="t(opt.titleKey)"
              active-color="primary"
              @click="onPickTheme(opt.value)"
            />
          </v-list>
        </v-menu>

        <v-menu location="bottom end">
          <template #activator="{ props }">
            <v-btn
              v-bind="props"
              variant="text"
              size="small"
              :aria-label="t('shell.lang.menu')"
              :title="t('shell.lang.menu')"
            >
              <v-icon icon="mdi-translate" size="20" />
              <span class="text-caption ml-1 d-none d-sm-inline">{{ currentLangShort }}</span>
            </v-btn>
          </template>
          <v-list density="comfortable" min-width="180">
            <v-list-item
              v-for="loc in LOCALES"
              :key="loc.value"
              :active="locale === loc.value"
              :title="loc.label"
              :prepend-icon="locale === loc.value ? 'mdi-check-circle' : 'mdi-circle-outline'"
              active-color="primary"
              @click="onPickLocale(loc.value)"
            />
          </v-list>
        </v-menu>

        <v-menu v-if="account" location="bottom end">
          <template #activator="{ props }">
            <v-btn
              v-bind="props"
              variant="text"
              class="text-none px-2"
              :aria-label="t('shell.account.menu')"
              :title="accountName"
            >
              <v-avatar size="30" color="primary" variant="tonal">
                <span class="text-caption font-weight-medium">{{ accountInitial }}</span>
              </v-avatar>
              <span class="text-body-2 ml-2 d-none d-sm-inline">{{ accountName }}</span>
            </v-btn>
          </template>
          <v-list density="comfortable" min-width="230">
            <v-list-item>
              <v-list-item-title class="font-weight-medium">{{ accountName }}</v-list-item-title>
              <v-list-item-subtitle>
                {{ t('common.userMenu.signedIn') }}: {{ account.username }} · {{ roleLabel }}
              </v-list-item-subtitle>
            </v-list-item>
            <v-divider class="my-1" />
            <v-list-item
              prepend-icon="mdi-key-variant"
              :title="t('shell.account.password')"
              active-color="primary"
              @click="openPasswordDialog"
            />
            <v-list-item
              prepend-icon="mdi-logout-variant"
              :title="t('shell.account.logout')"
              base-color="error"
              @click="doLogout"
            />
          </v-list>
        </v-menu>
      </v-app-bar>

      <v-navigation-drawer
        v-model="drawerOpen"
        :temporary="mobile"
        :permanent="!mobile"
        :rail="!mobile && rail"
        :width="232"
        :rail-width="72"
      >
        <v-list nav density="comfortable">
          <template v-for="group in menuGroups" :key="group.key">
            <v-list-subheader v-if="!rail || mobile">{{ t(group.titleKey) }}</v-list-subheader>
            <v-list-item
              v-for="m in group.items"
              :key="m.key"
              :active="current === m.key"
              :prepend-icon="m.icon"
              :aria-label="t(m.titleKey)"
              active-color="primary"
              rounded="lg"
              @pointerenter="prefetchPane(m.key)"
              @focus="prefetchPane(m.key)"
              @click="onSelect(m.key)"
            >
              <template #title>
                <v-fade-transition>
                  <span v-if="!rail || mobile" class="text-truncate">{{ t(m.titleKey) }}</span>
                </v-fade-transition>
              </template>
            </v-list-item>
          </template>
        </v-list>
      </v-navigation-drawer>

      <v-main>
        <v-progress-linear v-if="paneLoading" color="primary" indeterminate />
        <v-container fluid class="pa-4 pa-md-6">
          <Transition :name="paneTransition" mode="out-in" appear>
            <component
              :is="activeComponent"
              v-if="renderedReady"
              :key="renderedKey"
            />
            <v-sheet v-else key="__pane-loading" color="transparent" class="d-flex flex-column align-center justify-center ga-3 py-12">
              <v-progress-circular indeterminate color="primary" size="34" width="3" />
              <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
            </v-sheet>
          </Transition>
        </v-container>
      </v-main>

      <v-dialog v-model="pwdOpen" max-width="440px">
        <v-card>
          <v-card-title class="text-h6">{{ t('common.password.title') }}</v-card-title>
          <v-card-text>
            <v-alert v-if="pwdError" type="error" variant="tonal" density="compact" class="mb-4">
              {{ pwdError }}
            </v-alert>
            <div class="text-caption text-medium-emphasis mb-4">{{ t('common.password.hint') }}</div>
            <v-text-field
              v-model="pwdForm.current"
              :label="t('common.password.current')"
              type="password"
              autocomplete="current-password"
              class="mb-2"
            />
            <v-text-field
              v-model="pwdForm.next"
              :label="t('common.password.new')"
              type="password"
              autocomplete="new-password"
              class="mb-2"
            />
            <v-text-field
              v-model="pwdForm.confirm"
              :label="t('common.password.confirm')"
              type="password"
              autocomplete="new-password"
            />
          </v-card-text>
          <v-card-actions>
            <v-btn variant="text" :disabled="pwdBusy" @click="pwdOpen = false">{{ t('common.cancel') }}</v-btn>
            <v-spacer />
            <v-btn color="primary" variant="flat" :loading="pwdBusy" @click="submitPassword">{{ t('common.confirm') }}</v-btn>
          </v-card-actions>
        </v-card>
      </v-dialog>

      <v-snackbar
        v-model="toast.show"
        :color="toast.color"
        :timeout="toast.timeout"
        location="bottom"
      >
        <div class="d-flex align-center ga-2">
          <v-icon
            :icon="toast.color === 'error' ? 'mdi-alert-circle-outline' : toast.color === 'warning' ? 'mdi-alert-outline' : 'mdi-check-circle-outline'"
            size="18"
          />
          <span>{{ toast.text }}</span>
        </div>
        <template #actions>
          <v-btn variant="text" size="small" @click="toast.show = false">{{ t('common.close') }}</v-btn>
        </template>
      </v-snackbar>
    </template>
  </v-app>
</template>
<style>
.v-card--variant-outlined,
.v-sheet--border {
  border: none !important;
}

.v-table > .v-table__wrapper > table,
.v-table > .v-table__wrapper > table > thead > tr > th,
.v-table > .v-table__wrapper > table > tbody > tr > td {
  border: none !important;
}
</style>