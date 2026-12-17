<script setup lang="ts">

import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'

import { fetchAdminCaptcha } from '../api'
import { adminAuth, loginAdmin, bootAuth } from '../auth'
import { LOCALES, locale, setLocale, t, type Locale } from '../i18n'
import { bindVuetifyTheme, setThemeMode, themeMode, type ThemeMode } from '../theme'
import { showToast } from '../toast'
import { useTheme } from 'vuetify'

const vuetifyTheme = useTheme()
bindVuetifyTheme(vuetifyTheme)

const isSetup = computed(() => adminAuth.state === 'setup')
const isOffline = computed(() => adminAuth.state === 'offline')

const form = reactive({
  username: '',
  password: '',
})
const captchaCode = ref('')
const captchaId = ref('')
const captchaImg = ref('')
const captchaLoading = ref(false)
const captchaFailed = ref(false)
const captchaInput = ref<{ focus: () => void } | null>(null)
const usernameInput = ref<{ focus: () => void } | null>(null)

const busy = ref(false)
const bootBusy = ref(false)
const errorText = ref('')
const capsLock = ref(false)
const showPass = ref(false)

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
const currentLangShort = computed(() => LOCALES.find(l => l.value === locale.value)?.short ?? '')

async function loadCaptcha (): Promise<void> {
  captchaLoading.value = true
  captchaFailed.value = false
  try {
    const res = await fetchAdminCaptcha()
    captchaId.value = res.id
    captchaImg.value = res.image
    captchaCode.value = ''
  } catch {
    captchaFailed.value = true
    captchaId.value = ''
    captchaImg.value = ''
  } finally {
    captchaLoading.value = false
  }
}

function onPasswordKey (e: KeyboardEvent): void {
  capsLock.value = typeof e.getModifierState === 'function' && e.getModifierState('CapsLock')
}

function validate (): string {
  const username = form.username.trim()
  if (!username) return t('login.usernameRequired')
  if (!form.password) return t('login.passwordRequired')
  if (!captchaId.value) return t('login.captchaFailed')
  if (!captchaCode.value.trim()) return t('login.captchaRequired')
  return ''
}

async function submit (): Promise<void> {
  if (busy.value || isSetup.value) return
  errorText.value = ''
  const invalid = validate()
  if (invalid) {
    errorText.value = invalid
    return
  }
  busy.value = true
  try {
    const payload = {
      username: form.username.trim(),
      password: form.password,
      captchaId: captchaId.value,
      captcha: captchaCode.value.trim(),
    }
    await loginAdmin(payload)
    showToast(t('login.success'), 'success')
  } catch (err) {
    errorText.value = err instanceof Error ? err.message : String(err)
    // 验证码一次性：失败后立即换新
    await loadCaptcha()
    await nextTick()
    captchaInput.value?.focus()
  } finally {
    busy.value = false
  }
}

function onPickLocale (loc: Locale): void {
  setLocale(loc)
}

function onPickTheme (mode: ThemeMode): void {
  setThemeMode(mode)
}

async function retryBoot (): Promise<void> {
  if (bootBusy.value) return
  bootBusy.value = true
  try {
    await bootAuth()
  } finally {
    bootBusy.value = false
  }
}

watch(() => adminAuth.state, (st) => {
  if (st === 'login') {
    errorText.value = ''
    void loadCaptcha()
    nextTick(() => { usernameInput.value?.focus() })
  }
}, { immediate: true })

onMounted(() => {
  if (!captchaId.value && !captchaLoading.value && adminAuth.state === 'login') {
    void loadCaptcha()
  }
})
</script>

<template>
  <v-sheet color="background" class="min-vh-100 d-flex align-center justify-center pa-4">
    <div class="position-fixed top-0 right-0 pa-2 d-flex align-center ga-1" style="z-index: 2">
      <v-menu location="bottom end">
        <template #activator="{ props }">
          <v-btn v-bind="props" icon variant="text" size="small" :aria-label="t('shell.theme.label')">
            <v-icon :icon="currentThemeIcon" size="22" />
          </v-btn>
        </template>
        <v-list density="comfortable" min-width="150">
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
          <v-btn v-bind="props" variant="text" size="small" :aria-label="t('shell.lang.menu')">
            <v-icon icon="mdi-translate" size="18" />
            <span class="text-caption ml-1">{{ currentLangShort }}</span>
          </v-btn>
        </template>
        <v-list density="comfortable" min-width="160">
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
    </div>

    <v-fade-transition mode="out-in" appear>
    <v-card v-if="isOffline" max-width="400" width="100%" elevation="2" rounded="lg">
      <v-card-text class="pa-6">
        <div class="d-flex align-center ga-2 mb-4">
          <v-icon color="error" icon="mdi-lan-disconnect" size="28" />
          <span class="text-h6">{{ t('shell.title') }}</span>
        </div>
        <div class="text-subtitle-1 font-weight-medium mb-2">{{ t('login.offlineTitle') }}</div>
        <p class="text-body-2 text-medium-emphasis mb-4">{{ t('login.offlineDesc') }}</p>
        <v-alert type="error" variant="tonal" density="compact" class="mb-4" role="alert">
          {{ adminAuth.detail || t('shell.auth.offlineFallback') }}
        </v-alert>
        <v-btn color="primary" size="large" block :loading="bootBusy" :disabled="bootBusy" @click="retryBoot">
          {{ t('login.retry') }}
        </v-btn>
      </v-card-text>
    </v-card>

    <v-card v-else-if="isSetup" max-width="400" width="100%" elevation="2" rounded="lg">
      <v-card-text class="pa-6">
        <div class="d-flex align-center ga-2 mb-4">
          <v-icon color="primary" icon="mdi-chat-processing-outline" size="28" />
          <span class="text-h6">{{ t('shell.title') }}</span>
        </div>
        <div class="text-subtitle-1 font-weight-medium mb-2">{{ t('login.setupTitle') }}</div>
        <p class="text-body-2 text-medium-emphasis mb-2">{{ t('login.setupSubtitle') }}</p>
        <p class="text-body-2 text-medium-emphasis mb-4">{{ t('login.setupGuiHint') }}</p>
        <v-btn color="primary" size="large" block :loading="bootBusy" :disabled="bootBusy" @click="retryBoot">
          {{ t('login.setupRefresh') }}
        </v-btn>
      </v-card-text>
    </v-card>

    <v-card v-else max-width="400" width="100%" elevation="2" rounded="lg">
      <v-card-text class="pa-6">
        <div class="d-flex align-center ga-2 mb-4">
          <v-icon color="primary" icon="mdi-chat-processing-outline" size="28" />
          <span class="text-h6">{{ t('shell.title') }}</span>
        </div>

        <v-alert v-if="errorText" type="error" variant="tonal" density="compact" class="mb-4" role="alert">
          {{ errorText }}
        </v-alert>

        <form autocomplete="off" @submit.prevent="submit">
          <v-text-field
            ref="usernameInput"
            v-model="form.username"
            :label="t('login.username')"
            autocomplete="username"
            autocapitalize="off"
            spellcheck="false"
            :disabled="busy"
            class="mb-2"
          />
          <v-text-field
            v-model="form.password"
            :label="t('login.password')"
            :hint="capsLock ? t('login.capsLock') : undefined"
            :type="showPass ? 'text' : 'password'"
            :append-inner-icon="showPass ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
            autocomplete="current-password"
            :disabled="busy"
            class="mb-2"
            @keyup="onPasswordKey"
            @keydown="onPasswordKey"
            @click:append-inner="showPass = !showPass"
          />

          <div class="d-flex ga-2 align-start mb-4">
            <v-text-field
              ref="captchaInput"
              v-model="captchaCode"
              :label="t('login.captcha')"
              :placeholder="t('login.captchaPlaceholder')"
              append-inner-icon="mdi-refresh"
              autocomplete="off"
              autocapitalize="off"
              spellcheck="false"
              maxlength="8"
              :disabled="busy"
              class="flex-grow-1"
              @click:append-inner="!captchaLoading && !busy && loadCaptcha()"
            />
            <v-sheet color="surface-variant" rounded="lg"
              width="130"
              height="56"
              class="d-flex align-center justify-center overflow-hidden flex-shrink-0"
              :class="captchaLoading ? 'opacity-70' : 'cursor-pointer'"
              @click="!captchaLoading && loadCaptcha()"
            >
              <v-img v-if="captchaImg" :src="captchaImg" width="130" height="56" cover />
              <span v-else class="text-caption text-medium-emphasis text-center pa-1">
                {{ captchaFailed ? t('login.captchaFailed') : t('login.captchaLoading') }}
              </span>
            </v-sheet>
          </div>

          <v-btn
            type="submit"
            color="primary"
            size="large"
            block
            variant="flat"
            :loading="busy"
            :disabled="busy"
          >
            {{ busy ? t('login.submitting') : t('login.submit') }}
          </v-btn>
        </form>
      </v-card-text>
    </v-card>
    </v-fade-transition>
  </v-sheet>
</template>