<template>
  <v-app>

    <template v-if="confirmed">
      <div class="wx-route-stage">
        <router-view v-slot="{ Component, route }">
          <transition :name="rootTransition">
            <div :key="route.matched[0]?.path ?? route.path" class="wx-route-page">
              <component :is="Component" />
            </div>
          </transition>
        </router-view>
      </div>
    </template>
    <browser-gate v-else @confirmed="onConfirmed" />

    <v-dialog v-if="confirmState.show" :model-value="confirmState.show" max-width="360" @update:model-value="onDialogClose">
      <v-card>
        <v-card-title class="text-body-large">{{ confirmState.title }}</v-card-title>
        <v-card-text class="text-body-medium" style="white-space: pre-wrap; word-break: break-word">{{ confirmState.text }}</v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn v-if="confirmState.cancelText" variant="text" @click="resolveConfirm(false)">{{ confirmState.cancelText }}</v-btn>
          <v-btn :color="confirmState.danger ? 'error' : 'primary'" variant="flat" @click="resolveConfirm(true)">{{ confirmState.confirmText }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog :model-value="securityAlertState.show" max-width="380" persistent>
      <v-card>
        <v-card-title class="text-body-large d-flex align-center">
          <v-icon class="mr-2" color="warning" icon="mdi-shield-alert" size="22" />
          {{ t('security.alert.title') }}
        </v-card-title>
        <v-card-text class="text-body-medium" style="word-break: break-word">
          <template v-if="securityAlertState.type === 'new-device-login'">
            {{ t('security.alert.newDevice', { time: formatAlertTime(securityAlertState.time) }) }}
          </template>
          <template v-else-if="securityAlertState.type === 'email-changed'">
            {{ t('security.alert.emailChanged', { email: securityAlertState.email }) }}
          </template>
          <template v-else>{{ t('security.alert.generic') }}</template>
          <div class="text-body-small text-medium-emphasis mt-2">{{ t('security.alert.footer') }}</div>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="dismissSecurityAlert">{{ t('security.alert.dismiss') }}</v-btn>
          <v-btn color="primary" variant="flat" @click="goSecurity">{{ t('security.alert.action') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <update-notice />
  </v-app>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import { useLocale } from 'vuetify'
  import BrowserGate from '@/components/BrowserGate.vue'
  import UpdateNotice from '@/components/UpdateNotice.vue'
  import { confirmState, resolveConfirm } from '@/lib/confirm'
  import { directionTransition, navMotion } from '@/lib/navigationMotion'
  import { api, clearTokens, getAccessToken } from '@/lib/api'
  import { setHumanVerifyEnabled } from '@/lib/verify'
  import { dismissSecurityAlert, securityAlertState } from '@/lib/securityAlert'
  import { siteName, setSiteName } from '@/lib/site'
  import { applyPolicy } from '@/lib/policy'
  import { readNotifyPrefs } from '@/lib/browserNotify'
  import { requestNotificationPermission } from '@/lib/permissions'
  import { watchSystemTheme } from '@/lib/theme'
  import { t } from '@/lib/i18n'
  import { useAuthStore } from '@/stores/auth'
  import { useLanguageStore } from '@/stores/language'
  import { useContactsStore } from '@/stores/contacts'
  import { useConversationsStore } from '@/stores/conversations'
  import { useThemeStore } from '@/stores/theme'

  const theme = useThemeStore()
  const rootTransition = computed(() => directionTransition(navMotion.dir))

  const { current: vuetifyLocale } = useLocale()
  const langStore = useLanguageStore()
  function applyDocTitle (lang: string) {
    const fallback = lang === 'en' ? 'Damian Chat' : '大面聊天'
    document.title = siteName.value || fallback
  }
  watch(() => langStore.lang, lang => {
    vuetifyLocale.value = lang === 'zh' ? 'zhHans' : lang === 'zhHant' ? 'zhHant' : 'en'
    applyDocTitle(lang)
  }, { immediate: true })
  watch(siteName, () => applyDocTitle(langStore.lang))

  function readConfirmed (): boolean {
    try {
      if (localStorage.getItem('wx_browser_confirmed') === '1') return true
    } catch {  }
    return /(?:^|;\s*)wx_browser_confirmed=1/.test(document.cookie)
  }

  const confirmed = ref(readConfirmed())
  const router = useRouter()
  const auth = useAuthStore()
  const conversations = useConversationsStore()
  const contacts = useContactsStore()

  async function bootstrap () {
    if (!getAccessToken()) return
    try {
      await auth.fetchMe()
    } catch {

      clearTokens()
      auth.user = null
      if (router.currentRoute.value.name !== 'login') await router.push({ name: 'login' })
      return
    }

    try { await auth.accountSwitchGuard(auth.user!.id) } catch {  }
    void api.get('/auth/policy', { timeout: 5000 })
      .then(res => {
        applyPolicy(res.data)
        setSiteName(res.data?.siteName)
        setHumanVerifyEnabled(res.data?.challenge !== 'none' && !!(res.data?.slider || res.data?.captcha))
      })
      .catch(() => {})
    await Promise.allSettled([conversations.loadSessions(), contacts.load(), contacts.loadRequests()])

    try {
      const { initRealtime } = await import('@/lib/realtime')
      initRealtime()
    } catch (e) { console.warn('[realtime] 初始化失败', e) }
    if (router.currentRoute.value.name === 'login') await router.push({ name: 'chat' })
  }

  function onConfirmed () {
    confirmed.value = true
    void bootstrap()
  }

  function formatAlertTime (iso?: string) {
    try {
      const d = iso ? new Date(iso) : new Date()
      const p = (n: number) => String(n).padStart(2, '0')
      return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
    } catch {
      return ''
    }
  }

  function goSecurity () {
    dismissSecurityAlert()
    void router.push({ name: 'settings' })
  }

  function onDialogClose (v: boolean) {
    if (!v && confirmState.show) resolveConfirm(false)
  }

  onMounted(() => {
    if (confirmed.value) void bootstrap()
    watchSystemTheme(() => theme.applySystemDark())

    const onFirstGesture = () => {
      document.removeEventListener('pointerdown', onFirstGesture, true)
      document.removeEventListener('keydown', onFirstGesture, true)
      if (!readNotifyPrefs().desktop) return
      if (typeof Notification !== 'undefined' && Notification.permission === 'default') {
        void requestNotificationPermission()
      }
    }
    document.addEventListener('pointerdown', onFirstGesture, { capture: true, passive: true })
    document.addEventListener('keydown', onFirstGesture, true)
  })
</script>
