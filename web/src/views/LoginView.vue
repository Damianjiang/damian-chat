<template>
  <v-container class="wx-login-page" :class="{ 'wx-perf': !fx.ripple }" fluid>

    <div class="wx-login-bg">

      <div class="wx-ms-bg" :style="bgStyle" aria-hidden="true"></div>
      <login-ripple-bg v-if="bgMode === 'ripple' && fx.ripple" :color="bgRipple" />
    </div>

    <div class="wx-login-head">
      <v-menu :close-on-content-click="false" location="bottom end">
        <template #activator="{ props }">
          <v-btn v-bind="props" density="comfortable" size="small" variant="tonal">
            <v-icon icon="mdi-web" size="18" class="mr-1" />
            <span class="text-body-2">{{ langLabel }}</span>
          </v-btn>
        </template>
        <v-card width="176">
          <v-list density="compact" lines="one" nav>
            <v-list-item
              v-for="opt in langOptions"
              :key="opt.value"
              :active="langValue === opt.value"
              :active-color="'primary'"
              @click="setLang(opt.value)"
            >
              <v-list-item-title>{{ opt.label }}</v-list-item-title>
            </v-list-item>
          </v-list>
        </v-card>
      </v-menu>
      <v-chip
        v-if="appVersion"
        class="wx-login-version"
        density="comfortable"
        size="small"
        variant="tonal"
        :title="t('settings.about')"
        @click="router.push({ name: 'about' })"
      >v{{ appVersion }}</v-chip>
      <v-menu :close-on-content-click="false" location="bottom end">
        <template #activator="{ props }">
          <v-btn v-bind="props" density="comfortable" icon="mdi-tune" size="small" :title="t('login.personalize')" variant="tonal" />
        </template>
        <v-card width="264">
          <v-card-title class="text-body-medium pb-0">{{ t('login.personalize') }}</v-card-title>
          <v-card-text>
            <div class="text-body-small text-medium-emphasis mb-1">{{ t('login.personalize.theme') }}</div>
            <div class="wx-swatches">
              <button
                v-for="p in theme.presets"
                :key="p.id"
                :style="{ background: p.primary }"
                :title="t('theme.' + p.id)"
                class="wx-swatch"
                :class="{ 'wx-swatch-active': p.id === theme.themeId }"
                type="button"
                @click="theme.setTheme(p.id)"
              />
            </div>

            <div class="text-body-small text-medium-emphasis my-2">{{ t('login.personalize.dark') }}</div>
            <v-btn-toggle
              :model-value="theme.mode"
              class="wx-mode-toggle"
              density="compact"
              mandatory
              @update:model-value="(v: any) => theme.setMode(v)"
            >
              <v-btn value="light">{{ t('login.mode.light') }}</v-btn>
              <v-btn value="dark">{{ t('login.mode.dark') }}</v-btn>
              <v-btn value="system">{{ t('login.mode.system') }}</v-btn>
            </v-btn-toggle>

            <div class="text-body-small text-medium-emphasis my-2">{{ t('login.personalize.font') }}</div>
            <v-btn-group class="wx-font-group" density="compact">
              <v-btn
                v-for="f in fontOpts"
                :key="f.level"
                :value="f.level"
                size="x-small"
                :class="{ 'wx-font-active': f.level === fontLevel }"
                @click="applyFont(f.level)"
              >{{ f.label }}</v-btn>
            </v-btn-group>

            <div class="text-body-small text-medium-emphasis my-2">{{ t('login.personalize.ripple') }}</div>
            <div class="d-flex align-center gap-2">
              <v-switch
                v-model="fx.ripple"
                color="primary"
                density="compact"
                hide-details
                @update:model-value="toggleRipple"
              />
              <span class="text-caption text-medium-emphasis">{{ t('login.personalize.ripple.desc') }}</span>
            </div>
          </v-card-text>
        </v-card>
      </v-menu>
    </div>

    <div class="wx-3d">
      <v-sheet class="wx-login-card mx-auto">

      <div class="wx-ms-card">

        <div class="wx-ms-brand">
          <img class="wx-ms-brand-logo" src="/icon-192.png" alt="Damian Chat" />
          <div class="wx-ms-brand-text">
            <div class="wx-ms-brand-name">{{ t('login.brand') }}</div>
            <div class="wx-ms-brand-sub">{{ t('login.brand.sub') }}</div>
          </div>
        </div>

        <div class="wx-ms-panel">
          <div class="wx-login-form">
          <v-window v-model="tab" class="wx-ms-window">

          <v-window-item value="login">
            <v-text-field
              v-model="account"
              autocomplete="username"
              :label="t('login.account')"
              :placeholder="t('login.account.ph')"
              prepend-inner-icon="mdi-account-outline"
            />

            <v-text-field
              v-model="password"
              autocomplete="current-password"
              :label="t('login.password')"
              :placeholder="t('login.password.ph')"
              prepend-inner-icon="mdi-lock-outline"
              type="password"
              @keyup.enter="submit"
            />

            <div v-if="captchaRequired" class="d-flex align-center gap-2 mb-2">
              <v-text-field
                v-model="captchaInput"
                class="flex-grow-1"
                density="compact"
                hide-details
                :label="t('login.captcha')"
                :placeholder="t('login.captcha.ph')"
                @keyup.enter="submit"
              />

              <div class="wx-captcha" :title="t('login.captcha.refresh')" @click="refreshCaptcha">
                <img v-if="captchaImage" :alt="t('login.captcha')" :src="captchaImage">
                <v-icon v-else icon="mdi-reload" />
              </div>
            </div>

          </v-window-item>

          <v-window-item value="register">
            <v-alert
              v-if="policyLoaded && !registerOpen"
              class="mb-3"
              :text="emailRegister ? t('login.reg.closed.email') : t('login.reg.closed')"
              type="info"
              variant="tonal"
            />

            <v-text-field
              v-if="!emailRegister"
              v-model="regAccount"
              autocomplete="username"
              :label="t('login.account')"
              :placeholder="t('login.reg.account.ph')"
              prepend-inner-icon="mdi-account-plus-outline"
            />

            <template v-else>
              <v-text-field
                v-model="regEmail"
                autocomplete="email"
                :error="regEmail.length > 0 && !emailValid"
                :error-messages="regEmail.length > 0 && !emailValid ? [t('login.reg.email.invalid')] : []"
                :label="t('login.reg.email')"
                :placeholder="t('login.reg.email.ph')"
                prepend-inner-icon="mdi-email-outline"
                type="email"
              />

              <div class="d-flex align-center gap-2">
                <v-text-field
                  v-model="regCode"
                  class="flex-grow-1"
                  :label="t('login.reg.code')"
                  :placeholder="t('login.reg.code.ph')"
                  prepend-inner-icon="mdi-shield-lock-outline"
                />

                <v-btn
                  class="wx-code-btn"
                  :disabled="!registerOpen || !emailValid || codeLeft > 0"
                  :loading="codeSending"
                  variant="tonal"
                  @click="sendEmailCode"
                >{{ codeLeft > 0 ? t('login.reg.code.resend', { n: codeLeft }) : t('login.reg.code.send') }}</v-btn>
              </div>

              <div class="text-body-small text-medium-emphasis mb-2">{{ t('login.reg.email.hint') }}</div>
            </template>

            <v-text-field
              v-model="regPassword"
              :error-messages="regPassword ? (regPassword.length < 8 ? [t('login.reg.password.tooShort')] : []) : []"
              :error="regPassword.length > 0 && regPassword.length < 8"
              :hint="t('login.reg.password.hint')"
              :persistent-hint="!regPassword"
              autocomplete="new-password"
              :label="t('login.password')"
              :placeholder="t('login.reg.password.ph')"
              prepend-inner-icon="mdi-lock-outline"
              type="password"
            >
              <template #append-inner>
                <span class="wx-pw-strength" :class="'wx-pw-strength--' + passwordStrength.level" :title="passwordStrength.hint">
                  <span class="wx-pw-strength__bar">
                    <span
                      v-for="i in 4" :key="i"
                      class="wx-pw-strength__seg"
                      :class="{ active: i <= passwordStrength.score }"
                      :style="{ background: 'var(--wx-pw-color, transparent)' }"
                    />
                  </span>
                  <span class="wx-pw-strength__label">{{ passwordStrength.hint }}</span>
                </span>
              </template>
            </v-text-field>

            <v-text-field
              v-model="regPassword2"
              :error="pwMismatch"
              :error-messages="pwMismatch ? [t('login.reg.mismatch')] : []"
              :success="regPassword2.length > 0 && !pwMismatch"
              :success-messages="regPassword2.length > 0 && !pwMismatch ? [t('login.reg.same')] : []"
              autocomplete="new-password"
              :label="t('login.reg.confirm')"
              :placeholder="t('login.reg.confirm.ph')"
              prepend-inner-icon="mdi-lock-check-outline"
              type="password"
            />

            <v-text-field
              v-if="!emailRegister"
              v-model="regKey"
              :label="t('login.reg.key')"
              :placeholder="t('login.reg.key.ph')"
              prepend-inner-icon="mdi-key-outline"
              @keyup.enter="submit"
            />

            <div v-if="captchaRequired" class="d-flex align-center gap-2 mt-2">
              <v-text-field
                v-model="captchaInput"
                class="flex-grow-1"
                density="compact"
                hide-details
                :label="t('login.captcha')"
                :placeholder="t('login.captcha.ph')"
              />

              <div class="wx-captcha" :title="t('login.captcha.refresh')" @click="refreshCaptcha">
                <img v-if="captchaImage" :alt="t('login.captcha')" :src="captchaImage">
                <v-icon v-else icon="mdi-reload" />
              </div>
            </div>
          </v-window-item>
        </v-window>

          <div class="wx-login-cta">
            <v-btn
              block
              class="wx-login-btn"
              color="primary"
              :disabled="tab === 'login' ? !validLogin : (!validRegister || (policyLoaded && !registerOpen))"
              :loading="loading"
              @click="submit"
            >
              {{ tab === 'login' ? t('login.btn') : t('login.btn.register') }}
            </v-btn>
          </div>

          <div v-if="verifyState" class="wx-verify-card" :class="'is-' + verifyState" role="status">
            <div class="wx-verify-main">
              <v-icon
                class="wx-verify-ico"
                :icon="verifyState === 'failed' ? 'mdi-alert-circle-outline' : 'mdi-shield-check-outline'"
              />
              <span class="wx-verify-text">
                <template v-if="verifyState === 'checking'">{{ t('login.verify.checking') }}</template>
                <template v-else-if="verifyState === 'beat'">{{ t('login.verify.beat', { n: verifyBeat }) }}</template>
                <template v-else-if="verifyState === 'logging'">{{ pendingTab === 'login' ? t('login.verify.logging') : t('login.verify.registering') }}</template>
                <template v-else>{{ verifyError }}</template>
              </span>
            </div>
            <div v-if="verifyState !== 'failed'" class="wx-verify-bar"><span class="wx-verify-fill" /></div>
          </div>

          <div class="wx-ms-switch">
            <button
              v-if="tab === 'login'"
              type="button"
              class="wx-ms-switch-link"
              :disabled="!(policyLoaded && registerOpen)"
              @click="switchTab('register')"
>{{ t('login.no.account') }}</button>
            <button v-else type="button" class="wx-ms-switch-link" @click="switchTab('login')">{{ t('login.has.account') }}</button>
          </div>
          <p class="wx-ms-help">{{ t('login.help') }}</p>
        </div>
        </div>
        </div>
      </v-sheet>
    </div>

    <slider-captcha ref="sliderRef" @success="onSliderPass" />

    <v-snackbar v-model="snack" color="error" :timeout="2500">{{ snackMsg }}</v-snackbar>
    <v-snackbar v-model="snackOk" color="success" :timeout="1800">{{ snackOkMsg }}</v-snackbar>
  </v-container>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import SliderCaptcha from '@/components/SliderCaptcha.vue'
  import LoginRippleBg from '@/components/LoginRippleBg.vue'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'
  import { resolveDark } from '@/lib/theme'
  import { getFx, saveFx } from '@/lib/personalize'
  import { isLowPerf } from '@/lib/perf'
  import { APP_VERSION } from '@/lib/version'
  import { useAuthStore } from '@/stores/auth'
  import { useContactsStore } from '@/stores/contacts'
  import { useConversationsStore } from '@/stores/conversations'
  import { useLanguageStore } from '@/stores/language'
  import { useThemeStore } from '@/stores/theme'

  const route = useRoute()
  const router = useRouter()
  const auth = useAuthStore()
  const theme = useThemeStore()
  const conversations = useConversationsStore()
  const contacts = useContactsStore()
  const langStore = useLanguageStore()

  const langOptions = computed(() => [
    { value: 'auto', label: t('login.lang.auto') },
    { value: 'zh', label: t('login.lang.zh') },
    { value: 'zhHant', label: t('login.lang.zhHant') },
    { value: 'en', label: t('login.lang.en') },
  ])
  const langValue = computed(() => langStore.mode)
  const langLabel = computed(() => {
    switch (langValue.value) {
      case 'auto': return t('login.lang.auto')
      case 'zh': return t('login.lang.zh')
      case 'zhHant': return t('login.lang.zhHant')
      default: return t('login.lang.en')
    }
  })
  function setLang (val: string) {
    langStore.setLang(val as 'auto' | 'zh' | 'zhHant' | 'en')
  }

  const fx = reactive({ ...getFx() })

  if (isLowPerf()) fx.ripple = false

  function toggleRipple (on: boolean | null) {
    fx.ripple = !!on
    saveFx({ ...fx })
  }

  const appVersion = APP_VERSION

  function hexToRgb3 (h: string): [number, number, number] {
    const m = /^#?([0-9a-f]{6})$/i.exec((h ?? '').trim())
    if (!m || !m[1]) return [47, 111, 237]
    const v = parseInt(m[1], 16)
    return [(v >> 16) & 255, (v >> 8) & 255, v & 255]
  }

  function shade (hex: string, k: number): string {
    const [r, g, b] = hexToRgb3(hex)
    const t = k < 0 ? 0 : 255
    const p = Math.abs(k)
    const f = (c: number) => Math.round(c + (t - c) * p)
    return `rgb(${f(r)}, ${f(g)}, ${f(b)})`
  }

  function bgToPage (hex: string): string {
    const [r, g, b] = hexToRgb3(hex)
    return bgDark.value
      ? `rgb(${Math.round(14 + r * 0.04)}, ${Math.round(16 + g * 0.04)}, ${Math.round(30 + b * 0.05)})`
      : `rgb(${Math.round(236 + (255 - r) * 0.25)}, ${Math.round(243 + (255 - g) * 0.25)}, 250)`
  }

  const bgMode = ref<'ripple' | 'color' | 'image'>('ripple')
  const bgRipple = ref('#2f6fed')
  const bgColor = ref('#2f6fed')
  const bgImage = ref('')
  const bgDark = computed(() => resolveDark(theme.mode))
  const bgStyle = computed(() => {
    if (bgMode.value === 'image' && bgImage.value) {
      // 服务端下发的背景地址插进 CSS url('')：先消毒（只允许站内绝对路径 / http(s)，剥掉引号/括号），否则含 ' 或 ) 的值可注入任意 CSS
      const u = bgImage.value.replace(/['"()\\]/g, '')
      if (/^(https?:\/\/|\/)[^\s]*$/.test(u)) {
        return {
          background: `url('${u}') center/cover no-repeat`,
        }
      }
    }
    if (bgMode.value === 'color') {
      return { background: bgDark.value ? shade(bgColor.value, -0.55) : bgToPage(bgColor.value) }
    }

    return {}
  })

  async function loadLoginTheme () {
    try {
      const res = await api.get('/auth/login-theme')
      bgMode.value = res.data.mode || 'ripple'
      bgRipple.value = res.data.rippleColor || bgRipple.value
      bgColor.value = res.data.color || bgColor.value
      bgImage.value = res.data.image || ''
    } catch {  }
  }

  const fontOpts = computed(() => [
    { label: t('font.s'), level: 0 },
    { label: t('font.m'), level: 1 },
    { label: t('font.l'), level: 2 },
    { label: t('font.xl'), level: 3 },
  ])
  const fontLevel = ref(Number(localStorage.getItem('wx_font_level')) || 1)
  function applyFont (level: number) {
    fontLevel.value = level
    const scales = [0.9, 1, 1.15, 1.3]
    document.documentElement.style.fontSize = `${(16 * (scales[level] ?? 1)).toFixed(1)}px`
    localStorage.setItem('wx_font_level', String(level))
  }

  const tab = ref<'login' | 'register'>('login')
  const loading = ref(false)
  const snack = ref(false)
  const snackMsg = ref('')
  const snackOk = ref(false)
  const snackOkMsg = ref('')
  const account = ref('')
  const password = ref('')
  const sliderRef = ref<{ open: () => void } | null>(null)

  const captchaId = ref('')
  const captchaImage = ref('')
  const captchaInput = ref('')

  async function refreshCaptcha () {
    try {
      const res = await api.get('/auth/captcha')
      captchaId.value = res.data.captchaId
      captchaImage.value = res.data.image
      captchaInput.value = ''
    } catch {
      snackMsg.value = t('login.captcha.fail')
      snack.value = true
    }
  }

  const passToken = ref('')

  const pendingTab = ref<'login' | 'register'>('login')

  const verifyState = ref<'' | 'checking' | 'beat' | 'logging' | 'failed'>('')
  const verifyBeat = ref(80)
  const verifyError = ref('')

  let verifySeq = 0

  function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

  const policyLoaded = ref(false)
  const captchaRequired = ref(true)

  const sliderRequired = ref(true)
  const registerOpen = ref(true)

  async function loadPolicy () {
    try {
      const res = await api.get('/auth/policy')
      // 人机验证是服务端强制安全项：前端固定要求，不因策略字段为 false 而降级（防删改前端绕过）
      captchaRequired.value = true
      sliderRequired.value = true
      registerOpen.value = !!res.data.registerOpen
      registerMode.value = res.data.registerMode || 'direct'
      policyLoaded.value = true
      if (captchaRequired.value) await refreshCaptcha()
    } catch {  }
  }

  const validLogin = computed(() =>
    account.value.trim().length >= 3
    && password.value.length > 0
    && (!captchaRequired.value || captchaInput.value.trim().length > 0),
  )

  async function switchTab (next: 'login' | 'register') {
    tab.value = next
    captchaInput.value = ''
    passToken.value = ''
    verifySeq++
    verifyState.value = ''
    if (captchaRequired.value) await refreshCaptcha()
  }

  function submit () {
    if (loading.value) return   // 防重入：慢网络下 Enter 连按会双发登录/注册
    if (tab.value === 'login') {
      if (!validLogin.value) return
    } else if (!validRegister.value) {
      return
    }
    verifySeq++
    verifyState.value = ''
    pendingTab.value = tab.value
    passToken.value = ''
    // 滑块验证由服务端强制要求，前端始终必须完成滑块才能提交
    sliderRef.value?.open()
  }

  async function onSliderPass (token: string) {
    if (loading.value) return   // 防重入：滑块二次通过时不再双发
    passToken.value = token
    const seq = ++verifySeq
    verifyError.value = ''
    verifyBeat.value = 76 + Math.floor(Math.random() * 18)
    verifyState.value = 'checking'
    await sleep(700 + Math.floor(Math.random() * 300))
    if (seq !== verifySeq) return
    verifyState.value = 'beat'
    await sleep(800 + Math.floor(Math.random() * 400))
    if (seq !== verifySeq) return
    verifyState.value = 'logging'
    if (pendingTab.value === 'login') await doLogin()
    else await doRegister()
  }

  async function doLogin () {
    loading.value = true
    try {
      await auth.login(account.value.trim(), password.value, captchaId.value, captchaInput.value.trim(), passToken.value)

      if (auth.user?.id) { try { await auth.accountSwitchGuard(auth.user.id) } catch {  } }
      await enterApp()
      verifyState.value = ''
    } catch (error: any) {

      const msg = error?.response?.data?.error ?? t('login.fail')
      if (verifyState.value) {
        verifyError.value = msg
        verifyState.value = 'failed'
      } else {
        snackMsg.value = msg
        snack.value = true
      }
      if (captchaRequired.value) await refreshCaptcha()
      passToken.value = ''
    } finally {
      loading.value = false
    }
  }

  const regAccount = ref('')
  const regPassword = ref('')
  const regPassword2 = ref('')
  const regKey = ref('')

  const registerMode = ref<'direct' | 'email' | ''>('direct')
  const emailRegister = computed(() => policyLoaded.value && registerMode.value === 'email')
  const regEmail = ref('')
  const regCode = ref('')

  const emailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(regEmail.value.trim()))

  const codeLeft = ref(0)
  const codeSending = ref(false)
  let codeTimer: ReturnType<typeof setInterval> | null = null

  function startCodeCountdown () {
    codeLeft.value = 60
    if (codeTimer) clearInterval(codeTimer)
    codeTimer = setInterval(() => {
      codeLeft.value--
      if (codeLeft.value <= 0 && codeTimer) {
        clearInterval(codeTimer)
        codeTimer = null
      }
    }, 1000)
  }

  async function sendEmailCode () {
    if (!registerOpen.value || !emailValid.value || codeLeft.value > 0 || codeSending.value) return
    if (captchaRequired.value && !captchaInput.value.trim()) {
      snackMsg.value = t('login.captcha.ph')
      snack.value = true
      return
    }
    codeSending.value = true
    try {
      await api.post('/auth/email-code', {
        email: regEmail.value.trim(),
        captchaId: captchaId.value || undefined,
        captcha: captchaRequired.value ? captchaInput.value.trim() : undefined,
      })
      snackOkMsg.value = t('login.reg.code.sent')
      snackOk.value = true
      startCodeCountdown()

      if (captchaRequired.value) await refreshCaptcha()
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('login.reg.code.fail')
      snack.value = true
      if (captchaRequired.value) await refreshCaptcha()
    } finally {
      codeSending.value = false
    }
  }

  const pwMismatch = computed(() => regPassword2.value.length > 0 && regPassword.value !== regPassword2.value)

  const passwordStrength = computed(() => {
    const p = regPassword.value
    if (!p) return { score: 0, level: 0, hint: t('login.pw.empty') }
    let s = 0
    if (p.length >= 8) s++
    if (p.length >= 12) s++
    if (/[a-z]/.test(p) && /[A-Z]/.test(p)) s++
    if (/\d/.test(p)) s++
    if (/[^A-Za-z0-9]/.test(p)) s++
    s = Math.min(4, s)
    const level = p.length < 8 ? 0 : s <= 1 ? 1 : s <= 2 ? 2 : s === 3 ? 3 : 4
    const hint = [t('login.pw.weak'), t('login.pw.fair'), t('login.pw.good'), t('login.pw.strong'), t('login.pv.vstrong')][level]
    return { score: s, level, hint }
  })

  const validRegister = computed(() => {
    if (emailRegister.value) {
      return emailValid.value
        && regCode.value.trim().length === 6
        && regPassword.value.length >= 8
        && regPassword.value === regPassword2.value
        && (!captchaRequired.value || captchaInput.value.trim().length > 0)
    }
    return regAccount.value.trim().length >= 3
      && regPassword.value.length >= 8
      && regPassword.value === regPassword2.value
      && regKey.value.trim().length > 0
      && (!captchaRequired.value || captchaInput.value.trim().length > 0)
  })

  async function doRegister () {
    if (regPassword.value !== regPassword2.value) {
      snackMsg.value = t('login.reg.mismatch')
      snack.value = true
      return
    }
    loading.value = true
    try {
      if (emailRegister.value) {

        await auth.registerEmail(regEmail.value.trim(), regCode.value.trim(), regPassword.value, captchaId.value, captchaInput.value.trim(), passToken.value)
      } else {
        await auth.register(regAccount.value.trim(), regPassword.value, regKey.value.trim(), captchaId.value, captchaInput.value.trim(), passToken.value)
      }
      await enterApp()
      verifyState.value = ''
    } catch (error: any) {
      const msg = error?.response?.data?.error ?? t('login.reg.fail')
      if (verifyState.value) {
        verifyError.value = msg
        verifyState.value = 'failed'
      } else {
        snackMsg.value = msg
        snack.value = true
      }
      if (captchaRequired.value) await refreshCaptcha()
      passToken.value = ''
    } finally {
      loading.value = false
    }
  }

  async function enterApp () {
    await Promise.allSettled([conversations.loadSessions(), contacts.load(), contacts.loadRequests()])

    try {
      const { initRealtime } = await import('@/lib/realtime')
      initRealtime()
    } catch (e) { console.warn('[realtime] 初始化失败', e) }
    const redirect = route.query.redirect
    const target = typeof redirect === 'string' && redirect.startsWith('/') && !redirect.startsWith('//')
      ? redirect
      : '/chat'
    try { await router.push(target) } catch {  }

    await nextTick()
    if (window.location.pathname === '/login') {

      window.location.replace(target)
    }
  }

  onMounted(async () => {
    loadLoginTheme()
    loadPolicy()
  })

  onBeforeUnmount(() => {

    if (codeTimer) { clearInterval(codeTimer); codeTimer = null }
  })
</script>

<style scoped>

.wx-login-page {
  min-height: 100vh;
  min-height: 100dvh;
  display: flex;
  align-items: safe center;
  justify-content: center;
  padding: 32px 16px;
  box-sizing: border-box;
  position: relative;
  overflow-y: auto;

  font-family: 'Segoe UI Variable', 'Segoe UI', system-ui, -apple-system,
    'PingFang SC', 'Microsoft YaHei', sans-serif;
}

.wx-login-bg {
  position: fixed;
  inset: 0;
  z-index: 0;
  overflow: hidden;
}

.wx-ms-bg {
  position: absolute;
  inset: 0;
  background: linear-gradient(180deg, #f7f7f7 0%, #ededed 100%);
}
html[data-dm-mode='dark'] .wx-ms-bg,
.v-theme--dark .wx-ms-bg {
  background: linear-gradient(180deg, #141414 0%, #0d0d0d 100%);
}

.wx-3d {
  position: relative;
  z-index: 1;
  width: 100%;
  display: flex;
  justify-content: center;
}

.wx-login-head {
  position: fixed;
  top: 14px;
  right: 16px;
  z-index: 5;
  display: flex;
  align-items: center;
  gap: 8px;
  max-width: calc(100vw - 32px);
  flex-wrap: wrap;
  justify-content: flex-end;
}

.wx-login-card {
  width: 100%;
  max-width: 440px;
  background: transparent;
  border-radius: 8px;
}

.wx-ms-card {
  background: transparent;
  border: none;
  border-radius: 0;
  padding: 0 0 28px;
  animation: wx-ms-card-in var(--wx-dur-lg, 320ms) var(--wx-ease-out, cubic-bezier(0.33, 0, 0.67, 1)) both;
}
@keyframes wx-ms-card-in {
  from { opacity: 0; transform: translateY(12px); }
  to   { opacity: 1; transform: translateY(0); }
}

.wx-ms-brand {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  margin: 72px 24px 44px;
}
.wx-ms-brand-logo {
  width: 64px;
  height: 64px;
  border-radius: 16px;
  object-fit: cover;
  box-shadow: 0 6px 18px rgba(0, 60, 20, 0.16);
}
.wx-ms-brand-text { display: flex; flex-direction: column; align-items: center; gap: 2px; line-height: 1.25; }
.wx-ms-brand-name { font-size: 20px; font-weight: 600; letter-spacing: .2px; }
.wx-ms-brand-sub { font-size: 13px; color: rgba(0, 0, 0, 0.55); }
html[data-dm-mode='dark'] .wx-ms-brand-sub,
.v-theme--dark .wx-ms-brand-sub { color: rgba(255, 255, 255, 0.55); }

.wx-ms-panel { display: flex; flex-direction: column; }

.wx-login-form { width: 100%; }

.wx-ms-window { transition: opacity var(--wx-dur-sm, 160ms) ease; }
.wx-ms-window .v-window-item { padding: 0; }

.wx-login-card :deep(.v-field) {
  background-color: transparent;
  border: none;
  border-bottom: 1px solid rgba(0, 0, 0, 0.12);
  border-radius: 0;
  transition: border-color var(--wx-dur-sm, 160ms) ease, box-shadow var(--wx-dur-sm, 160ms) ease;
}
.wx-login-card :deep(.v-field .v-field__border) { opacity: 0; }
.wx-login-card :deep(.v-field .v-field__field) { padding: 8px 10px; }
.wx-login-card :deep(.v-field .v-label) { font-size: 12px; color: rgba(0, 0, 0, 0.6); }
.wx-login-card :deep(.v-field--focused) {
  box-shadow: none;
  border-bottom: 2px solid rgb(var(--v-theme-primary));
}
html[data-dm-mode='dark'] .wx-login-card :deep(.v-field),
.v-theme--dark .wx-login-card :deep(.v-field) {
  background-color: transparent;
  border-bottom-color: rgba(255, 255, 255, 0.14);
}
html[data-dm-mode='dark'] .wx-login-card :deep(.v-field .v-label),
.v-theme--dark .wx-login-card :deep(.v-field .v-label) { color: rgba(255, 255, 255, 0.6); }

.wx-login-cta { margin-top: 30px; width: 100%; }
.wx-login-cta :deep(.v-btn) {
  height: 44px;
  border-radius: 4px;
  font-weight: 600;
  font-size: 15px;
  letter-spacing: .2px;
  text-transform: none;
}
.wx-login-cta :deep(.v-btn:not(:disabled):hover) { filter: brightness(1.05); }

.wx-ms-switch { margin-top: 16px; text-align: center; }
.wx-ms-switch-link {
  background: none;
  border: 0;
  padding: 0;
  cursor: pointer;
  font-family: inherit;
  font-size: 13.5px;
  color: rgb(var(--v-theme-primary));
  text-decoration: none;
}
.wx-ms-switch-link:hover:not(:disabled) { text-decoration: underline; }
.wx-ms-switch-link:disabled { color: rgba(128, 128, 128, 0.6); cursor: not-allowed; }

.wx-ms-help {
  margin: 14px 0 0;
  font-size: 12.5px;
  color: rgba(0, 0, 0, 0.5);
  text-align: center;
}
html[data-dm-mode='dark'] .wx-ms-help,
.v-theme--dark .wx-ms-help { color: rgba(255, 255, 255, 0.45); }

.wx-login-version {
  cursor: pointer;
  border: 1px solid rgba(0, 0, 0, 0.08);
  background: rgba(255, 255, 255, 0.7);
}
html[data-dm-mode='dark'] .wx-login-version {
  border-color: rgba(255, 255, 255, 0.12);
  background: rgba(24, 28, 38, 0.7);
}

.wx-login-head :deep(.v-btn--variant-tonal) {
  background: rgba(255, 255, 255, 0.72);
  border: 1px solid rgba(0, 0, 0, 0.09);
  color: #181818;
}
.wx-login-head :deep(.v-btn--variant-tonal:hover) {
  background: rgba(255, 255, 255, 0.92);
}
html[data-dm-mode='dark'] .wx-login-head :deep(.v-btn--variant-tonal) {
  background: rgba(24, 28, 38, 0.72);
  border-color: rgba(255, 255, 255, 0.14);
  color: #f5f5f5;
}
html[data-dm-mode='dark'] .wx-login-head :deep(.v-btn--variant-tonal:hover) {
  background: rgba(24, 28, 38, 0.92);
}

.wx-code-btn { flex: 0 0 auto; height: 40px; }

.wx-captcha {
  flex: 0 0 auto;
  width: 110px;
  height: 40px;
  border: 1px solid rgba(0, 0, 0, 0.14);
  border-radius: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  cursor: pointer;
  background: #ffffff;
}
html[data-dm-mode='dark'] .wx-captcha {
  background: rgba(255, 255, 255, 0.06);
  border-color: rgba(255, 255, 255, 0.16);
}
.wx-captcha img { width: 100%; height: 100%; object-fit: contain; }

.wx-swatches { display: flex; gap: 6px; flex-wrap: wrap; margin-bottom: 4px; }
.wx-swatch {
  width: 22px; height: 22px;
  border: 2px solid transparent;
  border-radius: 50%;
  cursor: pointer; padding: 0;
  outline-offset: 2px;
  transition: transform .12s ease;
}
.wx-swatch:hover { transform: scale(1.12); }
.wx-swatch-active { border-color: rgb(var(--v-theme-on-surface)); transform: scale(1.12); }
.wx-mode-toggle { width: 100%; justify-content: space-between; }
.wx-mode-toggle :deep(.v-btn) { flex: 1; margin: 0 2px; height: 30px; }
.wx-font-group { width: 100%; display: flex; justify-content: space-between; }
.wx-font-group :deep(.v-btn) { flex: 1; margin: 0 2px; height: 30px; border-radius: 4px; }
.wx-font-active { background: rgb(var(--v-theme-primary)) !important; color: rgb(var(--v-theme-on-primary)) !important; }

.wx-perf .wx-ms-card {
  animation: none !important;
  transition: none !important;
}

@media (prefers-reduced-motion: reduce) {
  .wx-ms-card { animation: none; }
}

.wx-pw-strength {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  margin-top: 4px;
  --wx-pw-color: #b0b0b0;
}
.wx-pw-strength--1 { --wx-pw-color: #e53935; }
.wx-pw-strength--2 { --wx-pw-color: #fb8c00; }
.wx-pw-strength--3 { --wx-pw-color: #43a047; }
.wx-pw-strength--4 { --wx-pw-color: #00897b; }
.wx-pw-strength__bar { display: inline-flex; gap: 3px; }
.wx-pw-strength__seg {
  width: 14px; height: 4px; border-radius: 2px;
  background: rgba(128, 128, 128, 0.25);
  transition: background var(--wx-dur-md) var(--wx-ease-out);
}
.wx-pw-strength__seg.active { background: var(--wx-pw-color); }
.wx-pw-strength__label { font-size: 12px; color: var(--wx-pw-color); min-width: 2em; white-space: nowrap; }
.wx-pw-strength--0 .wx-pw-strength__label { color: #9e9e9e; }

.wx-verify-card {
  margin-top: 10px;
  padding: 10px 14px;
  border-radius: 8px;
  background: #eef6ff;
  border: 1px solid #d3e5f7;
  color: #2563ab;
  font-size: 13px;
  overflow: hidden;
}
.wx-verify-card.is-beat {
  background: #eefaf2;
  border-color: #cdeadb;
  color: #1e7e46;
}
.wx-verify-card.is-failed {
  background: #fdf1f0;
  border-color: #f3d3d0;
  color: #c0392b;
}
.wx-verify-main { display: flex; align-items: center; gap: 8px; }
.wx-verify-ico { font-size: 19px; flex: none; }
.wx-verify-card.is-checking .wx-verify-ico { animation: wx-verify-pulse 1.1s ease-in-out infinite; }
.wx-verify-text { line-height: 1.45; min-width: 0; }
.wx-verify-bar {
  height: 2px;
  margin-top: 8px;
  border-radius: 2px;
  background: currentColor;
  opacity: 0.18;
  overflow: hidden;
}
.wx-verify-fill {
  display: block;
  height: 100%;
  width: 100%;
  background: currentColor;
  transform-origin: left;
  animation: wx-verify-grow 2.2s linear forwards;
}
@keyframes wx-verify-grow { from { transform: scaleX(0); } to { transform: scaleX(1); } }
@keyframes wx-verify-pulse { 0%, 100% { opacity: 1; } 50% { opacity: 0.4; } }

.v-theme--dark .wx-verify-card {
  background: rgba(38, 52, 70, 0.55);
  border-color: rgba(110, 150, 200, 0.28);
  color: #9ec3e8;
}
.v-theme--dark .wx-verify-card.is-beat {
  background: rgba(26, 52, 38, 0.55);
  border-color: rgba(96, 165, 128, 0.3);
  color: #7fd39f;
}
.v-theme--dark .wx-verify-card.is-failed {
  background: rgba(64, 30, 30, 0.5);
  border-color: rgba(192, 92, 88, 0.32);
  color: #e8a49e;
}

@media (prefers-reduced-motion: reduce) {
  .wx-verify-fill { animation: none; transform: scaleX(0.35); }
  .wx-verify-card.is-checking .wx-verify-ico { animation: none; }
}
.wx-perf .wx-verify-fill { animation-duration: 1.6s; }

@media (max-width: 767.98px) {
  .wx-login-page {
    padding: 0;
    align-items: flex-start;
  }

  .wx-3d { transform: none !important; }
  .wx-login-card { max-width: none; }

  .wx-ms-brand { margin: 96px 24px 46px; }
  .wx-ms-brand-logo { width: 78px; height: 78px; border-radius: 18px; }

  .wx-ms-panel { padding: 0 28px; }

  .wx-login-card :deep(.wx-captcha) { flex: none; }
}
</style>
