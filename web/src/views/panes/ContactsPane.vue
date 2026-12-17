<template>
  <v-sheet class="wx-panes" flat>
    <div class="wx-pane-header pa-2 d-flex flex-column gap-2">
      <div class="wx-pane-titlebar">
        <span class="wx-pane-title">{{ t('nav.contacts') }}</span>

        <v-btn
          class="ml-auto"
          icon="mdi-refresh"
          size="small"
          variant="text"
          :disabled="refreshing"
          @click="refreshAll"
        />
        <v-btn
          icon="mdi-account-plus"
          size="small"
          variant="text"
          @click="addSheet = true"
        />
      </div>

      <v-text-field
        v-model="kw"
        clearable
        density="compact"
        hide-details
        :placeholder="t('contacts.search')"
        prepend-inner-icon="mdi-magnify"
        variant="solo"
      />

      <div class="wx-quick-entries">
        <button class="wx-quick-entry" type="button" @click="requestsSheet = true">
          <span class="wx-quick-icon" style="background:#F7B500">
            <v-icon color="white" icon="mdi-account-alert" size="22" />
            <span v-if="contacts.requests.length > 0" class="wx-quick-badge">{{ contacts.requests.length }}</span>
          </span>
          <span class="wx-quick-label">{{ t('contacts.entry.requests') }}</span>
        </button>
        <button class="wx-quick-entry" type="button" @click="createSheet = true">
          <span class="wx-quick-icon" style="background:#10AEFF">
            <v-icon color="white" icon="mdi-account-multiple-plus" size="22" />
          </span>
          <span class="wx-quick-label">{{ t('contacts.entry.createGroup') }}</span>
        </button>
        <button class="wx-quick-entry" type="button" @click="addSheet = true">
          <span class="wx-quick-icon" style="background:#07C160">
            <v-icon color="white" icon="mdi-account-plus" size="22" />
          </span>
          <span class="wx-quick-label">{{ t('contacts.entry.addFriend') }}</span>
        </button>
      </div>
    </div>

    <div ref="listRef" class="flex-grow-1 overflow-y-auto position-relative wx-scroll">
      <template v-if="keywordMode">
        <search-result-list :items="filtered" @select="openById" />
      </template>

      <template v-else>
        <v-list v-if="contacts.requests.length > 0" class="wx-entry-list wx-stagger">
          <v-list-subheader>{{ t('contacts.new') }}</v-list-subheader>

          <v-list-item v-for="r in contacts.requests" :key="r.id" lines="two">
            <template #prepend>
              <user-avatar :nickname="r.from?.nickname" :size="40" :src="r.from?.avatar" />
            </template>

            <template #title>
              {{ r.from?.nickname }}
            </template>

            <template #subtitle>
              <span class="text-body-small text-medium-emphasis">{{ r.message || t('contacts.request.noMsg') }}</span>
            </template>

            <template #append>
              <v-btn color="primary" size="x-small" :disabled="contacts.acceptingId === r.id" @click="answerRequest(r.id, true)">{{ t('contacts.accept') }}</v-btn>
              <v-btn size="x-small" variant="text" :disabled="contacts.acceptingId === r.id" @click="answerRequest(r.id, false)">{{ t('contacts.reject') }}</v-btn>
            </template>
          </v-list-item>
        </v-list>

        <v-list class="wx-entry-list wx-stagger">

          <v-list-item class="wx-system-notice-row" @click="openSystemNotice">
            <template #prepend>
              <span class="wx-sys-avatar">
                <v-icon color="white" icon="mdi-bullhorn" size="20" />
              </span>
            </template>
            <v-list-item-title>{{ t('sys.notice.title') }}</v-list-item-title>
            <v-list-item-subtitle class="text-body-small">{{ t('sys.notice.contactHint') }}</v-list-item-subtitle>
            <template #append>
              <v-badge
                v-if="systemUnread > 0"
                color="wechat-unread"
                :content="systemUnread > 99 ? '99+' : systemUnread"
                :model-value="true"
              />
              <v-icon v-else icon="mdi-chevron-right" />
            </template>
          </v-list-item>
        </v-list>

        <v-list class="wx-entry-list wx-stagger">

          <v-list-item @click="groupsSheet = true">
            <template #prepend><v-icon color="primary" icon="mdi-account-multiple" /></template>
            <v-list-item-title>{{ t('contacts.groups') }}<span v-if="myGroups.length" class="text-body-small ml-2 text-medium-emphasis">{{ myGroups.length }}</span></v-list-item-title>
            <template #append><v-badge v-if="groupUnread > 0" color="wechat-unread" :content="groupUnread" /><v-icon v-else icon="mdi-chevron-right" /></template>
          </v-list-item>
        </v-list>

        <div v-for="(items, letter) in grouped" :id="`letter-${letter}`" :key="letter">
          <v-list-subheader class="wx-letter-head">{{ letter }}</v-list-subheader>

          <v-list class="wx-stagger">
            <v-list-item
              v-for="c in items"
              :key="c.id"
              class="wx-contact-row"
              @click="openContact(c)"
              @contextmenu.prevent="onContactMenu(c, $event)"
            >
              <template #prepend>
                <user-avatar :nickname="c.user?.nickname" :size="36" :src="c.user?.avatar" />
              </template>

              <template #title>
                <div class="d-flex align-center">
                  <span class="text-truncate" style="min-width: 0">{{ c.remark || c.user?.nickname }}</span>
                  <v-chip v-if="c.blocked" class="ml-2 flex-shrink-0" color="error" size="x-small" variant="flat">{{ t('contacts.blocked.tag') }}</v-chip>
                </div>
                <div class="text-body-small text-medium-emphasis text-truncate">{{ c.user?.wxId || c.user?.phone }}</div>
              </template>
            </v-list-item>
          </v-list>
        </div>
      </template>

      <contact-alpha-index
        v-if="!keywordMode && availableLetters.length > 1"
        class="wx-alpha-float"
        :container="listRef"
        :letters="availableLetters"
        @scroll-to="scrollToLetter"
      />
    </div>

    <ContextMenu
      v-model="contactMenu"
      :x="menuPoint.x" :y="menuPoint.y" :width="180"
    >

      <v-card v-if="menuContact" width="180">
        <v-list density="compact">
          <v-list-item @click="toggleBlockContact">
            <v-list-item-title>{{ menuContact.blocked ? t('contacts.unblock') : t('contacts.block') }}</v-list-item-title>
            <template #append><v-icon :icon="menuContact.blocked ? 'mdi-account-remove' : 'mdi-account-off'" /></template>
          </v-list-item>

          <v-divider />

          <v-list-item class="text-error" @click="removeContact">
            <v-list-item-title>{{ t('contacts.deleteFriend') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-delete-outline" /></template>
          </v-list-item>
        </v-list>
      </v-card>
    </ContextMenu>

    <v-bottom-sheet v-model="addSheet" max-width="440" scrollable>
      <v-card class="pa-4">
        <v-text-field v-model="newPhone" :label="t('contacts.add.account')" :placeholder="t('contacts.add.account.ph')" />
        <v-text-field v-model="newMsg" :label="t('contacts.add.msg')" />

        <div class="d-flex justify-end gap-2 mt-2">
          <v-btn variant="text" @click="addSheet = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!newPhone" @click="submitAdd">{{ t('contacts.add.send') }}</v-btn>
        </div>
      </v-card>
    </v-bottom-sheet>

    <v-bottom-sheet v-model="requestsSheet" max-width="440" scrollable>
      <v-card class="pa-2">
        <div class="d-flex align-center pa-2">
          <span class="text-body-large font-weight-medium">{{ t('contacts.entry.requests') }}</span>
          <v-btn class="ml-auto" icon="mdi-refresh" size="small" variant="text" @click="contacts.loadRequests()" />
        </div>

        <v-list v-if="contacts.requests.length > 0" class="pa-0" lines="two" max-height="320">
          <v-list-item v-for="r in contacts.requests" :key="r.id">
            <template #prepend>
              <user-avatar :nickname="r.from?.nickname" :size="40" :src="r.from?.avatar" />
            </template>
            <template #title>{{ r.from?.nickname }}</template>
            <template #subtitle>
              <span class="text-body-small text-medium-emphasis">{{ r.message || t('contacts.request.noMsg') }}</span>
            </template>
            <template #append>
              <v-btn color="primary" size="x-small" :disabled="contacts.acceptingId === r.id" @click="answerRequest(r.id, true); requestsSheet = false">{{ t('contacts.accept') }}</v-btn>
              <v-btn size="x-small" variant="text" :disabled="contacts.acceptingId === r.id" @click="answerRequest(r.id, false); requestsSheet = false">{{ t('contacts.reject') }}</v-btn>
            </template>
          </v-list-item>
        </v-list>
        <v-empty-state v-else class="pa-6" icon="mdi-account-check" :title="t('contacts.requests.empty')" />

        <div class="d-flex justify-end ga-2 pa-2">
          <v-btn variant="text" @click="requestsSheet = false">{{ t('common.close') }}</v-btn>
        </div>
      </v-card>
    </v-bottom-sheet>

    <v-bottom-sheet v-model="createSheet" max-width="440" scrollable>
      <v-card class="pa-2">
        <div class="text-body-large font-weight-medium pa-2">{{ t('contacts.entry.createGroup') }}</div>

        <v-text-field
          v-model="newGroupName"
          class="pa-2"
          density="compact"
          hide-details
          :label="t('contacts.group.name')"
          variant="solo"
        />

        <div class="text-body-small text-medium-emphasis pa-2">{{ t('contacts.group.pick', { n: picked.length }) }}</div>

        <v-list class="pa-0" max-height="320" lines="two">
          <v-list-item
            v-for="c in contacts.items"
            :key="c.id"
            :active="picked.includes(c.user?.id ?? '')"
            @click="togglePick(c)"
          >
            <template #prepend>
              <user-avatar :nickname="c.user?.nickname" :size="36" :src="c.user?.avatar" />
            </template>
            <template #title>{{ c.remark || c.user?.nickname }}</template>
            <template #append>
              <v-icon :icon="picked.includes(c.user?.id ?? '') ? 'mdi-checkbox-marked' : 'mdi-checkbox-blank-outline'" />
            </template>
          </v-list-item>
          <v-list-item v-if="contacts.items.length === 0" disabled>
            <v-list-item-title class="text-medium-emphasis">{{ t('contacts.group.noFriends') }}</v-list-item-title>
          </v-list-item>
        </v-list>

        <div class="d-flex justify-end ga-2 pa-2">
          <v-btn variant="text" @click="createSheet = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="picked.length < 2 || creating" @click="submitCreateGroup">{{ t('common.confirm') }}</v-btn>
        </div>
      </v-card>
    </v-bottom-sheet>

    <v-bottom-sheet v-model="groupsSheet" max-width="440" scrollable>
      <v-card class="pa-2">
        <div class="text-body-large font-weight-medium pa-2">{{ t('contacts.my.groups') }}</div>

        <div class="pa-2">
          <div class="text-body-small text-medium-emphasis mb-1">{{ t('contacts.join.by.no') }}</div>
          <div class="d-flex align-center ga-2">
            <v-text-field
              v-model="joinNo"
              class="flex-grow-1"
              density="compact"
              hide-details
              :placeholder="t('contacts.join.no.ph')"
              variant="solo"
              @keyup.enter="lookUpJoin"
            />
            <v-btn color="primary" :disabled="!joinNo.trim() || joinBusy" @click="lookUpJoin">{{ t('contacts.join.btn') }}</v-btn>
          </div>

          <div v-if="joinPending" class="mt-2 pa-2 rounded-lg" style="background: rgba(127,127,127,0.1)">
            <div class="text-body-medium font-weight-medium">{{ joinPending.name }}</div>
            <div class="text-caption text-medium-emphasis mb-1">{{ joinPolicyHint(joinPending.policy) }}</div>
            <template v-if="joinPending.policy === 'question'">
              <div class="text-body-small mb-1">{{ joinPending.question }}</div>
              <v-text-field
                v-model="joinAnswer"
                density="compact"
                hide-details
                :placeholder="t('contacts.join.answer.ph')"
                variant="solo"
                @keyup.enter="confirmJoin"
              />
            </template>
            <v-text-field
              v-if="joinPending.policy === 'approve'"
              v-model="joinNote"
              class="mt-1"
              density="compact"
              hide-details
              :placeholder="t('contacts.join.reason.ph')"
              variant="solo"
              @keyup.enter="confirmJoin"
            />
            <div class="d-flex justify-end ga-2 mt-2">
              <v-btn density="compact" variant="text" @click="joinPending = null">{{ t('common.cancel') }}</v-btn>
              <v-btn color="primary" density="compact" :disabled="joinBusy || (joinPending.policy === 'question' && !joinAnswer.trim())" @click="confirmJoin">{{ t('common.confirm') }}</v-btn>
            </div>
          </div>

          <div v-if="joinHint" class="text-caption text-medium-emphasis mt-1">{{ joinHint }}</div>
        </div>

        <v-divider class="my-1" />

        <v-list class="pa-0" lines="two" max-height="320">
          <v-list-item v-for="g in myGroups" :key="g.id" @click="openGroup(g)">
            <template #prepend>
              <user-avatar :nickname="g.name" :size="40" :src="g.avatar" />
            </template>
            <template #title>
              <div class="d-flex align-center">
                <span>{{ g.name }}</span>
                <v-badge v-if="groupUnreadOf(g) > 0" class="ml-2" color="wechat-unread" :content="groupUnreadOf(g)" />
              </div>
              <div class="text-body-small text-medium-emphasis">{{ t('contacts.members.count', { n: g.members?.length ?? 0 }) }}</div>
            </template>
            <template #append><v-icon icon="mdi-chevron-right" /></template>
          </v-list-item>

          <v-list-item v-if="myGroups.length === 0" class="justify-center" disabled>
            <v-list-item-title class="text-medium-emphasis">{{ t('contacts.groups.none') }}</v-list-item-title>
          </v-list-item>
        </v-list>

        <div class="d-flex justify-end ga-2 pa-2">
          <v-btn variant="text" @click="groupsSheet = false">{{ t('common.close') }}</v-btn>
        </div>
      </v-card>
    </v-bottom-sheet>

    <v-snackbar v-model="snack" :timeout="1800">{{ snackMsg }}</v-snackbar>
  </v-sheet>
</template>

<script setup lang="ts">
  import type { Contact, Group } from '@/types'
  import { computed, onMounted, ref, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import ContactAlphaIndex from '@/components/ContactAlphaIndex.vue'
  import SearchResultList from '@/components/SearchResultList.vue'
  import UserAvatar from '@/components/UserAvatar.vue'
  import { avatarColor } from '@/lib/utils'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'
  import { useContactsStore } from '@/stores/contacts'
  import ContextMenu from '@/components/ContextMenu.vue'
  import { confirm } from '@/lib/confirm'
  import { useConversationsStore } from '@/stores/conversations'
  import { SYSTEM_CONV_ID } from '@/types'

  const router = useRouter()
  const contacts = useContactsStore()
  const conversations = useConversationsStore()

  const systemUnread = computed(() => conversations.sessions.find(s => s.id === SYSTEM_CONV_ID)?.unread ?? 0)

  async function openSystemNotice () {
    if (!conversations.sessions.some(s => s.id === SYSTEM_CONV_ID)) {
      await conversations.loadSessions().catch(() => {})
    }
    router.push({ name: 'chat-detail', params: { id: SYSTEM_CONV_ID } })
  }

  const kw = ref('')
  const listRef = ref<HTMLElement | null>(null)
  const addSheet = ref(false)
  const newPhone = ref('')
  const newMsg = ref('')
  const snack = ref(false)
  const snackMsg = ref('')

  const refreshing = ref(false)
  async function refreshAll () {
    refreshing.value = true
    try {
      await Promise.allSettled([
        contacts.load(),
        contacts.loadRequests(),
        contacts.loadGroups(),
        conversations.loadSessions(),
      ])
      snackMsg.value = t('common.refreshed')
      snack.value = true
    } finally {
      refreshing.value = false
    }
  }

  const requestsSheet = ref(false)

  const createSheet = ref(false)
  const newGroupName = ref('')
  const picked = ref<string[]>([])
  const creating = ref(false)

  watch(createSheet, v => {
    if (v) {
      picked.value = []
      newGroupName.value = ''
    }
  })
  function togglePick (c: Contact) {
    const id = c.user?.id ?? ''
    if (!id) return
    const i = picked.value.indexOf(id)
    if (i === -1) picked.value.push(id)
    else picked.value.splice(i, 1)
  }
  async function submitCreateGroup () {

    if (picked.value.length < 2) {
      snackMsg.value = t('contacts.group.min')
      snack.value = true
      return
    }
    if (creating.value) return
    creating.value = true
    try {
      const g = await contacts.createGroup(newGroupName.value || t('group.defaultName'), picked.value)
      createSheet.value = false
      newGroupName.value = ''
      picked.value = []
      await contacts.loadGroups().catch(() => {})
      router.push({ name: 'group', params: { id: g.id } })
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('common.op.fail')
      snack.value = true
    } finally {
      creating.value = false
    }
  }

  watch(() => contacts.latestRequest, (r) => {
    if (!r) return
    snackMsg.value = t('contacts.request.incoming', { name: r.from?.nickname ?? t('contacts.peer'), msg: r.message || t('contacts.request.noMsg') })
    snack.value = true
  })

  const groupsSheet = ref(false)

  const joinNo = ref('')
  const joinBusy = ref(false)
  const joinHint = ref('')

  const joinPending = ref<{ id: string, name: string, policy: string, question?: string } | null>(null)
  const joinAnswer = ref('')
  const joinNote = ref('')

  function joinPolicyHint (policy: string) {
    switch (policy) {
      case 'open': return t('group.join.open.desc')
      case 'question': return t('group.join.question.desc')
      case 'none': return t('group.join.none2')
      default: return t('group.join.approve')
    }
  }

  async function lookUpJoin () {
    const no = joinNo.value.trim()
    if (!no) return
    joinBusy.value = true
    joinHint.value = ''
    try {
      const lu = await api.get('/groups/lookup', { params: { no } })
      const g = lu.data
      if (g.iAmMember) {
        joinNo.value = ''
        groupsSheet.value = false
        snackMsg.value = t('contacts.join.iamember')
        snack.value = true
        router.push({ name: 'group', params: { id: g.id } })
        return
      }
      if (g.joinPolicy === 'none') {
        joinHint.value = t('contacts.join.closed')
        return
      }
      if (g.joinPolicy === 'question' || g.joinPolicy === 'approve') {

        joinPending.value = { id: g.id, name: g.name, policy: g.joinPolicy, question: g.joinQuestion }
        joinAnswer.value = ''
        joinNote.value = ''
        return
      }

      await doJoin(g.id, {}, 'open')
    } catch (error: any) {
      const code = error?.response?.status
      if (code === 404) {
        joinHint.value = t('contacts.join.notfound')
      } else {
        joinHint.value = error?.response?.data?.error ?? t('contacts.join.err')
      }
    } finally {
      joinBusy.value = false
    }
  }

  async function confirmJoin () {
    const g = joinPending.value
    if (!g || joinBusy.value) return
    joinBusy.value = true
    try {
      await doJoin(g.id, { note: joinNote.value || undefined, answer: joinAnswer.value || undefined }, g.policy)
    } finally {
      joinBusy.value = false
    }
  }

  async function doJoin (id: string, payload: { note?: string, answer?: string }, policy: string) {
    const res = await api.post(`/groups/${id}/join`, payload)
    joinNo.value = ''
    joinPending.value = null
    groupsSheet.value = false
    if (policy === 'open' || policy === 'question') {

      snackMsg.value = t('contacts.joined.name', { name: id })
      snack.value = true
      await conversations.loadSessions()
      router.push({ name: 'group', params: { id } })
    } else {
      snackMsg.value = res.data?.message ?? t('contacts.join.sent')
      snack.value = true
    }
  }

  const contactMenu = ref(false)
  const menuContact = ref<Contact | null>(null)
  const menuPoint = ref({ x: 0, y: 0 })

  function onContactMenu (c: Contact, e: MouseEvent) {
    menuContact.value = c
    menuPoint.value = { x: e.clientX, y: e.clientY }
    contactMenu.value = true
  }

  async function toggleBlockContact () {
    const c = menuContact.value
    if (!c) return
    const next = !c.blocked
    if (next) {
      const ok = await confirm({
        title: t('contacts.block.confirm'),
        text: t('contacts.block.confirm.text', { name: c.user?.nickname ?? t('contacts.peer') }),
        confirmText: t('contacts.block'),
      })
      if (!ok) return
    } else {
      const ok = await confirm({
        title: t('contacts.unblock.confirm'),
        text: t('contacts.unblock.confirm.text', { name: c.user?.nickname ?? t('contacts.peer') }),
        confirmText: t('contacts.unblock'),
        danger: false,
      })
      if (!ok) return
    }
    try {
      await contacts.toggleBlock(c.id, next)
      snackMsg.value = t(next ? 'contacts.blocked.ok' : 'contacts.unblocked.ok', { name: c.user?.nickname ?? t('contacts.peer') })
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('contacts.op.fail')
    }
    contactMenu.value = false
    snack.value = true
  }

  async function removeContact () {
    const c = menuContact.value
    if (!c) return
    const ok = await confirm({
      title: t('contacts.deleteFriend.confirm'),
      text: t('contacts.deleteFriend.confirm.text', { name: c.user?.nickname ?? t('contacts.peer') }),
      confirmText: t('common.delete'),
    })
    if (!ok) return
    try {
      await contacts.removeFriend(c.id)
      snackMsg.value = t('contacts.deleteFriend.ok', { name: c.user?.nickname ?? '' })
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('contacts.deleteFriend.fail')
    }
    contactMenu.value = false
    snack.value = true
  }

  const keywordMode = computed(() => kw.value.trim().length > 0)

  const groupUnread = computed(() =>

    conversations.sessions.filter(s => s.kind === 'group' && !s.muted).reduce((sum, s) => sum + (s.unread || 0), 0))

  const myGroups = computed(() => contacts.groups)

  function groupUnreadOf (g: Group) {
    const s = conversations.sessions.find(x => x.kind === "group" && x.memberId === g.id)
    return s?.unread || 0
  }

  function openGroup (g: Group) {
    groupsSheet.value = false
    router.push({ name: "group", params: { id: g.id } })
  }

  const filtered = computed(() => {
    const k = kw.value.trim().toLowerCase()
    return contacts.items
      .filter(c =>
        c.user?.nickname?.toLowerCase().includes(k)
        || (c.user?.wxId ?? '').toLowerCase().includes(k)
        || (c.remark ?? '').toLowerCase().includes(k))
      .map(c => ({ id: c.id, title: c.remark || c.user?.nickname || '', subtitle: c.user?.wxId || c.user?.phone }))
  })

  const grouped = computed<Record<string, Contact[]>>(() => {
    const map: Record<string, Contact[]> = {}
    for (const c of contacts.sorted) {
      const key = c.firstLetter || '#'
      if (!map[key]) map[key] = []
      map[key].push(c)
    }
    return map
  })

  function openContact (c: Contact) {
    if (c.user?.id) router.push({ name: 'contact-profile', params: { id: c.user.id } })
  }

  function openById (item: { id: string }) {
    const c = contacts.items.find(x => x.id === item.id)
    if (c) openContact(c)
  }

  const availableLetters = computed(() => Object.keys(grouped.value).slice().sort())

  function scrollToLetter (l: string) {
    const el = listRef.value?.querySelector(`#letter-${l}`)
    el?.scrollIntoView({ behavior: 'smooth', block: 'start' })
  }

  async function answerRequest (id: string, accept: boolean) {
    const target = contacts.requests.find(r => r.id === id)
    try {
      if (accept) await contacts.acceptRequest(id)
      else await contacts.rejectRequest(id)
      snackMsg.value = accept ? t('contacts.request.accepted', { name: target?.from?.nickname ?? t('contacts.peer') }) : t('contacts.request.rejected')
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('contacts.op.retry')
    }
    snack.value = true
  }

  async function submitAdd () {
    try {
      await contacts.addFriend(newPhone.value, newMsg.value)
      snackMsg.value = t('contacts.request.sent')
      addSheet.value = false
      newPhone.value = ''
      newMsg.value = ''
      await contacts.loadRequests()
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('scan.fail')
    }
    snack.value = true
  }

  onMounted(async () => {

    conversations.loadSessions().catch(() => {})
    await Promise.allSettled([contacts.load(), contacts.loadIndex(), contacts.loadRequests(), contacts.loadGroups()])
  })
</script>

<style scoped>

.wx-pane-titlebar {
  position: relative;
  display: flex;
  align-items: center;
  min-height: 32px;
  width: 100%;
}

.wx-alpha-float {
  position: absolute;
  right: 4px;
  top: 50%;
  transform: translateY(-50%);
  z-index: 3;
}

.wx-letter-head {
  position: sticky;
  top: 0;
  z-index: 2;
  background: rgb(var(--v-theme-wechat-chat-bg));

  padding-left: 16px !important;
  min-height: 28px;
  display: flex;
  align-items: center;
  font-size: 12px;
  color: rgb(var(--v-theme-wechat-text-secondary));
}

.wx-entry-list {
  border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
}

.wx-quick-entries {
  display: grid;
  grid-template-columns: repeat(3, 1fr);
  gap: 4px;
  padding: 2px 0;
}
.wx-quick-entry {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 4px 0;
  border: none;
  background: transparent;
  cursor: pointer;
  border-radius: 8px;
}
.wx-quick-entry:active {
  background: rgba(127, 127, 127, 0.12);
}
.wx-quick-icon {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  width: 36px;
  height: 36px;
  border-radius: 9px;
}
.wx-quick-badge {
  position: absolute;
  top: -6px;
  right: -8px;
  min-width: 16px;
  height: 16px;
  padding: 0 4px;
  border-radius: 8px;
  background: rgb(var(--v-theme-wechat-unread));
  color: #fff;
  font-size: 10px;
  line-height: 16px;
  text-align: center;
}
.wx-quick-label {
  font-size: 11px;
  color: rgb(var(--v-theme-wechat-text-secondary));
}

.wx-system-notice-row {
  cursor: pointer;
}

.wx-sys-avatar {
  width: 36px;
  height: 36px;
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  background: linear-gradient(135deg, #ff9d3c, #f25c05);
  box-shadow: 0 1px 4px rgba(242, 92, 5, 0.28);
}
@media (max-height: 680px) {
  .wx-pane-header { padding-top: 4px !important; padding-bottom: 4px !important; }
}
</style>
