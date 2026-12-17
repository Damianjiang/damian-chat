<script setup lang="ts">

import { computed, markRaw, onMounted, reactive, ref, shallowRef, watch, type Component } from 'vue'
import { useDisplay, useLocale, useTheme } from 'vuetify'

import { adminChangePassword } from './api'
import { adminAuth, bootAuth, can, logoutAdmin } from './auth'
import { LOCALES, locale, setLocale, t, type Locale } from './i18n'
import { bindVuetifyTheme, setThemeMode, themeMode, type ThemeMode } from './theme'
import { showToast, toast, toastError } from './toast'

import BrandMark from './components/BrandMark.vue'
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
    renderedKey.value = key
    return
  }
  paneLoading.value = true
  try {
    await ensurePaneLoaded(key)
    if (token !== switchToken) return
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
    <v-app-bar flat :height="56" class="admin-bar" :elevation="0">
      <v-app-bar-nav-icon :aria-label="t('shell.toggleNav')" :title="t('shell.toggleNav')" @click="toggleNav" />

      <div class="brand">
        <div class="brand-logo">
          <BrandMark :size="24" />
        </div>
        <div class="brand-text">
          <div class="brand-title">{{ t('shell.title') }}</div>
        </div>
      </div>

      <div class="bar-actions">

        <v-menu location="bottom end" offset="6">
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
          <v-list density="comfortable" min-width="170" rounded="lg" class="admin-menu">
            <v-list-item
              v-for="opt in themeOptions"
              :key="opt.value"
              :active="themeMode === opt.value"
              :prepend-icon="opt.icon"
              :title="t(opt.titleKey)"
              color="primary"
              rounded="lg"
              @click="onPickTheme(opt.value)"
            />
          </v-list>
        </v-menu>

        <v-menu location="bottom end" offset="6">
          <template #activator="{ props }">
            <v-btn
              v-bind="props"
              variant="text"
              size="small"
              class="lang-btn"
              :aria-label="t('shell.lang.menu')"
              :title="t('shell.lang.menu')"
            >
              <v-icon icon="mdi-translate" size="20" />
              <span class="lang-btn__label d-none d-sm-inline">{{ currentLangShort }}</span>
            </v-btn>
          </template>
          <v-list density="comfortable" min-width="180" rounded="lg" class="admin-menu">
            <v-list-item
              v-for="loc in LOCALES"
              :key="loc.value"
              :active="locale === loc.value"
              :title="loc.label"
              :prepend-icon="locale === loc.value ? 'mdi-check-circle' : 'mdi-circle-outline'"
              color="primary"
              rounded="lg"
              @click="onPickLocale(loc.value)"
            />
          </v-list>
        </v-menu>

        <v-menu v-if="account" location="bottom end" offset="6">
          <template #activator="{ props }">
            <button
              v-bind="props"
              type="button"
              class="account-btn"
              :aria-label="t('shell.account.menu')"
              :title="accountName"
            >
              <span class="account-avatar">{{ accountInitial }}</span>
              <span class="account-name d-none d-sm-inline">{{ accountName }}</span>
            </button>
          </template>
          <v-list density="comfortable" min-width="230" rounded="lg" class="admin-menu">
            <div class="account-pop">
              <div class="account-pop__name">{{ accountName }}</div>
              <div class="account-pop__sub">
                <span>{{ t('common.userMenu.signedIn') }}: {{ account.username }}</span>
                <span>· {{ roleLabel }}</span>
              </div>
            </div>
            <v-divider class="mb-1" />
            <v-list-item
              prepend-icon="mdi-key-variant"
              :title="t('shell.account.password')"
              color="primary"
              rounded="lg"
              @click="openPasswordDialog"
            />
            <v-list-item
              prepend-icon="mdi-logout-variant"
              :title="t('shell.account.logout')"
              color="error"
              rounded="lg"
              @click="doLogout"
            />
          </v-list>
        </v-menu>
      </div>
    </v-app-bar>

    <Transition name="admin-progress">
      <div v-if="paneLoading" class="pane-progress" aria-hidden="true">
        <span class="pane-progress__bar" />
      </div>
    </Transition>

    <v-navigation-drawer
      v-model="drawerOpen"
      :temporary="mobile"
      :permanent="!mobile"
      :rail="!mobile && rail"
      :width="232"
      :rail-width="66"
      class="admin-drawer"
    >
      <v-list nav density="comfortable" class="py-2">
        <template v-for="group in menuGroups" :key="group.key">
          <div v-if="!rail || mobile" class="drawer-section">{{ t(group.titleKey) }}</div>
          <v-list-item
            v-for="m in group.items"
            :key="m.key"
            :active="current === m.key"
            :prepend-icon="m.icon"
            :title="rail && !mobile ? undefined : t(m.titleKey)"
            :aria-label="t(m.titleKey)"
            class="nav-item"
            :class="{ 'nav-item--active': current === m.key }"
            @pointerenter="prefetchPane(m.key)"
            @focus="prefetchPane(m.key)"
            @click="onSelect(m.key)"
          />
        </template>
      </v-list>
    </v-navigation-drawer>

    <v-main class="admin-main">
      <div class="admin-container">
        <Transition name="admin-page" mode="out-in" appear>
          <component
            :is="activeComponent"
            v-if="renderedReady"
            :key="renderedKey"
          />
          <div v-else key="__pane-loading" class="boot-block">
            <v-progress-circular indeterminate color="primary" size="34" width="3" />
            <span>{{ t('common.loading') }}</span>
          </div>
        </Transition>
      </div>
    </v-main>

    <v-dialog v-model="pwdOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('common.password.title') }}</v-card-title>
        <v-card-text>
          <v-alert v-if="pwdError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ pwdError }}
          </v-alert>
          <div class="form-hint mb-3">{{ t('common.password.hint') }}</div>
          <v-text-field
            v-model="pwdForm.current"
            :label="t('common.password.current')"
            type="password"
            autocomplete="current-password"
            class="mb-1"
          />
          <v-text-field
            v-model="pwdForm.next"
            :label="t('common.password.new')"
            type="password"
            autocomplete="new-password"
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
          <v-btn color="primary" :loading="pwdBusy" @click="submitPassword">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-snackbar
      v-model="toast.show"
      :color="toast.color"
      :timeout="toast.timeout"
      location="bottom"
      rounded="lg"
      class="admin-snackbar"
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

<style scoped>
.lang-btn__label {
  margin-left: 4px;
  font-size: 0.78rem;
  font-weight: 600;
}

.admin-menu {
  border: 1px solid rgba(var(--v-theme-border), 0.8);
}

.account-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  margin-left: 4px;
  padding: 0 6px 0 3px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  color: rgb(var(--v-theme-on-surface));
  cursor: pointer;
  transition: background-color 0.16s ease, transform 0.16s var(--admin-ease);
}

.account-btn:hover {
  background: rgba(var(--v-theme-on-surface), 0.06);
  transform: translateY(-1px);
}

.account-btn:active {
  transform: scale(0.97);
}

.account-avatar {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: 0.74rem;
  font-weight: 600;
  color: rgb(var(--v-theme-on-surface-variant));
  background: rgba(var(--v-theme-on-surface), 0.08);
}

.account-name {
  font-size: 0.8rem;
  font-weight: 500;
  max-width: 120px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.account-pop {
  padding: 8px 14px 10px;
}

.account-pop__name {
  font-size: 0.88rem;
  font-weight: 600;
}

.account-pop__sub {
  margin-top: 2px;
  font-size: 0.72rem;
  color: rgba(var(--v-theme-on-surface), 0.6);
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

@media (max-width: 600px) {
  .account-btn {
    margin-left: 0;
    padding: 0 3px;
  }
}
</style>
