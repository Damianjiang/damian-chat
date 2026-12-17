<template>
  <v-app-bar v-if="mode === 'two'" class="wx-shell-bar" density="compact" flat>
    <v-tabs v-model="tab" height="48">
      <v-tab v-for="t in topTabs" :key="t.value" class="wx-top-tab" :value="t.value">
        {{ t.label }}
      </v-tab>
    </v-tabs>
  </v-app-bar>

  <v-navigation-drawer
    v-if="mode === 'three'"
    class="wx-rail"
    :disable-resize-watcher="true"
    permanent
    width="76"
  >
    <v-list class="pt-1" lines="one">
      <v-list-item
        v-for="item in railItems"
        :key="item.to"
        :active="isRailActive(item)"
        class="wx-rail-item"
        @click="navigate(item.to)"
      >
        <div class="wx-rail-inner">
          <v-icon :class="isRailActive(item) ? 'text-primary' : ''" :icon="item.icon" size="22" />
          <span class="wx-rail-label">{{ item.label }}</span>
        </div>
      </v-list-item>
    </v-list>
  </v-navigation-drawer>

  <v-main class="wx-main">

    <template v-if="mode === 'page'">
      <v-sheet class="wx-phone-page" flat>

        <transition appear :name="phoneTransition">
          <component :is="phoneComponent" :key="phoneKey" class="wx-panes wx-scroll" />
        </transition>
      </v-sheet>

      <v-bottom-navigation v-if="!hideBottom" class="wx-bottom-nav" height="56">
        <v-btn
          v-for="b in bottomItems"
          :key="b.to"
          :active="bottomTab === b.to"
          :icon="b.icon"
          :text="b.label"
          @click="navigate(b.to)"
        />
      </v-bottom-navigation>
    </template>

    <div v-else class="wx-columns" :class="{ 'wx-columns--moments': momentsWide }">
      <div v-if="!momentsWide" class="wx-middle-col" :class="wxMiddleClass">

        <keep-alive>
          <transition appear name="wx-fade">
            <component :is="sectionPane" :key="section" class="wx-panes wx-scroll" />
          </transition>
        </keep-alive>
      </div>

      <div class="wx-right-col">

        <template v-if="momentsWide">
          <keep-alive>
            <transition appear name="wx-fade">
              <component :is="sectionPane" :key="section" class="wx-panes wx-scroll" />
            </transition>
          </keep-alive>
        </template>

        <template v-else-if="detailPane">
          <transition appear name="wx-slide">
            <component :is="detailPane" :key="detailKey" class="wx-panes" />
          </transition>
        </template>

        <template v-else>
          <v-sheet class="wx-placeholder d-flex flex-column align-center justify-center" flat>

            <div class="wx-empty-art">
              <v-icon color="primary" :icon="placeholderIcon" size="64" />
            </div>

            <div class="wx-empty-title">{{ placeholderText }}</div>
            <div class="wx-empty-hint">{{ placeholderHint }}</div>
          </v-sheet>
        </template>
      </div>
    </div>
  </v-main>

  <v-dialog v-model="wxidPromptOpen" persistent max-width="360">
    <v-card class="pa-2">
      <v-card-title class="text-body-large font-weight-medium">{{ t('shell.wxid.prompt.title') }}</v-card-title>
      <v-card-text>
        <div class="text-body-medium mb-2">{{ t('shell.wxid.prompt.body') }}</div>
        <div class="text-body-small text-warning mb-3">{{ t('shell.wxid.prompt.warn') }}</div>
        <v-text-field
          v-model="wxidInput"
          density="compact"
          hide-details
          :placeholder="t('shell.wxid.prompt.ph')"
          variant="solo"
        />
        <div v-if="wxidError" class="text-body-small text-error mt-2">{{ wxidError }}</div>
      </v-card-text>
      <v-card-actions>
        <v-btn variant="text" @click="ackWxidPrompt">{{ t('shell.wxid.prompt.later') }}</v-btn>
        <v-spacer />

        <v-btn
          color="primary"
          :loading="wxidBusy"
          :disabled="!/^[a-z][a-z0-9_-]{5,19}$/.test(wxidInput)"
          @click="saveWxid"
        >{{ t('common.confirm') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <slider-captcha ref="wxidSliderRef" @success="onWxidSliderPass" @close="onWxidSliderClose" />
</template>

<script setup lang="ts">
  import { computed, defineAsyncComponent, defineComponent, h, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'

  import { api } from '@/lib/api'
  import { layoutMode } from '@/lib/device'
  import { t } from '@/lib/i18n'
  import { useAuthStore } from '@/stores/auth'
  import SliderCaptcha from '@/components/SliderCaptcha.vue'

  const DOT_BASE: Record<string, string> = {
    display: 'block',
    flex: '0 0 auto',
    width: '8px',
    height: '8px',
    borderRadius: '50%',
    background: '#9ba1a6',
    opacity: '0.35',
    animation: 'wx-pane-dot 1.1s ease-in-out infinite',
  }

  const PaneLoading = defineComponent({
    name: 'PaneLoading',
    render () {
      return h('div', {
        class: 'wx-pane-loading',
        style: {
          display: 'flex',
          flexDirection: 'row',
          flexWrap: 'nowrap',
          alignItems: 'center',
          justifyContent: 'center',
          gap: '7px',
          width: '100%',
          height: '100%',
          minHeight: '120px',
          background: 'transparent',
        },
      }, [
        h('span', { class: 'wx-pane-loading-dot', style: { ...DOT_BASE } }),
        h('span', { class: 'wx-pane-loading-dot', style: { ...DOT_BASE, animationDelay: '0.18s' } }),
        h('span', { class: 'wx-pane-loading-dot', style: { ...DOT_BASE, animationDelay: '0.36s' } }),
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
    emojis: pane(() => import('@/views/panes/EmojiStorePane.vue')),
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

  const detailKey = computed(() =>
    detail.value === 'contact' ? `${detail.value}:${route.params.id ?? ''}` : (detail.value ?? ''))

  const phoneTransition = ref('wx-fade')
  watch(() => [section.value, detail.value ?? ''] as [string, string], ([, nd], [, od]) => {
    if (nd && !od) phoneTransition.value = 'wx-push'
    else if (!nd && od) phoneTransition.value = 'wx-pop'
    else phoneTransition.value = 'wx-fade'
  })

  const phoneComponent = computed(() => {
    if (detail.value) return detailPanes[detail.value]
    return sectionPane.value
  })

  function navigate (to: string) {
    router.push(to)
  }

  const bottomItems = computed(() => [
    { icon: 'mdi-chat-outline', label: t('nav.chat'), to: '/chat' },
    { icon: 'mdi-account-multiple', label: t('nav.contacts'), to: '/contacts' },
    { icon: 'mdi-compass', label: t('nav.discovery'), to: '/discovery' },
    { icon: 'mdi-account-outline', label: t('nav.me'), to: '/me' },
  ])

  const bottomTab = computed(() => `/${section.value}`)

  const topTabs = computed(() => [
    { label: t('nav.chat'), value: '/chat' },
    { label: t('nav.contacts'), value: '/contacts' },
    { label: t('nav.moments'), value: '/moments' },
    { label: t('nav.discovery'), value: '/discovery' },
    { label: t('nav.me'), value: '/me' },
  ])

  const tab = computed({
    get: () => `/${section.value}`,
    set: (v: string) => router.push(v),
  })

  const railItems = computed(() => [
    { icon: 'mdi-chat-outline', label: t('nav.chat'), to: '/chat', prefix: '/chat' },
    { icon: 'mdi-account-multiple', label: t('nav.contacts'), to: '/contacts', prefix: '/contacts' },
    { icon: 'mdi-camera-account', label: t('nav.moments'), to: '/moments', prefix: '/moments' },
    { icon: 'mdi-compass', label: t('nav.discovery'), to: '/discovery', prefix: '/discovery' },
    { icon: 'mdi-account-outline', label: t('nav.me'), to: '/me', prefix: '/me' },
  ])

  function isRailActive (item: { to: string, prefix?: string }) {
    return route.path === item.to || (item.prefix ? route.path.startsWith(item.prefix) : false)
  }

  const wxMiddleClass = computed(() => (mode.value === 'three' ? 'wx-mid-3' : 'wx-mid-2'))

  const momentsWide = computed(() =>
    mode.value !== 'page'
    && section.value === 'moments'
    && detail.value !== 'moments',
  )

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
const wxidSliderRef = ref<{ open: () => void } | null>(null)
watch(() => auth.user, u => {
  wxidPromptOpen.value = !!u && u.wxIdPrompted === false
}, { immediate: true })

function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

async function submitWxid (passToken?: string) {
  if (wxidBusy.value) return
  wxidBusy.value = true
  wxidError.value = ''
  try {
    const me = (await api.put('/users/me/wxid', { wxId: wxidInput.value.trim(), passToken })).data
    // 用服务端返回的新用户值覆盖本地，避免 wxIdPrompted 仍为 false 导致每次打开都弹
    auth.user = { ...auth.user!, ...me }
    wxidPassToken.value = ''
    wxidPromptOpen.value = false
  } catch (error: any) {
    const needCaptcha = !!error?.response?.data?.needCaptcha
    wxidPassToken.value = ''
    if (needCaptcha) {
      wxidSliderRef.value?.open()
      return
    }
    wxidError.value = error?.response?.data?.error ?? t('common.save.fail')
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
  try {

    await sleep(1500)
    await submitWxid(wxidPassToken.value)
  } finally {
    wxidReplaying.value = false
  }
}

function onWxidSliderClose () {
  wxidPassToken.value = ''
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
.wx-shell-bar {
  z-index: 5;
}

.wx-top-tab {
  min-width: 110px;
}

.wx-rail {
  width: 88px;
  background: rgb(var(--v-theme-surface));
  border-right: 1px solid rgb(var(--v-theme-wechat-divider, #e5e5e5));
}

.wx-rail-item {
  padding: 0 !important;
  min-width: 0 !important;
  margin: 2px 8px;
  border-radius: 10px;
  overflow: hidden;
}

.wx-rail-item.v-list-item--active {
  background: rgb(var(--v-theme-on-surface), 0.06);
}

.wx-rail-item.v-list-item--active .wx-rail-label {
  color: rgb(var(--v-theme-primary));
  font-weight: 500;
}

.wx-rail-item :deep(.v-list-item__content) {
  width: 100%;
  min-width: 0;
  padding: 0 !important;
}

.wx-rail-inner {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 4px;
  width: 100%;
  padding: 10px 0;
}

.wx-rail-label {
  font-size: 12px;
  line-height: 1.2;
  white-space: nowrap;
  text-align: center;
  color: inherit;
}

.wx-main {
  position: relative;

  height: calc(100dvh - var(--v-app-bar-height, 0px));
  min-height: 0;
  overflow: hidden;
}

.wx-phone-page {

  position: relative;
  height: 100%;
  min-height: 0;
  max-height: 100%;
  overflow: hidden;
}

.wx-phone-page > .wx-panes {
  position: absolute;
  inset: 0;
}

.wx-bottom-nav {
  position: fixed;
  bottom: 0;
  left: 0;
  right: 0;
  z-index: 5;
  box-shadow: 0 0 12px rgba(0, 0, 0, 0.08);
  padding-bottom: env(safe-area-inset-bottom, 0px);
}

.wx-columns {
  display: flex;
  height: 100%;
  width: 100%;
  min-height: 0;
  overflow: hidden;
}

.wx-mid-2 {
  flex: 1 1 360px;
  min-width: 320px;
  max-width: 440px;
}

.wx-mid-3 {
  flex: 0 0 clamp(340px, 30vw, 400px);
}

.wx-middle-col,
.wx-right-col {
  height: 100%;
  min-height: 0;
  overflow: hidden;
  border-right: 1px solid rgb(var(--v-theme-wechat-divider, #e5e5e5));

  position: relative;
}

.wx-middle-col > .wx-panes,
.wx-right-col > .wx-panes {
  position: absolute;
  inset: 0;
}

.wx-right-col {
  border-right: none;
  flex: 1 1 auto;
  min-width: 0;
}

.wx-columns--moments .wx-right-col > .wx-panes {
  left: 0;
  right: 0;
  width: auto;
  max-width: none;
  transform: none;
}

.wx-panes {
  height: 100%;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  min-height: 0;
}

.wx-placeholder {
  height: 100%;
  min-height: 0;
  background: rgb(var(--v-theme-surface));
}

.wx-empty-art {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 132px;
  height: 132px;
  margin-bottom: 20px;
  border-radius: 50%;
  background: rgb(var(--v-theme-on-surface), 0.04);
}

.wx-empty-title {
  font-size: 15px;
  color: rgb(var(--v-theme-on-surface), 0.65);
}

.wx-empty-hint {
  margin-top: 6px;
  font-size: 13px;
  color: rgb(var(--v-theme-on-surface), 0.4);
}
</style>
