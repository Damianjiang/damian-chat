<script setup lang="ts">

import { computed, nextTick, reactive, ref, watch } from 'vue'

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
const captchaOpen = ref(false)
const captchaError = ref('')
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

async function loadCaptcha (keepError = false): Promise<void> {
  if (!keepError) captchaError.value = ''
  captchaLoading.value = true
  captchaFailed.value = false
  captchaCode.value = ''
  try {
    const res = await fetchAdminCaptcha()
    captchaId.value = res.id
    captchaImg.value = res.image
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
  return ''
}

async function openCaptcha (): Promise<void> {
  errorText.value = ''
  captchaError.value = ''
  captchaOpen.value = true
  await loadCaptcha()
  await nextTick()
  captchaInput.value?.focus()
}

async function submit (): Promise<void> {
  if (busy.value || isSetup.value) return
  errorText.value = ''
  const invalid = validate()
  if (invalid) {
    errorText.value = invalid
    return
  }
  // 人机验证统一在弹窗内完成，避免验证码输入框直接暴露在登录表单上
  await openCaptcha()
}

async function confirmCaptcha (): Promise<void> {
  if (busy.value || isSetup.value || captchaLoading.value) return
  if (!captchaId.value) {
    captchaError.value = t('login.captchaFailed')
    await loadCaptcha(true)
    return
  }
  if (!captchaCode.value.trim()) {
    captchaError.value = t('login.captchaRequired')
    return
  }
  errorText.value = ''
  captchaError.value = ''
  busy.value = true
  try {
    await loginAdmin({
      username: form.username.trim(),
      password: form.password,
      captchaId: captchaId.value,
      captcha: captchaCode.value.trim(),
    })
    captchaOpen.value = false
    showToast(t('login.success'), 'success')
  } catch (err) {
    const msg = err instanceof Error ? err.message : String(err)
    errorText.value = msg
    captchaError.value = msg
    // 验证码一次性：失败后立即换新
    await loadCaptcha(true)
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
    captchaError.value = ''
    captchaOpen.value = false
    nextTick(() => { usernameInput.value?.focus() })
  }
}, { immediate: true })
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

    <v-dialog v-model="captchaOpen" max-width="380" persistent>
      <v-card>
        <v-card-title class="text-subtitle-1 font-weight-medium d-flex align-center">
          {{ t('login.captcha') }}
          <v-spacer />
          <v-btn :aria-label="t('common.close')" :disabled="busy" icon="mdi-close" size="small" variant="text" @click="captchaOpen = false" />
        </v-card-title>
        <v-card-text>
          <div class="text-body-2 text-medium-emphasis mb-3">{{ t('login.captchaTip') }}</div>
          <div class="d-flex justify-center mb-3">
            <v-sheet
              color="surface-variant"
              rounded="lg"
              width="210"
              height="60"
              class="d-flex align-center justify-center overflow-hidden flex-shrink-0"
              :class="captchaLoading ? 'opacity-70' : 'cursor-pointer'"
              :title="t('login.captchaRefresh')"
              @click="!captchaLoading && !busy && loadCaptcha()"
            >
              <v-img v-if="captchaImg" :src="captchaImg" width="210" height="60" cover />
              <span v-else class="text-caption text-medium-emphasis text-center pa-1">
                {{ captchaFailed ? t('login.captchaFailed') : t('login.captchaLoading') }}
              </span>
            </v-sheet>
          </div>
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
            @click:append-inner="!captchaLoading && !busy && loadCaptcha()"
            @keyup.enter="confirmCaptcha"
          />
          <v-alert v-if="captchaError" type="error" variant="tonal" density="compact" class="mt-3" role="alert">
            {{ captchaError }}
          </v-alert>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" :disabled="busy" @click="captchaOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn
            color="primary"
            variant="flat"
            :loading="busy"
            :disabled="!captchaCode.trim() || !captchaId || captchaLoading || busy"
            @click="confirmCaptcha"
          >{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-sheet>
</template>