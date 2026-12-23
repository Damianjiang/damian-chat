<template>
  <v-app-bar v-if="mode === 'two'" flat border="b" density="compact" color="surface">
    <v-tabs v-model="tab" height="48">
      <v-tab v-for="t in topTabs" :key="t.value" :value="t.value">
        {{ t.label }}
      </v-tab>
    </v-tabs>
  </v-app-bar>

  <v-navigation-drawer
    v-if="mode === 'three'"
    class="wx-rail"
    :disable-resize-watcher="true"
    permanent
    width="88"
    border="e"
  >
    <v-list nav density="compact" class="pa-2">
      <v-list-item
        v-for="item in railItems"
        :key="item.to"
        :active="isRailActive(item)"
        :class="{ 'wx-nav-unread': item.to === '/chat' && totalUnread > 0 }"
        active-color="primary"
        rounded="lg"
        class="wx-rail-item"
        @click="navigate(item.to)"
      >
        <div class="wx-rail-btn">
          <v-icon :icon="item.icon" size="22" />
          <span class="wx-rail-label">{{ item.label }}</span>
        </div>
      </v-list-item>
    </v-list>
  </v-navigation-drawer>

  <v-main class="h-screen overflow-hidden">
    <template v-if="mode === 'page'">
      <v-sheet class="wx-phone-stage h-100 position-relative overflow-hidden" flat>
        <transition appear :name="phoneTransition">
          <component :is="phoneComponent" :key="phoneKey" class="wx-phone-pane d-flex flex-column overflow-hidden" />
        </transition>
      </v-sheet>

      <v-bottom-navigation v-if="!hideBottom" class="wx-bottom-nav" height="56">
        <v-btn
          v-for="b in bottomItems"
          :key="b.to"
          :active="bottomTab === b.to"
          :class="{ 'wx-nav-unread': b.to === '/chat' && totalUnread > 0 }"
          :icon="b.icon"
          :text="b.label"
          @click="navigate(b.to)"
        />
      </v-bottom-navigation>
    </template>

    <div v-else class="d-flex h-100 w-100 overflow-hidden">
      <div
        v-if="!momentsWide && !meWide"
        class="h-100 overflow-hidden border-e position-relative"
        :style="{ flex: mode === 'three' ? '0 0 clamp(340px, 30vw, 400px)' : '1 1 360px', minWidth: '320px', maxWidth: mode === 'three' ? undefined : '440px' }"
      >
        <transition :name="sectionTransition">
          <component :is="sectionPane" :key="section" class="wx-pane-fill d-flex flex-column overflow-hidden" />
        </transition>
      </div>

      <div class="h-100 flex-grow-1 overflow-hidden position-relative" style="min-width: 0">
        <transition :name="rightTransition">
          <component :is="rightPane" v-if="rightPane" :key="rightKey" class="wx-pane-fill d-flex flex-column overflow-hidden" />
          <v-sheet v-else key="placeholder" class="wx-pane-fill d-flex flex-column align-center justify-center" flat>
            <v-icon color="primary" :icon="placeholderIcon" size="64" class="mb-4" />
            <div class="text-body-1 text-medium-emphasis">{{ placeholderText }}</div>
            <div class="text-body-2 text-disabled mt-1">{{ placeholderHint }}</div>
          </v-sheet>
        </transition>
      </div>
    </div>
  </v-main>

  <v-dialog v-model="wxidPromptOpen" persistent max-width="380">
    <v-card>
      <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('shell.wxid.prompt.title') }}</v-card-title>
      <v-card-text>
        <div class="text-body-2 mb-2">{{ t('shell.wxid.prompt.body') }}</div>
        <div class="text-body-2 text-warning mb-3">{{ t('shell.wxid.prompt.warn') }}</div>
        <v-text-field
          v-model="wxidInput"
          :placeholder="t('shell.wxid.prompt.ph')"
          hide-details
        />
        <div v-if="wxidError" class="text-body-2 text-error mt-2">{{ wxidError }}</div>
      </v-card-text>
      <v-card-actions>
        <v-btn variant="text" @click="ackWxidPrompt">{{ t('shell.wxid.prompt.later') }}</v-btn>
        <v-spacer />
        <v-btn
          color="primary"
          variant="flat"
          :loading="wxidBusy"
          :disabled="!/^[a-z][a-z0-9_-]{5,19}$/.test(wxidInput)"
          @click="saveWxid"
        >{{ t('common.confirm') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <verify-dialog ref="wxidVerifyRef" @success="onWxidSliderPass" @captcha="onWxidCaptcha" @close="onWxidVerifyClose" />
</template>

<script setup lang="ts">
  import { computed, defineAsyncComponent, defineComponent, h, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'

  import { api } from '@/lib/api'
  import { layoutMode } from '@/lib/device'
  import { directionTransition, navMotion } from '@/lib/navigationMotion'
  import { t } from '@/lib/i18n'
  import { features } from '@/lib/policy'
  import { useAuthStore } from '@/stores/auth'
  import { useConversationsStore } from '@/stores/conversations'
  import VerifyDialog from '@/components/VerifyDialog.vue'
  import { challengeFromError, needsHumanVerify, type CaptchaPayload, type ChallengeMode, type VerifyDialogExpose } from '@/lib/verify'

  const PaneLoading = defineComponent({
    name: 'PaneLoading',
    render () {
      return h('div', {
        class: 'd-flex align-center justify-center h-100',
        style: { display: 'flex', flexDirection: 'row', alignItems: 'center', justifyContent: 'center', gap: '7px', width: '100%', height: '100%', minHeight: '120px' },
      }, [
        h('span', { class: 'wx-pane-loading-dot' }),
        h('span', { class: 'wx-pane-loading-dot' }),
        h('span', { class: 'wx-pane-loading-dot' }),
      ])
    },
  })
  const paneLoaders: Array<() => Promise<any>> = []
  const pane = (load: () => Promise<any>) => {
    paneLoaders.push(load)
    return defineAsyncComponent({
      loader: load,
      delay: 200,
      loadingComponent: PaneLoading,
    })
  }

  const sectionPanes: Record<string, any> = {
    chat: pane(() => import('@/views/panes/ChatListPane.vue')),
    contacts: pane(() => import('@/views/panes/ContactsPane.vue')),
    moments: pane(() => import('@/views/panes/MomentsPane.vue')),
    discovery: pane(() => import('@/views/panes/DiscoveryPane.vue')),
    search: pane(() => import('@/views/panes/SearchPane.vue')),
    me: pane(() => import('@/views/panes/MePane.vue')),
  }

  const detailPanes: Record<string, any> = {
    chat: pane(() => import('@/views/panes/ChatDetailPane.vue')),
    group: pane(() => import('@/views/panes/GroupPane.vue')),
    contact: pane(() => import('@/views/panes/ContactProfilePane.vue')),
    moments: pane(() => import('@/views/panes/MomentDetailPane.vue')),
    settings: pane(() => import('@/views/panes/SettingsPane.vue')),
    personalize: pane(() => import('@/views/panes/PersonalizePane.vue')),
    blocked: pane(() => import('@/views/panes/BlockedUsersPane.vue')),
    profile: pane(() => import('@/views/panes/ProfilePane.vue')),
    favorites: pane(() => import('@/views/panes/FavoritesPane.vue')),
  }

  const prefetchPanes = () => {
    for (const load of paneLoaders) load().catch(() => {  })
  }
  const idle = (window as unknown as { requestIdleCallback?: (cb: () => void) => number }).requestIdleCallback
  if (idle) idle(prefetchPanes)
  else setTimeout(prefetchPanes, 2500)

  const route = useRoute()
  const router = useRouter()

  const mode = layoutMode

  const section = computed(() => (route.meta.section as string) ?? 'chat')
  const detail = computed(() => route.meta.detail as string | undefined)
  const hideBottom = computed(() => !!route.meta.hideBottom)

  const sectionPane = computed(() => sectionPanes[section.value] ?? sectionPanes.chat)
  const detailPane = computed(() => (detail.value ? detailPanes[detail.value] : undefined))

  const phoneKey = computed(() => `${section.value}:${detail.value ?? ''}`)

  const phoneTransition = computed(() => directionTransition(navMotion.dir))
  const sectionTransition = computed(() => directionTransition(navMotion.dir))

  const detailKey = computed(() =>
    detail.value === 'contact' ? `${detail.value}:${route.params.id ?? ''}` : (detail.value ?? ''))

  const phoneComponent = computed(() => {
    if (detail.value) return detailPanes[detail.value]
    return sectionPane.value
  })

  function navigate (to: string) {
    router.push(to)
  }

  watch([features, () => route.path], () => {
    const f = features.value
    if ((!f.enableMoments && route.path.startsWith('/moments')) ||
      (!f.enableFriendAdd && route.path.startsWith('/discovery'))) {
      void router.replace('/chat')
    }
  }, { immediate: true, deep: true })

  const bottomItems = computed(() => [
    { icon: 'mdi-chat-outline', label: t('nav.chat'), to: '/chat' },
    { icon: 'mdi-account-multiple', label: t('nav.contacts'), to: '/contacts' },
    { icon: 'mdi-compass', label: t('nav.discovery'), to: '/discovery' },
    { icon: 'mdi-account-outline', label: t('nav.me'), to: '/me' },
  ])

  const convStore = useConversationsStore()
  const totalUnread = computed(() =>
    convStore.sessions.reduce((n, s) => n + (s.hidden ? 0 : Math.max(0, s.unread || 0)), 0))

  const bottomTab = computed(() => `/${section.value}`)

  const topTabs = computed(() => [
    { label: t('nav.chat'), value: '/chat' },
    { label: t('nav.contacts'), value: '/contacts' },
    ...(features.value.enableMoments ? [{ label: t('nav.moments'), value: '/moments' }] : []),
    ...(features.value.enableFriendAdd ? [{ label: t('nav.discovery'), value: '/discovery' }] : []),
    { label: t('nav.me'), value: '/me' },
  ])

  const tab = computed({
    get: () => `/${section.value}`,
    set: (v: string) => router.push(v),
  })

  const railItems = computed(() => [
    { icon: 'mdi-chat-outline', label: t('nav.chat'), to: '/chat', prefix: '/chat' },
    { icon: 'mdi-account-multiple', label: t('nav.contacts'), to: '/contacts', prefix: '/contacts' },
    ...(features.value.enableMoments
      ? [{ icon: 'mdi-camera-account', label: t('nav.moments'), to: '/moments', prefix: '/moments' }]
      : []),
    ...(features.value.enableFriendAdd
      ? [{ icon: 'mdi-compass', label: t('nav.discovery'), to: '/discovery', prefix: '/discovery' }]
      : []),
    { icon: 'mdi-account-outline', label: t('nav.me'), to: '/me', prefix: '/me' },
  ])

  function isRailActive (item: { to: string, prefix?: string }) {
    return route.path === item.to || (item.prefix ? route.path.startsWith(item.prefix) : false)
  }
  const meWide = computed(() => section.value === 'me')

  const momentsWide = computed(() =>
    mode.value !== 'page'
    && section.value === 'moments'
    && detail.value !== 'moments',
  )

  const rightPane = computed(() => {
    if (momentsWide.value) return sectionPane.value
    if (detailPane.value) return detailPane.value
    if (meWide.value) return sectionPane.value
    return null
  })

  const rightKey = computed(() => detailPane.value ? `detail:${detailKey.value}` : `section:${section.value}`)

  const rightTransition = computed(() => {
    if (detailPane.value || meWide.value || momentsWide.value) {
      return directionTransition(navMotion.dir)
    }
    return 'fade-transition'
  })

  const placeholderMap: Record<string, { icon: string, key: string }> = {
    chat: { icon: 'mdi-chat-outline', key: 'shell.empty.chat' },
    contacts: { icon: 'mdi-account-outline', key: 'shell.empty.contacts' },
    moments: { icon: 'mdi-camera-account', key: 'shell.empty.moments' },
    discovery: { icon: 'mdi-compass', key: 'shell.empty.discovery' },
    search: { icon: 'mdi-magnify', key: 'shell.empty.search' },
    me: { icon: 'mdi-cog-outline', key: 'shell.empty.me' },
  }

  const placeholderIcon = computed(() => placeholderMap[section.value]?.icon ?? 'mdi-chat-outline')

  const placeholderHint = computed(() => {
    switch (section.value) {
      case 'chat': return t('shell.empty.chat.hint')
      case 'contacts': return t('shell.empty.contacts.hint')
      case 'moments': return t('shell.empty.moments.hint')
      case 'discovery': return t('shell.empty.discovery.hint')
      case 'search': return t('shell.empty.search.hint')
      case 'me': return t('shell.empty.me.hint')
      default: return ''
    }
  })

  const placeholderText = computed(() => t(placeholderMap[section.value]?.key ?? 'shell.empty.chat'))

const auth = useAuthStore()

const wxidPromptOpen = ref(false)
const wxidInput = ref('')

const wxidError = ref('')

const wxidBusy = ref(false)

const wxidPassToken = ref('')
const wxidVerifyRef = ref<VerifyDialogExpose | null>(null)
let wxidChallenge: ChallengeMode = 'slider'
let wxidCaptcha: CaptchaPayload | null = null
watch(() => auth.user, u => {
  wxidPromptOpen.value = !!u && u.wxIdPrompted === false
}, { immediate: true })

function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

async function submitWxid () {
  if (wxidBusy.value) return
  wxidBusy.value = true
  wxidError.value = ''
  try {
    const me = (await api.put('/users/me/wxid', {
      wxId: wxidInput.value.trim(),
      passToken: wxidPassToken.value || undefined,
      captchaId: wxidCaptcha?.captchaId,
      captcha: wxidCaptcha?.captcha,
    })).data
    wxidVerifyRef.value?.close()
    // 用服务端返回的新用户值覆盖本地，避免 wxIdPrompted 仍为 false 导致每次打开都弹
    auth.user = { ...auth.user!, ...me }
    wxidPassToken.value = ''
    wxidCaptcha = null
    wxidPromptOpen.value = false
  } catch (error: any) {
    const data = error?.response?.data
    wxidPassToken.value = ''
    wxidCaptcha = null
    if (needsHumanVerify(error)) {
      wxidChallenge = challengeFromError(error) ?? wxidChallenge
      wxidVerifyRef.value?.open(wxidChallenge, data?.error ?? '')
      return
    }
    wxidVerifyRef.value?.close()
    wxidError.value = data?.error ?? t('common.save.fail')
  } finally {
    wxidBusy.value = false
  }
}

function saveWxid () {
  wxidError.value = ''
  void submitWxid()
}

const wxidReplaying = ref(false)

async function onWxidSliderPass (token: string) {
  if (wxidBusy.value || wxidReplaying.value) return
  wxidReplaying.value = true
  wxidPassToken.value = token
  wxidCaptcha = null
  try {
    if (token) await sleep(1500)
    await submitWxid()
  } finally {
    wxidReplaying.value = false
  }
}

function onWxidCaptcha (payload: CaptchaPayload) {
  if (wxidBusy.value || wxidReplaying.value) return
  wxidReplaying.value = true
  wxidCaptcha = payload
  wxidPassToken.value = ''
  void (async () => {
    try {
      await submitWxid()
    } finally {
      wxidReplaying.value = false
    }
  })()
}

function onWxidVerifyClose () {
  wxidPassToken.value = ''
  wxidCaptcha = null
}

async function ackWxidPrompt () {
  wxidPromptOpen.value = false
  wxidError.value = ''
  try {
    const me = (await api.put('/users/me/wxid-prompt-ack')).data
    auth.user = { ...auth.user!, ...me }
  } catch {  }
}
</script>

<style scoped>
.wx-rail-item {
  min-height: 64px;
  padding: 6px 4px !important;
}

.wx-rail-item :deep(.v-list-item__content) {
  align-self: stretch;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: visible;
  padding: 0;
}

.wx-rail-btn {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  width: 100%;
  min-width: 0;
  line-height: 1;
}

.wx-rail-label {
  display: block;
  max-width: 100%;
  font-size: 11px;
  line-height: 1.2;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.wx-nav-unread :deep(.v-icon) {
  position: relative;
}

.wx-nav-unread :deep(.v-icon)::after {
  content: '';
  position: absolute;
  top: -1px;
  right: -4px;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: rgb(var(--v-theme-wechat-unread));
  border: 1.5px solid rgb(var(--v-theme-surface));
  box-sizing: content-box;
}
</style>
