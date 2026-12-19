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
                      maxlength="6"
                      inputmode="numeric"
                      :error="loginCode.length > 0 && loginCode.length < 6"
                      :error-messages="loginCode.length > 0 && loginCode.length < 6 ? [t('login.code.invalid')] : []"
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

              <div v-if="captchaRequired" class="d-flex align-center ga-2 mb-2">
                <v-text-field
                  v-model="captchaInput"
                  class="flex-grow-1"
                  density="compact"
                  hide-details
                  :label="t('login.captcha')"
                  :placeholder="t('login.captcha.ph')"
                  @keyup.enter="submit"
                />
                <v-sheet
                  border
                  rounded="lg"
                  width="120"
                  height="48"
                  class="d-flex align-center justify-center overflow-hidden flex-shrink-0"
                  :title="t('login.captcha.refresh')"
                  @click="refreshCaptcha"
                >
                  <v-img v-if="captchaImage" :alt="t('login.captcha')" :src="captchaImage" width="120" height="48" cover />
                  <v-icon v-else icon="mdi-reload" />
                </v-sheet>
              </div>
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
                    maxlength="6"
                    inputmode="numeric"
                    :error="regCode.length > 0 && regCode.length < 6"
                    :error-messages="regCode.length > 0 && regCode.length < 6 ? [t('login.code.invalid')] : []"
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

              <div v-if="captchaRequired" class="d-flex align-center ga-2 mt-2">
                <v-text-field
                  v-model="captchaInput"
                  class="flex-grow-1"
                  density="compact"
                  hide-details
                  :label="t('login.captcha')"
                  :placeholder="t('login.captcha.ph')"
                />
                <v-sheet
                  border
                  rounded="lg"
                  width="120"
                  height="48"
                  class="d-flex align-center justify-center overflow-hidden flex-shrink-0"
                  :title="t('login.captcha.refresh')"
                  @click="refreshCaptcha"
                >
                  <v-img v-if="captchaImage" :alt="t('login.captcha')" :src="captchaImage" width="120" height="48" cover />
                  <v-icon v-else icon="mdi-reload" />
                </v-sheet>
              </div>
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

    <slider-captcha ref="sliderRef" @success="onSliderPass" />

    <v-snackbar v-model="snack" color="error" :timeout="2500">{{ snackMsg }}</v-snackbar>
    <v-snackbar v-model="snackOk" color="success" :timeout="1800">{{ snackOkMsg }}</v-snackbar>
  </v-sheet>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import SliderCaptcha from '@/components/SliderCaptcha.vue'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'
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
  let loginCodeTimer: ReturnType<typeof setInterval> | null = null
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
  const pendingLoginMethod = ref<'password' | 'email'>('password')

  const verifyState = ref<'' | 'checking' | 'beat' | 'logging' | 'failed'>('')
  const verifyBeat = ref(80)
  const verifyError = ref('')

  let verifySeq = 0

  function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

  const policyLoaded = ref(false)
  const captchaRequired = ref(true)
  const smtpReady = ref(false)
  const statusEnabled = ref(false)

  const sliderRequired = ref(true)
  const registerOpen = ref(true)

  async function loadPolicy () {
    try {
      const res = await api.get('/auth/policy')
      // 人机验证是服务端强制安全项：前端固定要求，不因策略字段为 false 而降级（防删改前端绕过）
      captchaRequired.value = true
      sliderRequired.value = true
      registerOpen.value = !!res.data.registerOpen
      smtpReady.value = !!res.data.smtpReady
      registerMode.value = res.data.registerMode || 'direct'
      statusEnabled.value = !!res.data.statusEnabled
      if (res.data.siteName) setSiteName(res.data.siteName)
      if (!smtpReady.value && loginMethod.value === 'email') loginMethod.value = 'password'
      policyLoaded.value = true
      if (captchaRequired.value) await refreshCaptcha()
    } catch {  }
  }

  const loginEmailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(loginEmail.value.trim()))

  const validLogin = computed(() => {
    if (loginMethod.value === 'email') {
      return smtpReady.value
        && loginEmailValid.value
        && /^\d{6}$/.test(loginCode.value.trim())
        && (!captchaRequired.value || captchaInput.value.trim().length > 0)
    }
    return account.value.trim().length >= 3
      && password.value.length > 0
      && (!captchaRequired.value || captchaInput.value.trim().length > 0)
  })

  async function setLoginMethod (next: 'password' | 'email') {
    if (next === 'email' && !smtpReady.value) return
    loginMethod.value = next
    if (next === 'email' && !loginEmail.value && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(account.value.trim())) {
      loginEmail.value = account.value.trim()
    }
    captchaInput.value = ''
    passToken.value = ''
    verifySeq++
    verifyState.value = ''
    if (captchaRequired.value) await refreshCaptcha()
  }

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
    pendingLoginMethod.value = loginMethod.value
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
      if (pendingLoginMethod.value === 'email') {
        await auth.loginEmail(loginEmail.value.trim(), loginCode.value.trim(), captchaId.value, captchaInput.value.trim(), passToken.value)
      } else {
        await auth.login(account.value.trim(), password.value, captchaId.value, captchaInput.value.trim(), passToken.value)
      }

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

  // 邮箱验证码固定 6 位数字：输入/粘贴时统一过滤非数字并截断，避免多输字符后按钮静默禁用。
  function sanitizeCode (v: unknown): string {
    return String(v ?? '').replace(/\D/g, '').slice(0, 6)
  }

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
      snackMsg.value = t('login.captcha.required')
      snack.value = true
      return
    }
    codeSending.value = true
    try {
      await api.post('/auth/email-code', {
        email: regEmail.value.trim(),
        purpose: 'register',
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

  function startLoginCodeCountdown () {
    loginCodeLeft.value = 60
    if (loginCodeTimer) clearInterval(loginCodeTimer)
    loginCodeTimer = setInterval(() => {
      loginCodeLeft.value--
      if (loginCodeLeft.value <= 0 && loginCodeTimer) {
        clearInterval(loginCodeTimer)
        loginCodeTimer = null
      }
    }, 1000)
  }

  async function sendLoginEmailCode () {
    if (!smtpReady.value || !loginEmailValid.value || loginCodeLeft.value > 0 || loginCodeSending.value) return
    if (captchaRequired.value && !captchaInput.value.trim()) {
      snackMsg.value = t('login.captcha.required')
      snack.value = true
      return
    }
    loginCodeSending.value = true
    try {
      await api.post('/auth/email-code', {
        email: loginEmail.value.trim(),
        purpose: 'login',
        captchaId: captchaId.value || undefined,
        captcha: captchaRequired.value ? captchaInput.value.trim() : undefined,
      })
      snackOkMsg.value = t('login.email.code.sent')
      snackOk.value = true
      startLoginCodeCountdown()
      if (captchaRequired.value) await refreshCaptcha()
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('login.reg.code.fail')
      snack.value = true
      if (captchaRequired.value) await refreshCaptcha()
    } finally {
      loginCodeSending.value = false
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
    if (loginCodeTimer) { clearInterval(loginCodeTimer); loginCodeTimer = null }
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
