<template>
  <v-sheet class="login-page min-vh-100 d-flex flex-column" :style="bgStyle">
    <div class="d-flex justify-end align-center flex-wrap ga-2 pa-3">
      <v-menu :close-on-content-click="false" location="bottom end">
        <template #activator="{ props }">
          <v-btn v-bind="props" size="small" variant="tonal">
            <v-icon icon="mdi-web" size="18" class="mr-1" />
            <span class="text-body-2">{{ langLabel }}</span>
          </v-btn>
        </template>
        <v-list density="compact" lines="one" nav min-width="176">
          <v-list-item
            v-for="opt in langOptions"
            :key="opt.value"
            :active="langValue === opt.value"
            active-color="primary"
            @click="setLang(opt.value)"
          >
            <v-list-item-title>{{ opt.label }}</v-list-item-title>
          </v-list-item>
        </v-list>
      </v-menu>

      <v-chip
        v-if="appVersion"
        size="small"
        variant="tonal"
        :title="t('settings.about')"
        @click="router.push({ name: 'about' })"
      >v{{ appVersion }}</v-chip>

      <v-btn
        v-if="statusEnabled"
        size="small"
        variant="tonal"
        prepend-icon="mdi-heart-pulse"
        @click="router.push({ name: 'status' })"
      >{{ t('login.status') }}</v-btn>

      <v-menu :close-on-content-click="false" location="bottom end">
        <template #activator="{ props }">
          <v-btn v-bind="props" icon="mdi-tune" size="small" :title="t('login.personalize')" variant="tonal" />
        </template>
        <v-card width="280">
          <v-card-title class="text-subtitle-2 font-weight-medium pb-0">{{ t('login.personalize') }}</v-card-title>
          <v-card-text>
            <div class="text-caption text-medium-emphasis mb-2">{{ t('login.personalize.theme') }}</div>
            <div class="d-flex flex-wrap ga-2 mb-3">
              <v-btn
                v-for="p in theme.presets"
                :key="p.id"
                icon
                size="small"
                :variant="p.id === theme.themeId ? 'flat' : 'outlined'"
                :style="{ background: p.primary }"
                :title="t('theme.' + p.id)"
                @click="theme.setTheme(p.id)"
              />
            </div>

            <div class="text-caption text-medium-emphasis mb-2">{{ t('login.personalize.dark') }}</div>
            <v-btn-toggle
              :model-value="theme.mode"
              density="compact"
              mandatory
              class="mb-3"
              @update:model-value="(v: any) => theme.setMode(v)"
            >
              <v-btn value="light">{{ t('login.mode.light') }}</v-btn>
              <v-btn value="dark">{{ t('login.mode.dark') }}</v-btn>
              <v-btn value="system">{{ t('login.mode.system') }}</v-btn>
            </v-btn-toggle>

            <div class="text-caption text-medium-emphasis mb-2">{{ t('login.personalize.font') }}</div>
            <v-btn-group density="compact" class="mb-3">
              <v-btn
                v-for="f in fontOpts"
                :key="f.level"
                :value="f.level"
                size="x-small"
                :variant="f.level === fontLevel ? 'flat' : 'text'"
                @click="applyFont(f.level)"
              >{{ f.label }}</v-btn>
            </v-btn-group>

          </v-card-text>
        </v-card>
      </v-menu>
    </div>

    <v-container class="flex-grow-1 d-flex align-center justify-center py-6">
      <v-card max-width="420" width="100%" elevation="2" rounded="lg">
        <v-card-text class="pa-6">
          <div class="d-flex align-center ga-3 mb-5">
            <v-avatar rounded="lg" size="52">
              <v-img src="/icon-192.png" alt="Damian Chat" cover />
            </v-avatar>
            <div>
              <div class="text-h6 font-weight-medium">{{ siteName || t('login.brand') }}</div>
              <div class="text-body-2 text-medium-emphasis">{{ t('login.brand.sub') }}</div>
            </div>
          </div>

          <v-window v-model="tab">
            <v-window-item value="login">
              <v-fade-transition mode="out-in">
                <div v-if="loginMethod === 'password'" key="password">
                  <v-text-field
                    v-model="account"
                    autocomplete="username"
                    class="mb-2"
                    :label="t('login.account')"
                    :placeholder="t('login.account.ph')"
                    prepend-inner-icon="mdi-account-outline"
                  />
                  <v-text-field
                    v-model="password"
                    autocomplete="current-password"
                    class="mb-2"
                    :label="t('login.password')"
                    :placeholder="t('login.password.ph')"
                    prepend-inner-icon="mdi-lock-outline"
                    type="password"
                    @keyup.enter="submit"
                  />
                </div>
                <div v-else key="email">
                  <v-text-field
                    v-model="loginEmail"
                    autocomplete="email"
                    class="mb-2"
                    :error="loginEmail.length > 0 && !loginEmailValid"
                    :error-messages="loginEmail.length > 0 && !loginEmailValid ? [t('login.email.invalid')] : []"
                    :label="t('login.email')"
                    :placeholder="t('login.email.ph')"
                    prepend-inner-icon="mdi-email-outline"
                    type="email"
                    @keyup.enter="submit"
                  />
                  <div class="d-flex align-center ga-2 mb-1">
                    <v-text-field
                      :model-value="loginCode"
                      autocomplete="one-time-code"
                      class="flex-grow-1"
                      maxlength="8"
                      inputmode="numeric"
                      :error="loginCode.length > 0 && loginCode.length < 8"
                      :error-messages="loginCode.length > 0 && loginCode.length < 8 ? [t('login.code.invalid')] : []"
                      :label="t('login.email.code')"
                      :placeholder="t('login.email.code.ph')"
                      prepend-inner-icon="mdi-shield-lock-outline"
                      @update:model-value="v => loginCode = sanitizeCode(v)"
                      @keyup.enter="submit"
                    />
                    <v-btn
                      :disabled="!smtpReady || !loginEmailValid || loginCodeLeft > 0"
                      :loading="loginCodeSending"
                      variant="tonal"
                      @click="sendLoginEmailCode"
                    >{{ loginCodeLeft > 0 ? t('login.reg.code.resend', { n: loginCodeLeft }) : t('login.reg.code.send') }}</v-btn>
                  </div>
                  <div class="text-caption text-medium-emphasis mb-2">{{ t('login.email.hint') }}</div>
                </div>
              </v-fade-transition>
            </v-window-item>

            <v-window-item value="register">
              <v-alert
                v-if="policyLoaded && !registerOpen"
                class="mb-3"
                density="compact"
                :text="emailRegister ? t('login.reg.closed.email') : t('login.reg.closed')"
                type="info"
                variant="tonal"
              />

              <v-text-field
                v-if="!emailRegister"
                v-model="regAccount"
                autocomplete="username"
                class="mb-2"
                :label="t('login.account')"
                :placeholder="t('login.reg.account.ph')"
                prepend-inner-icon="mdi-account-plus-outline"
              />

              <template v-else>
                <v-text-field
                  v-model="regEmail"
                  autocomplete="email"
                  class="mb-2"
                  :error="regEmail.length > 0 && !emailValid"
                  :error-messages="regEmail.length > 0 && !emailValid ? [t('login.reg.email.invalid')] : []"
                  :label="t('login.reg.email')"
                  :placeholder="t('login.reg.email.ph')"
                  prepend-inner-icon="mdi-email-outline"
                  type="email"
                />
                <div class="d-flex align-center ga-2 mb-2">
                  <v-text-field
                    :model-value="regCode"
                    autocomplete="one-time-code"
                    class="flex-grow-1"
                    maxlength="8"
                    inputmode="numeric"
                    :error="regCode.length > 0 && regCode.length < 8"
                    :error-messages="regCode.length > 0 && regCode.length < 8 ? [t('login.code.invalid')] : []"
                    :label="t('login.reg.code')"
                    :placeholder="t('login.reg.code.ph')"
                    prepend-inner-icon="mdi-shield-lock-outline"
                    @update:model-value="v => regCode = sanitizeCode(v)"
                  />
                  <v-btn
                    :disabled="!registerOpen || !emailValid || codeLeft > 0"
                    :loading="codeSending"
                    variant="tonal"
                    @click="sendEmailCode"
                  >{{ codeLeft > 0 ? t('login.reg.code.resend', { n: codeLeft }) : t('login.reg.code.send') }}</v-btn>
                </div>
                <div class="text-caption text-medium-emphasis mb-2">{{ t('login.reg.email.hint') }}</div>
              </template>

              <v-text-field
                v-model="regPassword"
                class="mb-2"
                :error-messages="regPassword ? (regPassword.length < 8 ? [t('login.reg.password.tooShort')] : []) : []"
                :error="regPassword.length > 0 && regPassword.length < 8"
                :hint="regPassword ? passwordStrength.hint : t('login.reg.password.hint')"
                :persistent-hint="!regPassword"
                autocomplete="new-password"
                :label="t('login.password')"
                :placeholder="t('login.reg.password.ph')"
                prepend-inner-icon="mdi-lock-outline"
                type="password"
              />

              <v-text-field
                v-model="regPassword2"
                class="mb-2"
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
                class="mb-2"
                :label="t('login.reg.key')"
                :placeholder="t('login.reg.key.ph')"
                prepend-inner-icon="mdi-key-outline"
                @keyup.enter="submit"
              />
            </v-window-item>
          </v-window>

          <v-btn
            block
            color="primary"
            variant="flat"
            size="large"
            class="mt-4"
            :disabled="tab === 'login' ? !validLogin : (!validRegister || (policyLoaded && !registerOpen))"
            :loading="loading"
            @click="submit"
          >
            {{ tab === 'login' ? t('login.btn') : t('login.btn.register') }}
          </v-btn>

          <v-alert
            v-if="verifyState"
            class="mt-3"
            density="compact"
            :type="verifyState === 'failed' ? 'error' : 'info'"
            variant="tonal"
            role="status"
          >
            <div class="d-flex align-center ga-2">
              <v-icon :icon="verifyState === 'failed' ? 'mdi-alert-circle-outline' : 'mdi-shield-check-outline'" size="18" />
              <span class="text-body-2">
                <template v-if="verifyState === 'checking'">{{ t('login.verify.checking') }}</template>
                <template v-else-if="verifyState === 'beat'">{{ t('login.verify.beat', { n: verifyBeat }) }}</template>
                <template v-else-if="verifyState === 'logging'">{{ pendingTab === 'login' ? t('login.verify.logging') : t('login.verify.registering') }}</template>
                <template v-else>{{ verifyError }}</template>
              </span>
            </div>
            <v-progress-linear v-if="verifyState !== 'failed'" indeterminate color="primary" class="mt-2" />
          </v-alert>

          <div class="text-center mt-4">
            <template v-if="tab === 'login'">
              <div v-if="policyLoaded && !smtpReady" class="text-caption text-medium-emphasis mb-1">{{ t('login.email.unavailable') }}</div>
              <div v-if="smtpReady" class="mb-1">
                <v-btn
                  class="login-method-link"
                  color="primary"
                  density="compact"
                  :ripple="false"
                  size="small"
                  variant="text"
                  @click="setLoginMethod(loginMethod === 'password' ? 'email' : 'password')"
                >{{ loginMethod === 'password' ? t('login.method.email') : t('login.method.password') }}</v-btn>
              </div>
              <v-btn variant="text" size="small" :disabled="!(policyLoaded && registerOpen)" @click="switchTab('register')">{{ t('login.no.account') }}</v-btn>
            </template>
            <v-btn v-else variant="text" size="small" @click="switchTab('login')">{{ t('login.has.account') }}</v-btn>
          </div>
          <p class="text-caption text-medium-emphasis text-center mt-2 mb-0">{{ t('login.help') }}</p>
        </v-card-text>
      </v-card>
    </v-container>

    <verify-dialog ref="verifyRef" @success="onSliderPass" @captcha="onCaptchaSubmit" />

    <v-snackbar v-model="snack" color="error" :timeout="2500">{{ snackMsg }}</v-snackbar>
    <v-snackbar v-model="snackOk" color="success" :timeout="1800">{{ snackOkMsg }}</v-snackbar>
  </v-sheet>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import VerifyDialog from '@/components/VerifyDialog.vue'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'
  import { challengeFromError, isHumanVerifyEnabled, needsHumanVerify, setHumanVerifyEnabled, type CaptchaPayload, type ChallengeMode, type VerifyDialogExpose } from '@/lib/verify'
  import { resolveDark } from '@/lib/theme'
import { setSiteName, siteName } from '@/lib/site'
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
  const loginMethod = ref<'password' | 'email'>('password')
  const loginEmail = ref('')
  const loginCode = ref('')
  const loginCodeLeft = ref(0)
  const loginCodeSending = ref(false)
  const loading = ref(false)
  const snack = ref(false)
  const snackMsg = ref('')
  const snackOk = ref(false)
  const snackOkMsg = ref('')
  const account = ref('')
  const password = ref('')
  const verifyRef = ref<VerifyDialogExpose | null>(null)
  // 验证弹窗用途：提交登录/注册，或发送邮箱验证码前的安全验证
  const sliderAction = ref<'submit' | 'register-code' | 'login-code'>('submit')

  const passToken = ref('')
  let pendingCaptcha: CaptchaPayload | null = null

  const pendingTab = ref<'login' | 'register'>('login')
  const pendingLoginMethod = ref<'password' | 'email'>('password')

  const verifyState = ref<'' | 'checking' | 'beat' | 'logging' | 'failed'>('')
  const verifyBeat = ref(80)
  const verifyError = ref('')

  let verifySeq = 0

  function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

  const policyLoaded = ref(false)
  // 人机验证方式（服务端按环境判定）：正常环境=滑块弹窗，检测到环境异常=图形验证码弹窗。
  const challengeMode = ref<ChallengeMode>('slider')
  const smtpReady = ref(false)
  const statusEnabled = ref(false)

  const registerOpen = ref(true)

  async function loadPolicy () {
    try {
      const res = await api.get('/auth/policy')
      const challenge = res.data.challenge
      setHumanVerifyEnabled(challenge !== 'none' && !!(res.data.slider || res.data.captcha))
      challengeMode.value = challenge === 'captcha' ? 'captcha' : 'slider'
      registerOpen.value = !!res.data.registerOpen
      smtpReady.value = !!res.data.smtpReady
      registerMode.value = res.data.registerMode || 'direct'
      statusEnabled.value = !!res.data.statusEnabled
      if (res.data.siteName) setSiteName(res.data.siteName)
      if (!smtpReady.value && loginMethod.value === 'email') loginMethod.value = 'password'
      policyLoaded.value = true
    } catch {  }
  }

  const loginEmailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(loginEmail.value.trim()))

  const validLogin = computed(() => {
    if (loginMethod.value === 'email') {
      return smtpReady.value
        && loginEmailValid.value
        && /^\d{8}$/.test(loginCode.value.trim())
    }
    return account.value.trim().length >= 3
      && password.value.length > 0
  })

  function setLoginMethod (next: 'password' | 'email') {
    if (next === 'email' && !smtpReady.value) return
    loginMethod.value = next
    if (next === 'email' && !loginEmail.value && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(account.value.trim())) {
      loginEmail.value = account.value.trim()
    }
    if (next === 'email') void restoreCodeCooldown(loginEmail.value, 'login')
    passToken.value = ''
    pendingCaptcha = null
    verifySeq++
    verifyState.value = ''
  }

  function switchTab (next: 'login' | 'register') {
    tab.value = next
    passToken.value = ''
    pendingCaptcha = null
    verifySeq++
    verifyState.value = ''
  }

  // 服务端会按请求环境返回 challenge（slider/captcha）：同步切换后续弹窗使用的验证方式。
  function syncChallenge (error: any): void {
    const next = challengeFromError(error)
    if (next) challengeMode.value = next
  }

  // 人机验证未通过：按服务端要求的方式重新弹出验证弹窗并展示原因；非人机验证错误则关闭弹窗。
  function handleVerifyFailure (error: any, msg: string): void {
    passToken.value = ''
    pendingCaptcha = null
    if (!needsHumanVerify(error)) {
      verifyRef.value?.close()
      return
    }
    syncChallenge(error)
    verifyRef.value?.open(challengeMode.value, msg)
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
    pendingLoginMethod.value = loginMethod.value
    passToken.value = ''
    pendingCaptcha = null
    sliderAction.value = 'submit'
    // 所有人机验证都在弹窗内完成：正常环境弹出滑块，异常环境弹出图形验证码
    verifyRef.value?.open(challengeMode.value)
  }

  async function runVerifyAnimation (): Promise<void> {
    if (!isHumanVerifyEnabled()) {
      ++verifySeq
      verifyState.value = ''
      if (pendingTab.value === 'login') await doLogin()
      else await doRegister()
      return
    }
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

  async function onSliderPass (token: string) {
    if (sliderAction.value === 'register-code') {
      if (codeSending.value) return
      codeSending.value = true
      if (token) await sleep(1300)
      await sendEmailCodeWithHuman(token)
      return
    }
    if (sliderAction.value === 'login-code') {
      if (loginCodeSending.value) return
      loginCodeSending.value = true
      if (token) await sleep(1300)
      await sendLoginEmailCodeWithHuman(token)
      return
    }
    if (loading.value) return   // 防重入：滑块二次通过时不再双发
    passToken.value = token
    pendingCaptcha = null
    await runVerifyAnimation()
  }

  async function onCaptchaSubmit (payload: CaptchaPayload) {
    pendingCaptcha = payload
    passToken.value = ''
    if (sliderAction.value === 'register-code') {
      if (codeSending.value) return
      codeSending.value = true
      await sendEmailCodeWithHuman()
      return
    }
    if (sliderAction.value === 'login-code') {
      if (loginCodeSending.value) return
      loginCodeSending.value = true
      await sendLoginEmailCodeWithHuman()
      return
    }
    if (loading.value) return
    await runVerifyAnimation()
  }

  async function doLogin () {
    loading.value = true
    const cap = pendingCaptcha
    try {
      if (pendingLoginMethod.value === 'email') {
        await auth.loginEmail(loginEmail.value.trim(), loginCode.value.trim(), cap?.captchaId ?? '', cap?.captcha ?? '', passToken.value)
      } else {
        await auth.login(account.value.trim(), password.value, cap?.captchaId ?? '', cap?.captcha ?? '', passToken.value)
      }
      verifyRef.value?.close()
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
      handleVerifyFailure(error, msg)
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

  // 邮箱验证码固定 8 位数字：输入/粘贴时统一过滤非数字并截断，避免多输字符后按钮静默禁用。
  function sanitizeCode (v: unknown): string {
    return String(v ?? '').replace(/\D/g, '').slice(0, 8)
  }

  const emailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(regEmail.value.trim()))

  // 冷却倒计时以服务端下发/查询到的剩余秒数为准（基于截止时间戳计算，刷新页面后也能恢复）。
  const codeLeft = ref(0)
  const codeSending = ref(false)
  let codeTimer: ReturnType<typeof setInterval> | null = null
  let codeDeadline = 0
  let codeStatusTimer: ReturnType<typeof setTimeout> | null = null
  let loginCodeStatusTimer: ReturnType<typeof setTimeout> | null = null

  function stopCodeCountdown () {
    if (codeTimer) { clearInterval(codeTimer); codeTimer = null }
    codeDeadline = 0
    codeLeft.value = 0
  }

  function startCodeCountdown (seconds = 60) {
    const secs = Math.max(1, Math.ceil(Number(seconds) || 60))
    codeDeadline = Date.now() + secs * 1000
    codeLeft.value = secs
    if (codeTimer) clearInterval(codeTimer)
    codeTimer = setInterval(() => {
      const left = Math.ceil((codeDeadline - Date.now()) / 1000)
      if (left <= 0) {
        stopCodeCountdown()
      } else {
        codeLeft.value = left
      }
    }, 250)
  }

  async function restoreCodeCooldown (email: string, target: 'login' | 'register') {
    const em = email.trim()
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(em)) return
    try {
      const res = await api.get('/auth/email-code/status', { params: { email: em } })
      const remain = Number(res.data?.cooldown ?? res.data?.retryAfter ?? 0)
      if (remain <= 0) return
      // 仅当输入框仍是同一邮箱时应用，避免切换邮箱后串台
      if (target === 'login') {
        if (loginEmail.value.trim() !== em) return
        startLoginCodeCountdown(remain)
      } else {
        if (regEmail.value.trim() !== em) return
        startCodeCountdown(remain)
      }
    } catch { /* 网络异常时保持当前状态 */ }
  }

  function scheduleRestoreCooldown (email: string, target: 'login' | 'register') {
    if (target === 'login') {
      if (loginCodeStatusTimer) { clearTimeout(loginCodeStatusTimer); loginCodeStatusTimer = null }
      stopLoginCodeCountdown()
    } else {
      if (codeStatusTimer) { clearTimeout(codeStatusTimer); codeStatusTimer = null }
      stopCodeCountdown()
    }
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) return
    const run = () => { void restoreCodeCooldown(email, target) }
    if (target === 'login') {
      loginCodeStatusTimer = setTimeout(() => { loginCodeStatusTimer = null; run() }, 300)
    } else {
      codeStatusTimer = setTimeout(() => { codeStatusTimer = null; run() }, 300)
    }
  }

  watch(loginEmail, v => scheduleRestoreCooldown(v, 'login'))
  watch(regEmail, v => scheduleRestoreCooldown(v, 'register'))

  function sendEmailCode () {
    if (!registerOpen.value || !emailValid.value || codeLeft.value > 0 || codeSending.value) return
    sliderAction.value = 'register-code'
    passToken.value = ''
    pendingCaptcha = null
    verifyRef.value?.open(challengeMode.value)
  }

  async function sendEmailCodeWithHuman (token = '') {
    const cap = pendingCaptcha
    try {
      const res = await api.post('/auth/email-code', {
        email: regEmail.value.trim(),
        purpose: 'register',
        ...(token ? { passToken: token } : { captchaId: cap?.captchaId, captcha: cap?.captcha }),
      })
      verifyRef.value?.close()
      snackOkMsg.value = t('login.reg.code.sent')
      snackOk.value = true
      startCodeCountdown(Number(res.data?.cooldown ?? res.data?.retryAfter ?? 60))
    } catch (error: any) {
      const msg = error?.response?.data?.error ?? t('login.reg.code.fail')
      snackMsg.value = msg
      snack.value = true
      const retryAfter = Number(error?.response?.data?.retryAfter ?? error?.response?.data?.cooldown ?? 0)
      if (retryAfter > 0) startCodeCountdown(retryAfter)
      handleVerifyFailure(error, msg)
    } finally {
      codeSending.value = false
      pendingCaptcha = null
    }
  }

  let loginCodeTimer: ReturnType<typeof setInterval> | null = null
  let loginCodeDeadline = 0

  function stopLoginCodeCountdown () {
    if (loginCodeTimer) { clearInterval(loginCodeTimer); loginCodeTimer = null }
    loginCodeDeadline = 0
    loginCodeLeft.value = 0
  }

  function startLoginCodeCountdown (seconds = 60) {
    const secs = Math.max(1, Math.ceil(Number(seconds) || 60))
    loginCodeDeadline = Date.now() + secs * 1000
    loginCodeLeft.value = secs
    if (loginCodeTimer) clearInterval(loginCodeTimer)
    loginCodeTimer = setInterval(() => {
      const left = Math.ceil((loginCodeDeadline - Date.now()) / 1000)
      if (left <= 0) {
        stopLoginCodeCountdown()
      } else {
        loginCodeLeft.value = left
      }
    }, 250)
  }

  function sendLoginEmailCode () {
    if (!smtpReady.value || !loginEmailValid.value || loginCodeLeft.value > 0 || loginCodeSending.value) return
    sliderAction.value = 'login-code'
    passToken.value = ''
    pendingCaptcha = null
    verifyRef.value?.open(challengeMode.value)
  }

  async function sendLoginEmailCodeWithHuman (token = '') {
    const cap = pendingCaptcha
    try {
      const res = await api.post('/auth/email-code', {
        email: loginEmail.value.trim(),
        purpose: 'login',
        ...(token ? { passToken: token } : { captchaId: cap?.captchaId, captcha: cap?.captcha }),
      })
      verifyRef.value?.close()
      snackOkMsg.value = t('login.email.code.sent')
      snackOk.value = true
      startLoginCodeCountdown(Number(res.data?.cooldown ?? res.data?.retryAfter ?? 60))
    } catch (error: any) {
      const msg = error?.response?.data?.error ?? t('login.reg.code.fail')
      snackMsg.value = msg
      snack.value = true
      const retryAfter = Number(error?.response?.data?.retryAfter ?? error?.response?.data?.cooldown ?? 0)
      if (retryAfter > 0) startLoginCodeCountdown(retryAfter)
      handleVerifyFailure(error, msg)
    } finally {
      loginCodeSending.value = false
      pendingCaptcha = null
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
        && regCode.value.trim().length === 8
        && regPassword.value.length >= 8
        && regPassword.value === regPassword2.value
    }
    return regAccount.value.trim().length >= 3
      && regPassword.value.length >= 8
      && regPassword.value === regPassword2.value
      && regKey.value.trim().length > 0
  })

  async function doRegister () {
    if (regPassword.value !== regPassword2.value) {
      snackMsg.value = t('login.reg.mismatch')
      snack.value = true
      return
    }
    loading.value = true
    const cap = pendingCaptcha
    try {
      if (emailRegister.value) {
        await auth.registerEmail(regEmail.value.trim(), regCode.value.trim(), regPassword.value, cap?.captchaId ?? '', cap?.captcha ?? '', passToken.value)
      } else {
        await auth.register(regAccount.value.trim(), regPassword.value, regKey.value.trim(), cap?.captchaId ?? '', cap?.captcha ?? '', passToken.value)
      }
      verifyRef.value?.close()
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
      handleVerifyFailure(error, msg)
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
    if (loginCodeTimer) { clearInterval(loginCodeTimer); loginCodeTimer = null }
    if (codeStatusTimer) { clearTimeout(codeStatusTimer); codeStatusTimer = null }
    if (loginCodeStatusTimer) { clearTimeout(loginCodeStatusTimer); loginCodeStatusTimer = null }
  })
</script>

<style scoped>
.login-page {
  height: 100%;
  max-height: 100dvh;
  overflow-x: hidden;
  overflow-y: auto;
  -webkit-overflow-scrolling: touch;
  touch-action: pan-y;
  overscroll-behavior-y: contain;
}
.login-method-link {
  font-size: 12px;
  letter-spacing: 0;
  min-height: 24px;
  height: auto;
  padding: 0 8px;
  text-transform: none;
}
</style>
