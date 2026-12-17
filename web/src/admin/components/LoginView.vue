<script setup lang="ts">

import { computed, nextTick, onMounted, reactive, ref, watch } from 'vue'

import { fetchAdminCaptcha } from '../api'
import { adminAuth, loginAdmin, bootAuth } from '../auth'
import BrandMark from './BrandMark.vue'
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
  <div class="login-screen">

    <div class="login-tools">
      <v-menu location="bottom end" offset="6">
        <template #activator="{ props }">
          <v-btn v-bind="props" icon variant="text" size="small" :aria-label="t('shell.theme.label')">
            <v-icon :icon="currentThemeIcon" size="22" />
          </v-btn>
        </template>
        <v-list density="comfortable" min-width="150" rounded="lg" class="login-menu">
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
          <v-btn v-bind="props" variant="text" size="small" class="login-lang-btn" :aria-label="t('shell.lang.menu')">
            <v-icon icon="mdi-translate" size="18" />
            <span class="login-lang-btn__label">{{ currentLangShort }}</span>
          </v-btn>
        </template>
        <v-list density="comfortable" min-width="160" rounded="lg" class="login-menu">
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
    </div>

    <div class="login-wrap">

      <v-card v-if="isOffline" class="login-card">
        <div class="login-card__body">
          <div class="login-brand">
            <div class="login-logo login-logo--error">
              <v-icon icon="mdi-lan-disconnect" size="26" />
            </div>
            <h1 class="login-title">{{ t('shell.title') }}</h1>
          </div>
          <h2 class="login-section-title">{{ t('login.offlineTitle') }}</h2>
          <p class="login-sub">{{ t('login.offlineDesc') }}</p>
          <div class="login-error-box" role="alert">
            {{ adminAuth.detail || t('shell.auth.offlineFallback') }}
          </div>
          <v-btn color="primary" size="large" block :loading="bootBusy" :disabled="bootBusy" @click="retryBoot">
            {{ t('login.retry') }}
          </v-btn>
        </div>
      </v-card>

      <v-card v-else-if="isSetup" class="login-card">
        <div class="login-card__body">
          <div class="login-brand">
            <div class="login-logo">
              <BrandMark :size="28" />
            </div>
            <h1 class="login-title">{{ t('shell.title') }}</h1>
          </div>

          <h2 class="login-section-title">{{ t('login.setupTitle') }}</h2>
          <p class="login-sub">{{ t('login.setupSubtitle') }}</p>
          <p class="login-sub">{{ t('login.setupGuiHint') }}</p>

          <v-btn
            color="primary"
            size="large"
            block
            :loading="bootBusy"
            :disabled="bootBusy"
            @click="retryBoot"
          >
            {{ t('login.setupRefresh') }}
          </v-btn>
        </div>
      </v-card>

      <v-card v-else class="login-card">
        <div class="login-card__body">
          <div class="login-brand">
            <div class="login-logo">
              <BrandMark :size="28" />
            </div>
            <h1 class="login-title">{{ t('shell.title') }}</h1>
          </div>

          <div v-if="errorText" class="login-error-box" role="alert">
            {{ errorText }}
          </div>

          <form class="login-form" autocomplete="off" @submit.prevent="submit">
            <v-text-field
              ref="usernameInput"
              v-model="form.username"
              :label="t('login.username')"
              autocomplete="username"
              autocapitalize="off"
              spellcheck="false"
              :disabled="busy"
            />

            <v-text-field
              v-model="form.password"
              :label="t('login.password')"
              :hint="capsLock ? t('login.capsLock') : undefined"
              :type="showPass ? 'text' : 'password'"
              :append-inner-icon="showPass ? 'mdi-eye-off-outline' : 'mdi-eye-outline'"
              autocomplete="current-password"
              :disabled="busy"
              @keyup="onPasswordKey"
              @keydown="onPasswordKey"
              @click:append-inner="showPass = !showPass"
            />

            <div class="login-captcha">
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
                class="login-captcha__field"
                @click:append-inner="!captchaLoading && !busy && loadCaptcha()"
              />
              <button
                type="button"
                class="login-captcha__img"
                :title="t('login.captchaRefresh')"
                :aria-label="t('login.captchaRefresh')"
                :disabled="captchaLoading"
                @click="loadCaptcha"
              >
                <img v-if="captchaImg" :src="captchaImg" alt="captcha" draggable="false">
                <span v-else-if="captchaLoading" class="login-captcha__hint">{{ t('login.captchaLoading') }}</span>
                <span v-else class="login-captcha__hint login-captcha__hint--err">
                  {{ captchaFailed ? t('login.captchaFailed') : t('login.captchaRefresh') }}
                </span>
              </button>
            </div>

            <v-btn
              type="submit"
              color="primary"
              size="large"
              block
              class="login-submit"
              :loading="busy"
              :disabled="busy"
            >
              {{ busy ? t('login.submitting') : t('login.submit') }}
            </v-btn>
          </form>
        </div>
      </v-card>
    </div>
  </div>
</template>

<style scoped>
@keyframes login-card-in {
  from { opacity: 0; transform: translateY(10px) scale(0.985); }
}

@keyframes login-fade-in {
  from { opacity: 0; }
}

@keyframes login-error-in {
  from { opacity: 0; transform: translateY(-4px); }
}

.login-screen {
  position: relative;
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 56px 16px 32px;
  background: rgb(var(--v-theme-background));
}

.login-tools {
  position: absolute;
  top: 10px;
  right: 10px;
  display: flex;
  align-items: center;
  gap: 2px;
  z-index: 2;
  animation: login-fade-in 320ms ease both;
}

.login-lang-btn__label {
  margin-left: 4px;
  font-size: 0.76rem;
  font-weight: 500;
}

.login-menu {
  border: 1px solid rgba(var(--v-theme-border), 0.9);
}

.login-wrap {
  width: 100%;
  max-width: 380px;
}

.login-card {
  border: 1px solid rgba(var(--v-theme-border), 0.95);
  border-radius: 10px !important;
  box-shadow: none !important;
  overflow: hidden;
  animation: login-card-in 380ms var(--admin-ease) both;
}

.login-card__body {
  padding: 26px 24px 24px;
}

.login-brand {
  display: flex;
  align-items: center;
  gap: 9px;
  margin-bottom: 22px;
}

.login-logo {
  width: 26px;
  height: 26px;
  display: grid;
  place-items: center;
  flex: none;
  color: rgb(var(--v-theme-primary));
}

.login-logo--error {
  color: rgb(var(--v-theme-error));
}

.login-title {
  margin: 0;
  font-size: 1.05rem;
  font-weight: 600;
  line-height: 1.3;
  color: rgb(var(--v-theme-on-surface));
}

.login-section-title {
  margin: 0 0 6px;
  font-size: 0.92rem;
  font-weight: 600;
  color: rgb(var(--v-theme-on-surface));
}

.login-sub {
  margin: 0 0 12px;
  font-size: 0.82rem;
  line-height: 1.6;
  color: rgba(var(--v-theme-on-surface), 0.62);
}

.login-form :deep(.v-input) {
  margin-bottom: 10px;
}

.login-captcha {
  display: flex;
  align-items: flex-start;
  gap: 8px;
}

.login-captcha__field {
  flex: 1 1 auto;
  min-width: 0;
}

.login-captcha__img {
  flex: none;
  width: 120px;
  height: 48px;
  margin-top: 2px;
  padding: 0;
  border-radius: 8px;
  border: 1px solid rgba(var(--v-theme-border), 0.95);
  background: rgb(var(--v-theme-surface));
  overflow: hidden;
  display: grid;
  place-items: center;
  cursor: pointer;
  transition: border-color 0.15s ease;
}

.login-captcha__img:hover:not(:disabled) {
  border-color: rgb(var(--v-theme-primary));
}

.login-captcha__img:disabled {
  cursor: wait;
  opacity: 0.8;
}

.login-captcha__img img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
  user-select: none;
}

.login-captcha__hint {
  font-size: 0.68rem;
  line-height: 1.3;
  text-align: center;
  padding: 0 5px;
  color: rgba(var(--v-theme-on-surface), 0.6);
}

.login-captcha__hint--err {
  color: rgb(var(--v-theme-error));
}

.login-submit {
  height: 44px;
  margin-top: 4px;
  border-radius: 8px !important;
  letter-spacing: 0.01em;
}

.login-error-box {
  margin-bottom: 12px;
  padding: 8px 10px;
  border-radius: 6px;
  border: 1px solid rgba(var(--v-theme-error), 0.28);
  background: rgba(var(--v-theme-error), 0.07);
  font-size: 0.8rem;
  line-height: 1.5;
  color: rgb(var(--v-theme-error));
  animation: login-error-in 180ms ease both;
}

@media (max-width: 420px) {
  .login-screen {
    padding: 52px 12px 24px;
  }

  .login-card__body {
    padding: 22px 18px 20px;
  }

  .login-captcha {
    flex-direction: column;
    gap: 0;
  }

  .login-captcha__img {
    width: 100%;
    height: 48px;
    margin-top: -4px;
    margin-bottom: 12px;
  }
}
</style>
