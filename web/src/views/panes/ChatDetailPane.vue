<template>
  <v-sheet class="wx-chat-surface wx-panes" flat>

    <div class="wx-pane-bar wx-chat-bar">
      <v-btn v-if="isMobile" icon="mdi-arrow-left" variant="text" @click="goBack" />

      <span v-if="isSystem" class="wx-sys-chat-avatar mr-2" :class="{ 'ml-1': isMobile }">
        <v-icon color="white" icon="mdi-bullhorn" size="17" />
      </span>

      <user-avatar
        v-else-if="!isMobile && peerAvatar"
        class="mr-2"
        :nickname="title"
        :size="30"
        :src="peerAvatar"
      />

      <v-toolbar-title class="text-body-large font-weight-medium">{{ typingName ? t('chat.typing') : title }}</v-toolbar-title>

      <div class="d-flex align-center ml-auto">
        <v-btn
          v-if="isGroup"
          icon="mdi-cog-outline"
          size="small"
          :title="t('chat.group.manage')"
          variant="text"
          @click="router.push({ name: 'group', params: { id: session?.memberId }, query: { convId } })"
        />

        <v-menu>
          <template #activator="{ props }">
            <v-btn
              v-bind="props"
              icon="mdi-dots-vertical"
              size="small"
              :title="t('chat.more')"
              variant="text"
            />
          </template>

          <v-list density="compact">
            <v-list-item v-if="isGroup" prepend-icon="mdi-account-multiple" :title="t('chat.menu.members')" @click="openGroupMembers" />
            <v-list-item prepend-icon="mdi-magnify" :title="t('group.search.msg')" @click="searchOn = !searchOn" />
            <v-list-item prepend-icon="mdi-sync" :title="t('chat.menu.refresh')" @click="refreshMessages" />

            <v-list-item v-if="!isGroup || canManageGroup" prepend-icon="mdi-broom" :title="t('sess.clear')" @click="clearDialog = true" />

            <v-divider />

            <v-list-item v-if="!isSystem" :prepend-icon="session?.muted ? 'mdi-volume-off' : 'mdi-volume-high'" :title="session?.muted ? t('sess.unmute') : t('sess.mute')" @click="toggleMute" />
            <v-list-item :prepend-icon="session?.pinned ? 'mdi-pin-off' : 'mdi-pin'" :title="session?.pinned ? t('sess.unpin') : t('sess.pin')" @click="togglePin" />

            <template v-if="isGroup">
              <v-divider />
              <v-list-item :prepend-icon="session?.folded ? 'mdi-folder-move' : 'mdi-folder-lock-open'" :title="session?.folded ? t('chat.fold.restore') : t('sess.fold')" @click="toggleFold" />
            </template>
          </v-list>
        </v-menu>
      </div>
    </div>

    <div v-if="multiMode" class="wx-multi-bar">
      <v-btn icon="mdi-close" size="small" variant="text" @click="exitMulti" />
      <span class="text-body-medium">{{ t('chat.multi.selected', { n: selectedIds.size }) }}</span>
      <v-btn size="small" variant="text" @click="toggleSelectAll">{{ allSelected ? t('chat.multi.clearAll') : t('chat.multi.selectAll') }}</v-btn>
      <v-spacer />
      <v-btn :disabled="selectedIds.size === 0" size="small" variant="text" @click="startForward('multi-one')">{{ t('chat.multi.forwardOne') }}</v-btn>
      <v-btn :disabled="selectedIds.size === 0" size="small" variant="text" @click="startForward('merged')">{{ t('chat.multi.forwardMerged') }}</v-btn>
      <v-btn :disabled="selectedIds.size === 0" size="small" variant="text" @click="batchDelete">{{ t('common.delete') }}</v-btn>
    </div>

    <div v-if="searchOn" class="wx-search-row mx-2 my-1 d-flex align-center ga-1">
      <v-text-field
        v-model="searchKw"
        autofocus
        class="wx-search-bar flex-grow-1"
        clearable
        density="compact"
        hide-details
        :placeholder="t('chat.search.ph')"
        prepend-inner-icon="mdi-magnify"
        variant="solo"
        @keydown.esc="closeSearch"
      />
      <v-btn
        icon="mdi-close"
        size="small"
        variant="text"
        :aria-label="t('common.close')"
        :title="t('common.close')"
        @click="closeSearch"
      />
    </div>

    <v-navigation-drawer
      v-if="showMembers && isGroup"
      class="wx-group-panel"
      right
      temporary
      width="320"
    >
      <v-list>
        <v-list-item v-for="m in groupMembers" :key="m.userId">
          <template #prepend>
            <v-avatar :color="avatarColor(m.userId)"><span>{{ m.nickname.slice(0, 1) }}</span></v-avatar>
          </template>

          <v-list-item-title>
            {{ m.nickname }}
            <v-chip v-if="m.role === 'owner'" class="ml-2" size="x-small">{{ t('group.role.owner') }}</v-chip>
            <v-chip v-else-if="m.role === 'admin'" class="ml-2" size="x-small">{{ t('group.role.admin') }}</v-chip>
            <v-chip v-if="m.title" class="ml-2" size="x-small" color="secondary" variant="tonal">{{ m.title }}</v-chip>
          </v-list-item-title>
        </v-list-item>
      </v-list>
    </v-navigation-drawer>

    <div v-if="isGroup && group?.notice && !noticeConfirmedMe" class="wx-notice-banner pa-3">
      <div class="d-flex align-center justify-space-between text-body-medium gap-2">
        <div class="d-flex align-center gap-2 text-body-medium" @click="noticeDialog = true">
          <v-icon color="primary" icon="mdi-bullhorn" size="20" />
          <span class="text-medium-emphasis">{{ t('group.notice') }}：</span>
          <span class="text-truncate text-body-medium" style="max-width: 55%; cursor: pointer">{{ group.notice }}</span>
          <v-icon class="ml-1" color="primary" icon="mdi-information-outline" size="18" :title="t('chat.notice.viewFull')" />
        </div>
        <div class="d-flex align-center gap-2 flex-shrink-0">
          <span v-if="noticeProgress.total > 0" class="text-body-small text-medium-emphasis">
            {{ t('group.notice.confirmed') }} {{ noticeProgress.confirmed }}/{{ noticeProgress.total }}
          </span>
          <v-btn
            color="primary"
            density="compact"
            size="x-small"
            variant="flat"
            @click="confirmNotice"
          >{{ t('group.notice.confirm') }}</v-btn>
        </div>
      </div>
    </div>

    <div v-if="isGroup && group?.notice && noticeConfirmedMe" class="wx-notice-collapsed pa-1 px-2" @click="noticeDialog = true">
      <div class="d-flex align-center gap-1 text-body-small text-medium-emphasis">
        <v-icon color="primary" icon="mdi-bullhorn" size="16" />
        <span>{{ t('chat.notice.view') }}</span>
        <v-icon color="primary" icon="mdi-chevron-right" size="16" />
      </div>
    </div>

    <v-dialog v-model="noticeDialog" max-width="460">
      <v-card>
        <v-card-title class="text-body-large d-flex align-center gap-2">
          <v-icon color="primary" icon="mdi-bullhorn" size="22" />
          {{ t('group.notice') }}
        </v-card-title>
        <v-card-text class="wx-notice-full text-body-medium" style="white-space: pre-wrap; word-break: break-word; max-height: 40vh; overflow-y: auto">
          {{ group?.notice }}
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn v-if="!noticeConfirmedMe" color="primary" variant="text" @click="noticeDialog = false; confirmNotice()">{{ t('group.notice.confirm') }}</v-btn>
          <v-btn variant="text" @click="noticeDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <div ref="listRef" class="flex-grow-1 overflow-y-auto wx-scroll wx-msg-area" @scroll.passive="onMsgScroll">
      <div ref="listInnerRef" class="wx-msg-inner">

      <v-btn
        v-if="hasMoreHistory"
        class="mx-auto my-2"
        color="primary"
        :loading="store.historyLoading"
        size="x-small"
        variant="text"
        @click="loadEarlier"
      >{{ t('chat.load.earlier') }}</v-btn>

      <div v-if="firstLoading" class="wx-msg-loading">
        <span class="wx-msg-loading-dot" />
        <span class="wx-msg-loading-dot" />
        <span class="wx-msg-loading-dot" />
      </div>
      <template v-else-if="groupedByDate.length > 0">

        <template v-for="g in groupedByDate" :key="g.key">
          <div class="wx-time-divider"><span>{{ g.label }}</span></div>

          <message-bubble
            v-for="(m, mi) in g.messages"
            :key="m.localKey ?? m.id"
            :avatar="avatarOf(m.senderId)"
            :is-group="isGroup"
            :me-id="meId"
            :message="m"
            :selected="multiMode && selectedIds.has(m.id)"
            :select-mode="multiMode"
            :sender-name="displayName(m.senderId)"
            :show-time="g.showTimes[mi]"
            :pat-target-name="patTargetName(m)"
            @copied="onCopied"
            @delete="onDelete"
            @favorite="onFavorite"
            @forward="onForward"
            @open-forward="openViewer"
            @preview="openPreview"
            @quote="onQuote"
            @recall="onRecall"
            @retry="onRetry"
            @select="onSelectOne"
            @avatar-tap="onAvatarTap"
            @pat="onPat"
          />
        </template>
      </template>

      <div v-else-if="!hasMoreHistory && !firstLoading" class="d-flex flex-column align-center justify-center pa-8 text-medium-emphasis">
        <div class="text-body-medium">{{ t('sess.empty') }}</div>
        <div class="text-body-small mt-1">{{ t('chat.empty.hint') }}</div>
      </div>

      <div v-if="searchOn && searchKw && groupedByDate.every(g => g.messages.length === 0)" class="text-center text-body-small text-medium-emphasis pa-6">
        {{ t('chat.search.none') }}
      </div>

      <button v-if="newCount > 0" class="wx-new-tip" type="button" @click="jumpToNew">
        <v-icon icon="mdi-chevron-down" size="14" />
        <span>{{ t('chat.newMsgs', { n: newCount }) }}</span>
      </button>
      </div>
    </div>

    <div v-if="quoteDraft && !isSystem" class="wx-quote-preview pa-2 d-flex align-center justify-space-between text-body-small text-medium-emphasis">
      <span class="wx-quote-preview-text">{{ t('chat.replying', { who: quoteDraft.senderName, text: quoteDraft.text }) }}</span>
      <v-btn icon="mdi-close" size="x-small" @click="quoteDraft = null" />
    </div>

    <div v-if="isSystem" class="wx-system-muted text-center text-body-medium">{{ t('sys.notice.mutedInput') }}</div>

    <div v-else-if="muteBanner" class="wx-notice-banner pa-3 text-center text-body-medium">{{ muteBanner }}</div>

    <chat-input-toolbar
      v-else
      :is-group="isGroup"
      :members="groupMembers"
      :placeholder="t('input.message.ph')"
      show-toolbar-above
      ref="toolbarRef"
      @send="onSend"
      @typing="onSelfTyping"
      @poll="openPollDialog"
      @solitaire="openSolitaireDialog"
    />

    <v-dialog v-model="pollDialog" max-width="380" scrollable>
      <v-card>
        <v-card-title class="text-body-large">{{ t('poll.create') }}</v-card-title>
        <v-card-text>
          <v-text-field v-model="pollTitle" autofocus density="compact" :label="t('poll.title.ph')" :placeholder="t('poll.title.ph')" variant="outlined" />
          <div class="d-flex flex-column ga-2">
            <v-text-field
              v-for="(_, i) in pollOptions"
              :key="i"
              v-model="pollOptions[i]"
              density="compact"
              hide-details
              :label="t('poll.option.ph', { n: i + 1 })"
              :placeholder="t('poll.option.ph', { n: i + 1 })"
              variant="outlined"
            >
              <template #append-inner>
                <v-icon
                  v-if="pollOptions.length > 2"
                  icon="mdi-close-circle"
                  size="18"
                  @click="pollOptions.splice(i, 1)"
                />
              </template>
            </v-text-field>
          </div>
          <v-btn
            class="mt-2"
            color="primary"
            density="compact"
            :disabled="pollOptions.length >= 20"
            prepend-icon="mdi-plus"
            variant="text"
            @click="pollOptions.push('')"
          >{{ t('poll.addOption') }}</v-btn>

          <div v-if="pollDuplicate" class="text-body-small text-error">{{ t('poll.duplicate') }}</div>
          <v-checkbox v-model="pollMulti" class="mt-0" color="primary" density="compact" hide-details :label="t('poll.multi')" />
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="pollDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!pollValid" :loading="pollCreating" @click="createPoll">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="solitaireDialog" max-width="380">
      <v-card>
        <v-card-title class="text-body-large">{{ t('solitaire.create') }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model="solitaireTitle"
            autofocus
            density="compact"
            :label="t('solitaire.title.ph')"
            :placeholder="t('solitaire.title.ph')"
            variant="outlined"
          />
          <v-textarea
            v-model="solitaireNote"
            auto-grow
            density="compact"
            :label="t('solitaire.note.optional')"
            :placeholder="t('solitaire.note.optional.ph')"
            rows="2"
            variant="outlined"
          />
          <div class="text-body-small text-medium-emphasis mt-1">{{ t('solitaire.createHint') }}</div>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="solitaireDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!solitaireValid" :loading="solitaireCreating" @click="createSolitaire">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <media-previewer v-model="previewOpen" :alt="previewAlt" :file-name="previewName" :kind="previewKind" :url="previewUrl" />

    <forward-picker
      v-model="forwardOpen"
      :exclude-conv-id="convId"
      :mode="forwardMode === 'single' ? 'single' : 'multi'"
      :sending="forwardSending"
      :sessions="store.sessions"
      @confirm="onForwardConfirm"
    />

    <forward-viewer v-model="viewerOpen" :bundle="viewerBundle" />

    <v-dialog v-model="clearDialog" max-width="300">
      <v-card>
        <v-card-title class="text-body-large">{{ t('sess.clear.title') }}</v-card-title>
        <v-card-text class="text-body-small text-medium-emphasis">{{ t('chat.clear.text') }}</v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="clearDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="red" :loading="clearing" @click="clearMessages">{{ t('sess.clear.btn') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-snackbar v-model="snack" :timeout="1800">{{ snackMsg }}</v-snackbar>
  </v-sheet>
</template>

<script setup lang="ts">
  import type { Conversation, Group, Message } from '@/types'
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import ChatInputToolbar from '@/components/ChatInputToolbar.vue'
  import ForwardPicker from '@/components/ForwardPicker.vue'
  import ForwardViewer from '@/components/ForwardViewer.vue'
  import MediaPreviewer from '@/components/MediaPreviewer.vue'
  import MessageBubble from '@/components/MessageBubble.vue'
  import UserAvatar from '@/components/UserAvatar.vue'

  type ForwardBundle = { v?: number, msgs: Array<{ s?: string, t?: number, k: string, c?: string, f?: string, fs?: number, i?: string, e?: string, a?: string }> }
  import { api } from '@/lib/api'
  import { confirm } from '@/lib/confirm'
  import { isPageMode } from '@/lib/device'
  import { fileUrl, isFileExpired } from '@/lib/files'
  import { previewKindOf, type PreviewKind } from '@/lib/media'
  import { t } from '@/lib/i18n'
  import { sendTyping } from '@/lib/signalr'
  import { avatarColor, messageSummary, timeLabel, unescapeEntities } from '@/lib/utils'
  import { useAuthStore } from '@/stores/auth'
  import { useContactsStore } from '@/stores/contacts'
  import { useConversationsStore } from '@/stores/conversations'
  import { usePollsStore } from '@/stores/polls'
  import { useSolitairesStore } from '@/stores/solitaires'
  import { SYSTEM_CONV_ID } from '@/types'

  const route = useRoute()
  const router = useRouter()
  const store = useConversationsStore()
  const auth = useAuthStore()
  const contacts = useContactsStore()

  const isMobile = isPageMode
  const meId = computed(() => auth.user?.id ?? 'me')

  const convId = computed(() => String(route.params.id ?? ''))
  const session = computed(() => store.sessions.find(s => s.id === convId.value))
  const isGroup = computed(() => session.value?.kind === 'group')
  const isSystem = computed(() => convId.value === SYSTEM_CONV_ID || session.value?.kind === 'system')
  const title = computed(() => {
    if (isSystem.value) return t('sys.notice.title')
    return session.value?.title ?? t('chat.fallback.title')
  })

  const myGroupMember = computed(() => group.value?.members.find(m => m.userId === meId.value))
  const amMuted = computed(() =>
    !!myGroupMember.value?.muted
    || !!(myGroupMember.value?.mutedUntil && new Date(myGroupMember.value.mutedUntil) > new Date()))
  const muteBanner = computed(() => {
    if (!isGroup.value) return ''
    if (amMuted.value) {
      const until = myGroupMember.value?.mutedUntil
      if (until && new Date(until) > new Date()) {
        const mins = Math.max(1, Math.ceil((new Date(until).getTime() - Date.now()) / 60_000))
        return t('chat.muted.me.until', { n: mins })
      }
      return t('chat.muted.me')
    }
    if (group.value?.muteAll && myGroupMember.value?.role === 'member') return t('chat.muted.all')
    return ''
  })

  const peerAvatar = computed(() => session.value?.avatar ?? '')

  const listRef = ref<HTMLElement | null>(null)
  const listInnerRef = ref<HTMLElement | null>(null)
  const previewOpen = ref(false)
  const previewUrl = ref('')
  const previewAlt = ref('')
  const previewKind = ref<PreviewKind>('image')
  const previewName = ref('')

  const toolbarRef = ref<{ append: (t: string) => void, focus: () => void } | null>(null)
  const showMembers = ref(false)
  const quoteDraft = ref<{ senderName: string, text: string, senderId: string, origType: string } | null>(null)
  const forwardOpen = ref(false)
  const snack = ref(false)
  const snackMsg = ref('')

  const noticeConfirmedMe = ref(false)

  const noticeDialog = ref(false)
  const refreshing = ref(false)

  const group = ref<Group | null>(null)
  const groupMembers = computed(() => group.value?.members ?? [])
  // 渲染每条消息时都要查发言人昵称，预先建索引避免逐条 .find 造成 O(消息数 × 群成员数)。
  const memberNameMap = computed<Record<string, string>>(() => {
    const out: Record<string, string> = {}
    for (const m of groupMembers.value) {
      if (m.nickname) out[m.userId] = m.nickname
    }
    return out
  })

  const canManageGroup = computed(() => {
    if (!isGroup.value || !session.value) return false
    const myRole = group.value?.members.find(m => m.userId === meId.value)?.role ?? 'member'
    return myRole === 'owner' || myRole === 'admin'
  })

  const noticeProgress = computed(() => {
    const live = isGroup.value && store.noticeConfirmed[convId.value]
    if (live) return { confirmed: live.confirmed, total: live.total }
    const g = group.value as any
    if (g?.noticeReadCount != null) return { confirmed: g.noticeReadCount, total: g.noticeTotal ?? 0 }
    return { confirmed: 0, total: 0 }
  })

  const nameMap = ref<Record<string, string>>({})
  const avatarMap = ref<Record<string, string>>({})

  const RENDER_CAP = 500
  const displayLimit = ref(60)
  const allMessages = computed<Message[]>(() => store.messagesByConv[convId.value] ?? [])

  function dedupeMessages (list: Message[]): Message[] {
    if (list.length < 2) return list

    const confirmed = new Set<string>()
    for (const m of list) {
      if (!m.pending && m.clientMsgId) confirmed.add(m.clientMsgId)
    }
    const seenId = new Set<string>()
    const seenCid = new Set<string>()
    const out: Message[] = []
    for (const m of list) {
      if (seenId.has(m.id)) continue
      if (m.clientMsgId) {
        if (m.pending && confirmed.has(m.clientMsgId)) continue
        if (!m.pending) {
          if (seenCid.has(m.clientMsgId)) continue
          seenCid.add(m.clientMsgId)
        }
      }
      seenId.add(m.id)
      out.push(m)
    }
    return out
  }

  const visibleMessages = computed(() => {
    const all = allMessages.value

    return dedupeMessages(all.length > displayLimit.value ? all.slice(all.length - displayLimit.value) : all)
  })

  const hasMoreHistory = computed(() => {
    // 已到渲染上限：不再提示「加载更早」。否则点下去只会往 store 里多拉 30 条，但渲染窗口固定 500 条，界面上什么都不会变 —— 用户视角就是「按钮坏了」。
    if (displayLimit.value >= RENDER_CAP) return false
    if (allMessages.value.length > displayLimit.value) return true
    return !!store.historyHasMore[convId.value]
  })

  const initializing = ref(true)
  const firstLoading = computed(() =>
    (initializing.value || store.historyLoading) && allMessages.value.length === 0)

  const loadingEarlier = ref(false)

  async function loadEarlier () {
    if (loadingEarlier.value) return
    loadingEarlier.value = true
    const list = listRef.value
    const beforeH = list?.scrollHeight ?? 0
    suppressScroll = true
    // 会话切换守卫：await 期间用户切到别的会话时，convId 会变 —— 过期运行直接退出，否则会把 A 会话的位移量/窗口状态算到 B 会话头上（跳屏+错窗口）
    const conv = convId.value
    try {
      const lenBefore = allMessages.value.length

      if (store.historyHasMore[conv] && lenBefore <= displayLimit.value) {
        const oldestVisible = visibleMessages.value[0]
        // cap 放大到「可见窗口 + 本页余量」：否则内存 500 条封顶时，刚拉回来的更早消息会被 keep-newest 淘汰掉，翻页永远不刷新
        await store.loadHistory(conv, oldestVisible?.id, { cap: displayLimit.value + 90 })
      }
      if (convId.value !== conv) return

      if (displayLimit.value < RENDER_CAP && allMessages.value.length > displayLimit.value) {
        displayLimit.value = Math.min(RENDER_CAP, displayLimit.value + 60)
      }
      await nextTick(() => {
        const el = listRef.value
        if (!el || convId.value !== conv) return

        const delta = el.scrollHeight - beforeH
        if (delta > 0) el.scrollTop += delta
        else el.scrollTop = 0
      })
    } finally {
      suppressScroll = false
      loadingEarlier.value = false
    }
  }

  function needsTime (prev: Message | undefined, cur: Message): boolean {
    if (!prev) return true
    if (!prev.createdAt || !cur.createdAt) return false
    return (new Date(cur.createdAt).getTime() - new Date(prev.createdAt).getTime()) > 5 * 60 * 1000
  }

  const groupedByDate = computed(() => {
    const msgs = filteredMessages.value

    const groups: { key: string, label: string, messages: Message[], showTimes: boolean[] }[] = []
    let current: { key: string, label: string, messages: Message[], showTimes: boolean[] } | null = null
    for (const m of msgs) {
      const label = timeLabel(m.createdAt)

      if (!current || label !== current.label) {
        // key 带上首条消息 id，避免不同分组出现相同日期标签时 v-for key 冲突。
        current = { key: `${label}|${m.id}`, label, messages: [], showTimes: [] }
        groups.push(current)
      }
      // 时间分隔随分组一次性算好，避免模板每次重渲染都做上千次 Date 解析。
      current.showTimes.push(needsTime(current.messages[current.messages.length - 1], m))
      current.messages.push(m)
    }
    return groups
  })

  const searchOn = ref(false)
  const searchKw = ref('')

  function closeSearch () {
    searchOn.value = false
    searchKw.value = ''
  }

  watch(() => allMessages.value.length, (n, o) => {
    if (searchOn.value && n > (o ?? 0)) closeSearch()
  })

  const filteredMessages = computed(() => {
    const kw = searchKw.value.trim().toLowerCase()
    if (!searchOn.value || !kw) return visibleMessages.value
    return visibleMessages.value.filter(m =>
      (m.content ?? '').toLowerCase().includes(kw)
      || (m.fileName ?? '').toLowerCase().includes(kw))
  })

  const clearDialog = ref(false)
  const clearing = ref(false)

  async function clearMessages () {
    clearing.value = true
    try {
      await api.delete(`/conversations/${convId.value}/messages`)
      // 用 store.clearConversationLocal 统一清「内存 + 会话预览 + IDB 缓存」，否则本地 IDB 里还留着旧消息，重开会话会被 idbGetMessages 回填 → "清空后又刷回来"。
      store.clearConversationLocal(convId.value)
      displayLimit.value = 60
      clearDialog.value = false
      snackMsg.value = t('chat.clear.ok')
    } catch {
      snackMsg.value = t('chat.clear.fail')
    } finally {
      clearing.value = false
      snack.value = true
    }
  }

  function displayName (id: string) {
    if (id === meId.value) return t('msg.pat.me')
    return nameMap.value[id] ?? memberNameMap.value[id] ?? (isGroup.value ? t('msg.pat.group') : t('msg.pat.other'))
  }

  function avatarOf (id: string) {

    if (id === meId.value) return auth.user?.avatar ?? ''
    return avatarMap.value[id] ?? ''
  }

  function patTargetName (m: Message): string {
    const targetId = m.patTarget
    if (!targetId) return ''
    if (targetId === meId.value) return t('msg.pat.me')
    return displayName(targetId)
  }

  function onAvatarTap (m: Message) {
    const targetId = m.senderId
    if (!targetId || targetId === meId.value || targetId === 'system' || isSystem.value) return
    if (isGroup.value && session.value) {
      router.push({
        name: 'contact-profile',
        params: { id: targetId },
        query: { from: 'group', gid: session.value.memberId, convId: convId.value },
      })
    } else {
      router.push({ name: 'contact-profile', params: { id: targetId } })
    }
  }

  function onPat (m: Message) {
    const targetId = m.senderId
    if (!targetId || targetId === meId.value || targetId === 'system' || isSystem.value || !session.value) return
    const payload: Partial<Message> = { type: 'pat', patTarget: targetId }
    store.send(session.value, payload).catch(() => {
      snackMsg.value = t('chat.pat.fail')
      snack.value = true
    })
    scrollBottom()
  }

  const typingUser = ref<{ userId: string, at: number } | null>(null)
  let typingClearTimer: ReturnType<typeof setTimeout> | null = null
  watch(() => store.typingBy[convId.value], t => {
    if (!t || isGroup.value) { typingUser.value = null; return }
    typingUser.value = t
    if (typingClearTimer) clearTimeout(typingClearTimer)

    typingClearTimer = setTimeout(() => { typingUser.value = null }, 5000)
  })
  const typingName = computed(() => typingUser.value
    ? (nameMap.value[typingUser.value.userId] || t('msg.pat.other'))
    : '')

  function onSelfTyping () {

    if (isGroup.value) return
    if (convId.value) void sendTyping(convId.value)
  }

  const pollDialog = ref(false)
  const pollTitle = ref('')
  const pollOptions = ref<string[]>(['', ''])
  const pollMulti = ref(false)
  const pollCreating = ref(false)

  const pollCleanOptions = computed(() => pollOptions.value.map(o => o.trim()).filter(o => o.length > 0))

  const pollDuplicate = computed(() => {
    const opts = pollCleanOptions.value
    return opts.length >= 2 && new Set(opts).size < opts.length
  })
  const pollValid = computed(() =>
    pollTitle.value.trim().length > 0
    && pollCleanOptions.value.length >= 2
    && !pollDuplicate.value)

  function openPollDialog () {
    pollTitle.value = ''
    pollOptions.value = ['', '']
    pollMulti.value = false
    pollDialog.value = true
  }

  async function createPoll () {
    if (!pollValid.value || !isGroup.value || pollCreating.value) return
    pollCreating.value = true
    try {
      const res = await api.post(`/groups/${convId.value}/polls`, {
        title: pollTitle.value.trim(),
        options: pollOptions.value.map(o => o.trim()).filter(o => o),
        multi: pollMulti.value,
      })
      pollDialog.value = false

      let s = session.value
      if (!s) {
        s = {
          id: convId.value,
          kind: 'group',
          title: title.value,
          avatar: '',
          memberId: convId.value,
          unread: 0,
          pinned: false,
          muted: false,
        } as Conversation
      }

      store.send(s, { type: 'poll', content: res.data.id } as Partial<Message>).catch((err: any) => {
        snackMsg.value = err?.response?.data?.error ?? t('msg.send.failed')
        snack.value = true
      })
      usePollsStore().load(convId.value)
      snackMsg.value = t('poll.create.ok')
      snack.value = true
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('poll.create.fail')
      snack.value = true
    } finally {
      pollCreating.value = false
    }
  }

  const solitaireDialog = ref(false)
  const solitaireTitle = ref('')
  const solitaireNote = ref('')
  const solitaireCreating = ref(false)
  const solitaireValid = computed(() => solitaireTitle.value.trim().length > 0)

  function openSolitaireDialog () {
    solitaireTitle.value = ''
    solitaireNote.value = ''
    solitaireDialog.value = true
  }

  async function createSolitaire () {
    if (!solitaireValid.value || !isGroup.value || solitaireCreating.value) return
    solitaireCreating.value = true
    try {
      const res = await api.post(`/groups/${convId.value}/solitaires`, {
        title: solitaireTitle.value.trim(),
        note: solitaireNote.value.trim(),
      })
      solitaireDialog.value = false
      let s = session.value
      if (!s) {
        s = {
          id: convId.value,
          kind: 'group',
          title: title.value,
          avatar: '',
          memberId: convId.value,
          unread: 0,
          pinned: false,
          muted: false,
        } as Conversation
      }
      store.send(s, { type: 'solitaire', content: res.data.id } as Partial<Message>).catch((err: any) => {
        snackMsg.value = err?.response?.data?.error ?? t('msg.send.failed')
        snack.value = true
      })
      useSolitairesStore().load(convId.value)
      snackMsg.value = t('solitaire.created')
      snack.value = true
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('solitaire.fail')
      snack.value = true
    } finally {
      solitaireCreating.value = false
    }
  }

  function onSend (payload: Record<string, any>) {
    // 系统通知为只读禁言会话：界面已隐藏输入框，这里再兜底拦截（服务端同样拒绝）
    if (isSystem.value) return

    let s = session.value
    if (!s) {
      s = {
        id: convId.value,
        kind: isGroupFromRoute() ? 'group' : 'private',
        title: title.value,
        avatar: '',
        memberId: isGroupFromRoute() ? (group.value?.id ?? convId.value) : convId.value,
        unread: 0,
        pinned: false,
        muted: false,
      } as Conversation
    }
    if (!s) return
    if (quoteDraft.value) payload.quoteJson = JSON.stringify(quoteDraft.value)
    quoteDraft.value = null

    if (searchOn.value) closeSearch()

    store.send(s, payload as Partial<Message>).catch((error: any) => {

      const err = error?.response?.data?.error
      if (err) {
        snackMsg.value = err
        snack.value = true
      }
    })

    scrollBottom()
  }

  function isGroupFromRoute () {
    return group.value?.id === convId.value
  }

  async function onRetry (m: Message) {
    if (!m.localKey) return
    await store.retrySend(convId.value, m.localKey)
  }

  function onCopied (_text: string) {
    snackMsg.value = t('common.copied')
    snack.value = true
  }

  const multiMode = ref(false)
  const selectedIds = ref<Set<string>>(new Set())

  const selectableMessages = computed(() =>
    allMessages.value.filter(m => m.type !== 'system' && m.type !== 'pat'))

  const allSelected = computed(() =>
    selectableMessages.value.length > 0
    && selectableMessages.value.every(m => selectedIds.value.has(m.id)))

  function toggleSelectAll () {
    const next = new Set(selectedIds.value)
    if (allSelected.value) selectableMessages.value.forEach(m => next.delete(m.id))
    else selectableMessages.value.forEach(m => next.add(m.id))
    selectedIds.value = next
  }

  function onSelectOne (m: Message) {
    multiMode.value = true
    const next = new Set(selectedIds.value)
    if (next.has(m.id)) next.delete(m.id)
    else next.add(m.id)
    selectedIds.value = next
  }

  function exitMulti () {
    multiMode.value = false
    selectedIds.value = new Set()
  }

  async function batchDelete () {
    const ids = [...selectedIds.value]
    if (ids.length === 0) return
    const ok = await confirm({
      title: t('chat.multi.delete.title'),
      text: t('chat.multi.delete.text', { n: ids.length }),
      confirmText: t('common.delete'),
    })
    if (!ok) return
    let okn = 0
    for (const id of ids) {
      try {
        await api.delete(`/messages/${id}`)
        okn++
        // 统一走 store.removeMessage：清内存 + 会话预览 + IDB 单条缓存，避免被删消息从本地缓存"刷新回来"。
        store.removeMessage(convId.value, id)
      } catch {  }
    }
    snackMsg.value = t('chat.multi.delete.ok', { n: okn })
    snack.value = true
    exitMulti()
  }

  async function onDelete (m: Message) {
    const ok = await confirm({
      title: t('chat.delete.title'),
      // 确认框里展示的是用户看到的文字：历史数据先解码，否则弹窗里出现 &amp;
      text: t('chat.delete.text', { s: unescapeEntities(m.content ?? m.fileName ?? '').slice(0, 40) || t('chat.msg.placeholder') }),
      confirmText: t('common.delete'),
    })
    if (!ok) return
    try {
      await api.delete(`/messages/${m.id}`)

      store.removeMessage(convId.value, m.id)
      snackMsg.value = t('chat.delete.ok')
      snack.value = true
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('chat.delete.fail')
      snack.value = true
    }
  }

  function onFavorite (_m: Message, result: 'added' | 'removed' | 'failed', errorText?: string) {
    snackMsg.value = result === 'added'
      ? t('chat.fav.ok')
      : (result === 'removed'
        ? t('chat.fav.removed')
        : (errorText ?? t('msg.fav.fail')))
    snack.value = true
  }

  function onQuote (m: Message) {

    if (isSystem.value || m.senderId === 'system' || m.type === 'system' || m.type === 'pat' || m.recalled) return

    const text = m.type === 'text' ? (unescapeEntities(m.content) || t('chat.msg.placeholder')) : messageSummary(m)
    // 引用快照会发给会话内其他人：自己的消息要用真实昵称，不能存成「我」
    const senderName = m.senderId === meId.value
      ? (auth.user?.nickname || t('msg.pat.me'))
      : displayName(m.senderId)
    quoteDraft.value = {
      senderName,
      text,
      senderId: m.senderId,
      origType: m.type,
    }

    nextTick(() => {
      toolbarRef.value?.focus()
      scrollBottom()
    })
  }

  async function onRecall (m: Message) {
    if (m.senderId !== meId.value) return
    await store.recall(m)
  }

  async function openPreview (m: Message) {
    if (m.imageId) {

      const kind = mediaKind(m)
      if (kind === 'unsupported') return
      previewKind.value = kind
      previewName.value = m.type === 'file' ? (m.fileName || '') : ''
      if (m.type === 'file') previewAlt.value = m.fileName || ''
      const url = await fileUrl(m.imageId)
      if (!url) {
        if (await isFileExpired(m.imageId)) {
          snackMsg.value = t('msg.file.expired')
          snack.value = true
        }
        return
      }
      previewUrl.value = url
      previewOpen.value = true
    }
  }

  function mediaKind (m: Message): PreviewKind {
    if (m.type === 'image') return 'image'
    if (m.type !== 'file') return 'image'
    return previewKindOf(m.fileName)
  }

  function onForward (m: Message) {
    if (!forwardable(m)) {
      snackMsg.value = t('chat.forward.unsupported')
      snack.value = true
      return
    }
    forwardSource.value = [m]
    forwardMode.value = 'single'
    forwardOpen.value = true
  }

  const forwardMode = ref<'single' | 'multi-one' | 'merged'>('single')
  const forwardSource = ref<Message[]>([])
  const forwardSending = ref(false)
  const viewerOpen = ref(false)
  const viewerBundle = ref<ForwardBundle | null>(null)

  function forwardable (m: Message) {
    return m.type !== 'poll' && m.type !== 'solitaire' && m.type !== 'pat' && m.type !== 'system'
  }

  function startForward (mode: 'multi-one' | 'merged') {
    const picked = [...selectedIds.value]
      .map(id => allMessages.value.find(x => x.id === id))
      .filter((m): m is Message => !!m)
    const msgs = picked.filter(forwardable).reverse()
    if (msgs.length === 0) {
      snackMsg.value = t('chat.forward.unsupported')
      snack.value = true
      return
    }
    if (picked.length - msgs.length > 0) {
      snackMsg.value = t('chat.forward.skipped', { n: picked.length - msgs.length })
      snack.value = true
    }
    forwardSource.value = msgs
    forwardMode.value = mode
    forwardOpen.value = true
  }

  function forwardPayload (m: Message): Partial<Message> | null {
    if (m.type === 'poll' || m.type === 'solitaire' || m.type === 'system') return null
    if (m.type === 'forward') return { type: 'forward', content: '[聊天记录]', forwardJson: m.forwardJson }
    if (m.type === 'quote' || m.type === 'text') return { type: 'text', content: m.content }
    const payload: Partial<Message> = { type: m.type }
    if (m.type === 'image') payload.imageId = m.imageId
    if (m.type === 'file') {
      payload.fileName = m.fileName
      payload.fileSize = m.fileSize
    }
    if (m.type === 'sticker') payload.stickerEmoji = m.stickerEmoji
    return payload
  }

  function buildBundle (msgs: Message[]): ForwardBundle {
    return {
      v: 1,
      msgs: msgs.map(m => ({
        s: m.senderId === meId.value ? (auth.user?.nickname || t('msg.pat.me')) : displayName(m.senderId),
        t: new Date(m.createdAt).getTime(),
        k: m.type === 'quote' ? 'text' : m.type,
        c: m.content,
        f: m.fileName,
        fs: m.fileSize,
        i: m.imageId,
        e: m.stickerEmoji,
        a: avatarOf(m.senderId) || undefined,
      })),
    }
  }

  async function onForwardConfirm (targets: Conversation[]) {
    if (targets.length === 0 || forwardSending.value) return
    forwardSending.value = true
    let fail = 0
    let lastError = ''
    try {
      for (const conv of targets) {
        try {
          if (forwardMode.value === 'merged') {
            await store.send(conv, {
              type: 'forward',
              content: '[聊天记录]',
              forwardJson: JSON.stringify(buildBundle(forwardSource.value)),
            } as Partial<Message>)
          } else {
            for (const m of forwardSource.value) {
              // 拍一拍跨会话 patTarget 非法：降级为一条文本保留语义
              if (m.type === 'pat') {
                const who = m.senderId === meId.value ? t('msg.pat.me') : displayName(m.senderId)
                await store.send(conv, { type: 'text', content: t('msg.pat', { who, target: displayName(m.patTarget ?? '') }) })
                continue
              }
              const payload = forwardPayload(m)
              if (!payload) continue
              await store.send(conv, payload)
            }
          }
        } catch (err: any) {
          fail++
          lastError = err?.response?.data?.error ?? ''
        }
      }
      if (fail === 0) {
        snackMsg.value = t('chat.forward.okMulti', { n: targets.length })
        snack.value = true
        forwardOpen.value = false
        if (multiMode.value) exitMulti()
      } else {
        snackMsg.value = lastError || t('chat.forward.failSome', { n: fail })
        snack.value = true
      }
    } finally {
      forwardSending.value = false
    }
  }

  function openViewer (m: Message) {
    try {
      viewerBundle.value = m.forwardJson ? (JSON.parse(m.forwardJson) as ForwardBundle) : null
    } catch {
      viewerBundle.value = null
    }
    viewerOpen.value = true
  }

  async function toggleMute () {
    if (!session.value) return
    const next = !session.value.muted
    try {
      await store.toggleMute(convId.value, next)
      session.value.muted = next
      snackMsg.value = next ? t('chat.mute.on') : t('chat.mute.off')
      snack.value = true
    } catch { snackMsg.value = t('chat.op.fail') }
  }

  async function togglePin () {
    if (!session.value) return
    const next = !session.value.pinned
    try {
      await store.togglePin(convId.value, next)
      session.value.pinned = next
      snackMsg.value = next ? t('chat.pin.on') : t('chat.pin.off')
      snack.value = true
    } catch { snackMsg.value = t('chat.op.fail') }
  }

  async function toggleFold () {
    if (!session.value || !isGroup.value) return
    const next = !session.value.folded
    try {
      await store.toggleFold(convId.value, next)

      snackMsg.value = next ? t('chat.fold.on') : t('chat.fold.off')
      snack.value = true
      router.push({ name: 'chat' })
    } catch { snackMsg.value = t('chat.op.fail') }
  }

  async function loadGroup () {
    if (!isGroup.value || !session.value) return
    try {
      const res = await api.get(`/groups/${session.value.memberId}`)
      group.value = res.data

      noticeConfirmedMe.value = !!(res.data as any).noticeReadByMe
      for (const m of res.data.members as Group['members']) {
        nameMap.value[m.userId] = m.nickname
        avatarMap.value[m.userId] = m.avatar
      }
    } catch {  }
  }

  watch(
    () => store.noticeVersion[convId.value],
    async v => {
      if (v == null || !isGroup.value) return
      await loadGroup()
    },
  )

  async function confirmNotice () {
    if (!session.value || noticeConfirmedMe.value) return
    try {
      const res = await api.post(`/groups/${session.value.memberId}/notice/confirm`)
      noticeConfirmedMe.value = true
      const g = group.value as any
      if (g) {
        g.noticeReadCount = res.data?.confirmed ?? (g.noticeReadCount ?? 0)
        g.noticeTotal = res.data?.total ?? g.noticeTotal
      }
    } catch {
      // 后端暂未部署新接口：退化为本地标记，避免一直卡在「确认」按钮
      noticeConfirmedMe.value = true
    }
  }

  function openGroupMembers () {
    if (!isGroup.value || !session.value) return
    showMembers.value = false
    router.push({ name: 'group', params: { id: session.value.memberId }, query: { convId: convId.value } })
  }

  async function refreshMessages () {
    refreshing.value = true
    try {
      await store.refreshConversation(convId.value)

      if (isGroup.value && session.value) await loadGroup()
    } finally {
      refreshing.value = false
    }
  }

  async function loadNames () {
    if (isSystem.value) {
      nameMap.value['system'] = t('sys.notice.title')
      return
    }
    if (isGroup.value || !session.value) return
    // 慢网络下白加一个来回；store 为空才回退拉一次
    const local = contacts.items.find(c => c.user?.id === session.value!.memberId)
    if (local) {
      nameMap.value[local.user.id] = local.remark || local.user.nickname
      avatarMap.value[local.user.id] = local.user.avatar
      return
    }
    const res = await api.get('/contacts').catch(() => null)
    if (res) {
      for (const c of res.data) {
        if (c.user?.id === session.value.memberId) {
          nameMap.value[c.user.id] = c.remark || c.user.nickname
          avatarMap.value[c.user.id] = c.user.avatar
          break
        }
      }
    }
  }

  function goBack () {
    router.push({ name: 'chat' })
  }

  const reduceMotion = typeof window !== 'undefined'
    && !!window.matchMedia?.('(prefers-reduced-motion: reduce)').matches

  let bottomObserver: ResizeObserver | null = null

  function stopBottomFollow () {
    if (bottomObserver) {
      bottomObserver.disconnect()
      bottomObserver = null
    }
  }

  function scrollBottom (smooth = true) {
    nextTick(() => {
      const el = listRef.value
      if (!el) return
      const distance = el.scrollHeight - el.scrollTop - el.clientHeight
      if (smooth && !reduceMotion && distance < 600) {
        el.scrollTo({ top: el.scrollHeight, behavior: 'smooth' })
      } else {
        el.scrollTop = el.scrollHeight
      }
      atBottom.value = true
      newCount.value = 0
    })
  }

  const atBottom = ref(true)
  const newCount = ref(0)

  let lastScrollTop = 0

  let earlierCooldownUntil = 0

  function onMsgScroll () {

    if (scrollRaf) return
    scrollRaf = requestAnimationFrame(() => {
      scrollRaf = 0
      const el = listRef.value
      if (!el || suppressScroll) return
      const top = el.scrollTop

      const goingUp = top < lastScrollTop - 2
      lastScrollTop = top
      const distance = el.scrollHeight - top - el.clientHeight
      atBottom.value = distance < 60
      if (atBottom.value) newCount.value = 0

      if (goingUp
        && top < 80
        && hasMoreHistory.value
        && !firstLoading.value
        && !loadingEarlier.value
        && Date.now() >= earlierCooldownUntil) {
        earlierCooldownUntil = Date.now() + 800
        void loadEarlier()
      }
    })
  }

  function jumpToNew () {
    scrollBottom()

    const cid = convId.value
    if (cid) {
      store.markRead(cid)
      void api.put(`/conversations/${cid}`, { read: true }).catch(() => {})
    }
  }

  function settleToBottom () {
    stopBottomFollow()
    atBottom.value = true
    newCount.value = 0
    nextTick(() => {
      const el = listRef.value
      if (!el) return
      el.scrollTop = el.scrollHeight
      const inner = listInnerRef.value
      if (!inner || typeof ResizeObserver === 'undefined') return
      // 只在内容高度真实变化时贴底，替代逐帧轮询：无强制布局开销，且用户上滑离开底部后 atBottom 变 false，回调自然跳过，不会把正在查看历史的视口拽回底部。
      bottomObserver = new ResizeObserver(() => {
        if (!atBottom.value) return
        const box = listRef.value
        if (box) box.scrollTop = box.scrollHeight
      })
      bottomObserver.observe(inner)
    })
  }

  function onMediaLoad () {
    if (!atBottom.value) return
    scrollBottom(false)
  }

  let suppressScroll = false

  let scrollRaf = 0

  const lastSignatureRef = ref<string | null>(null)
  watch(() => {
    const list = store.messagesByConv[convId.value]

    const lastId = list && list.length > 0 ? list[list.length - 1]! : null
    return `${list?.length ?? 0}|${lastId?.id ?? ''}`
  }, nv => {
    if (suppressScroll) return
    const [lenStr, lastId] = nv.split('|')
    const len = Number(lenStr)
    const prev = lastSignatureRef.value
    lastSignatureRef.value = nv
    if (prev === null) return
    const [prevLenStr, prevLastId] = prev.split('|')
    const delta = len - Number(prevLenStr)
    if (delta <= 0) {

      if (atBottom.value) scrollBottom(false)
      return
    }

    if (lastId === prevLastId) return
    nextTick(() => {
      const el = listRef.value
      if (!el) return
      if (atBottom.value) {
        scrollBottom()
      } else {
        newCount.value += delta
      }
    })
  })

  const onVisible = () => {
    if (document.visibilityState !== 'visible') return
    const cid = convId.value
    if (!cid || !store.messagesByConv[cid]) return
    store.markRead(cid)
    void api.put(`/conversations/${cid}`, { read: true }).catch(() => {})
  }
  document.addEventListener('visibilitychange', onVisible)
  onBeforeUnmount(() => document.removeEventListener('visibilitychange', onVisible))

  // 离开聊天详情后立刻解除“正在查看”，否则后台新消息会被误判为已读、首页和会话不亮红点
  let openedConvId = ''
  let unmounted = false
  watch(() => route.name, (name) => {
    if (name !== 'chat-detail' && openedConvId && store.activeId === openedConvId) {
      store.leaveConversation(openedConvId)
    }
  })

  // 切会话竞态守卫：A→B 快速导航时两个 watcher 并发执行，若 A 的 openConversation 后完成会把 activeId 覆盖回 A —— 用令牌让过期运行直接退出
  let convSwitchSeq = 0
  watch(() => route.params.id, async () => {
    if (!convId.value) return
    const seq = ++convSwitchSeq
    quoteDraft.value = null
    showMembers.value = false
    noticeConfirmedMe.value = false
    noticeDialog.value = false
    displayLimit.value = 60
    // 切会话：滚动方向基准与翻页冷却一并复位，否则上一个会话的lastScrollTop 会让新会话第一次上滑被判成「向下」，自动翻页失效
    lastScrollTop = 0
    earlierCooldownUntil = 0

    lastSignatureRef.value = null
    newCount.value = 0
    atBottom.value = true

    nameMap.value = {}
    avatarMap.value = {}
    group.value = null
    initializing.value = true
    searchOn.value = route.query.search === '1'

    await store.loadSessions().catch(() => {})
    await loadGroup()
    await loadNames()
    if (seq !== convSwitchSeq || unmounted) return
    openedConvId = convId.value
    try {
      await store.openConversation(convId.value)
    } finally {
      if (seq === convSwitchSeq) initializing.value = false // 失败也要收掉骨架，否则永远转圈
    }
    if (seq === convSwitchSeq) {

      settleToBottom()
    }
  })

  onMounted(async () => {

    listRef.value?.addEventListener('load', onMediaLoad, true)

    document.addEventListener('visibilitychange', onTabVisible)
    window.addEventListener('focus', onWinFocus)
    window.addEventListener('online', onWinFocus)
    searchOn.value = route.query.search === '1'

    await store.loadSessions().catch(() => {})
    await Promise.all([loadGroup(), loadNames()])
    if (unmounted) return

    if (isGroup.value) {
      usePollsStore().load(convId.value)
      useSolitairesStore().load(convId.value)
    }
    openedConvId = convId.value
    try {
      await store.openConversation(convId.value)
    } finally {
      initializing.value = false
    }
    // 首次挂载（从会话列表点进来，组件刚创建）同样要走「持续贴底」，否则只在渲染后滚一次，后续图片撑高就停在中间/顶部。
    settleToBottom()
  })

  let lastCatchUp = 0
  function onTabVisible () {
    if (document.visibilityState !== 'visible') return
    const now = Date.now()
    if (now - lastCatchUp < 3000) return
    lastCatchUp = now
    void refreshOnReturn()
  }

  function onWinFocus () {
    const now = Date.now()
    if (now - lastCatchUp < 5000) return
    lastCatchUp = now
    void refreshOnReturn()
  }

  async function refreshOnReturn () {
    // 仅当本会话确实被打开过才补拉（避免未初始化时误发请求）
    if (!store.messagesByConv[convId.value]) return
    await store.refreshConversation(convId.value)

    if (atBottom.value) scrollBottom(false)
  }

  onBeforeUnmount(() => {
    unmounted = true
    if (openedConvId && store.activeId === openedConvId) {
      store.leaveConversation(openedConvId)
    }
    if (scrollRaf) {
      cancelAnimationFrame(scrollRaf)
      scrollRaf = 0
    }
    stopBottomFollow()
    listRef.value?.removeEventListener('load', onMediaLoad, true)
    document.removeEventListener('visibilitychange', onTabVisible)
    window.removeEventListener('focus', onWinFocus)
    window.removeEventListener('online', onWinFocus)
    // 输入中提示兜底计时器
    if (typingClearTimer) {
      clearTimeout(typingClearTimer)
      typingClearTimer = null
    }
  })
</script>

<style scoped>
.wx-multi-bar {
  display: flex;
  align-items: center;
  gap: 4px;
  padding: 4px 8px;
  background: rgb(var(--v-theme-surface));
  border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
}

.wx-multi-bar :deep(.v-btn) {
  min-width: 0;
  padding: 0 8px;
  flex: none;
}
.wx-multi-bar .text-body-medium {
  white-space: nowrap;
  flex: none;
}

.wx-msg-area {
  position: relative;
}

.wx-typing-tip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  margin-left: 10px;
  font-size: 12px;
  color: rgb(var(--v-theme-wechat-text-secondary));
  white-space: nowrap;
  align-self: center;
}

.wx-typing-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--dm-primary, #07C160);
  animation: wx-typing-blink 1s infinite;
}

@keyframes wx-typing-blink {
  50% { opacity: 0.2; }
}

.wx-new-tip {
  position: sticky;
  bottom: 12px;
  z-index: 6;
  display: flex;
  align-items: center;
  gap: 2px;
  width: max-content;
  margin-left: auto;
  margin-right: 14px;
  padding: 5px 12px 5px 8px;
  border: none;
  border-radius: 14px;
  background: #fa5151;
  color: #fff;
  font-size: 13px;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.2);
  cursor: pointer;
  animation: wx-tip-in 0.24s ease;
}

@keyframes wx-tip-in {
  from {
    opacity: 0;
    transform: translateY(6px) scale(0.92);
  }

  to {
    opacity: 1;
    transform: translateY(0) scale(1);
  }
}

.wx-msg-area {
  background: rgb(var(--v-theme-wechat-chat-bg));

  padding: 12px 0 16px;
  display: flex;
  flex-direction: column;

  overflow-x: hidden;
  overscroll-behavior-x: contain;
}

.wx-msg-loading {
  display: flex;
  flex-direction: row;
  flex-wrap: nowrap;
  align-items: center;
  justify-content: center;
  gap: 8px;
  width: 100%;
  padding: 26px 0;
}

.wx-msg-loading-dot {
  display: block;
  flex: 0 0 auto;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: #9ba1a6;
  opacity: 0.35;
  animation: wx-msg-dot 1.1s ease-in-out infinite;
}

.wx-msg-loading-dot:nth-child(2) { animation-delay: 0.18s; }

.wx-msg-loading-dot:nth-child(3) { animation-delay: 0.36s; }

@keyframes wx-msg-dot {
  0%, 100% { opacity: 0.3; }
  50% { opacity: 1; }
}

.wx-chat-bar {
  border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
}

.wx-sys-chat-avatar {
  width: 30px;
  height: 30px;
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: linear-gradient(135deg, #ff9d3c, #f25c05);
}

.wx-system-muted {
  padding: 14px 16px;
  border-top: 1px solid rgb(var(--v-theme-wechat-divider));
  background: rgba(128, 128, 128, 0.08);
  color: rgba(var(--v-theme-on-surface), 0.55);
  user-select: none;
  letter-spacing: 0.02em;
}

.wx-group-panel {
  z-index: 20;
}

  .wx-quote-preview {
    background: rgba(128, 128, 128, 0.08);
    border-top: 1px solid rgb(var(--v-theme-wechat-divider));
  }

  .wx-quote-preview-text {
    word-break: break-word;
    overflow-wrap: anywhere;
    min-width: 0;
  }

  .wx-notice-banner {
    background: rgba(7, 193, 96, 0.08);
    border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
  }

  .wx-notice-collapsed {
    cursor: pointer;
    border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
  }
  .wx-notice-collapsed:hover {
    background: rgba(7, 193, 96, 0.06);
  }
</style>
