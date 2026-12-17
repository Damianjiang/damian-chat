<template>
  <v-sheet class="wx-chat-surface wx-panes" flat>
    <div class="wx-pane-header d-flex align-center justify-space-between pa-2">
      <span class="wx-pane-title">{{ t('login.brand') }}</span>

      <div class="d-flex align-center gap-1 ml-auto">
        <v-btn
          :icon="theme.isDark ? 'mdi-weather-night' : 'mdi-white-balance-sunny'"
          :title="t('appearance.toggle')"
          size="small"
          variant="text"
          @click="toggleTheme"
        />
        <v-btn icon="mdi-magnify" size="small" variant="text" @click="search = true" />

        <v-menu location="bottom end">
          <template #activator="{ props }">
            <v-btn icon="mdi-plus-circle-outline" size="small" variant="text" v-bind="props" />
          </template>

          <v-list density="compact" width="180">
            <v-list-item @click="createGroup">
              <template #prepend><v-icon icon="mdi-message-badge-outline" size="20" /></template>
              <v-list-item-title>{{ t('group.create') }}</v-list-item-title>
            </v-list-item>

            <v-list-item @click="router.push({ name: 'contacts' })">
              <template #prepend><v-icon icon="mdi-account-plus-outline" size="20" /></template>
              <v-list-item-title>{{ t('discovery.add') }}</v-list-item-title>
            </v-list-item>

            <v-list-item @click="router.push({ name: 'discovery' })">
              <template #prepend><v-icon icon="mdi-qrcode-scan" size="20" /></template>
              <v-list-item-title>{{ t('discovery.scan') }}</v-list-item-title>
            </v-list-item>
          </v-list>
        </v-menu>
      </div>
    </div>

    <v-dialog v-model="search" max-width="420" scrollable>
      <v-card>
        <div class="d-flex align-center ga-1 px-2 pt-2">
          <v-text-field
            v-model="kw"
            autofocus
            class="flex-grow-1"
            clearable
            hide-details
            :placeholder="t('sess.search.ph')"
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

        <div class="wx-search-body">
          <search-result-list :items="searchResults" @select="onSearchPick" />
        </div>
      </v-card>
    </v-dialog>

    <div class="flex-grow-1 overflow-y-auto wx-scroll">

      <v-list class="wx-folded-entry" lines="one">
        <v-list-item @click="foldedDialog = true">
          <template #prepend>
            <v-avatar color="secondary" :size="40">
              <v-icon icon="mdi-folder-lock-open" />
            </v-avatar>
          </template>

          <template #title>
            <span>{{ t('sess.folded') }}</span>
            <v-badge v-if="foldedGroups.length > 0" class="ml-2" color="wechat-unread" :content="foldedGroups.length" />
          </template>

          <template #append>
            <span class="text-body-small text-medium-emphasis">{{ t('sess.folded.count', { n: foldedGroups.length }) }}</span>
            <v-icon icon="mdi-chevron-right" />
          </template>
        </v-list-item>
      </v-list>

      <session-list :active-id="store.activeId" :sessions="visibleSessions" @open="onOpen" />
    </div>

    <v-dialog v-model="foldedDialog" max-width="440" scrollable>
      <v-card>
        <v-card-title class="text-body-large d-flex align-center gap-2">
          <v-icon color="secondary" icon="mdi-folder-lock-open" />
          {{ t('sess.folded') }}
        </v-card-title>

        <v-list class="pa-0">
          <v-list-item v-for="s in foldedGroups" :key="s.id">
            <template #prepend>
              <user-avatar :nickname="s.title" :size="40" :src="s.avatar" />
            </template>

            <template #title>
              <div class="d-flex align-center">
                <span class="text-truncate">{{ s.title }}</span>
                <v-icon v-if="s.muted" class="ml-1" color="secondary" icon="mdi-volume-off" size="small" />
              </div>
            </template>

            <template #subtitle>
              <span class="text-body-small text-medium-emphasis">
                {{ s.unread > 0 ? t('sess.unread.count', { n: s.unread }) + ' · ' : '' }}{{ t('sess.folded.tag') }}
              </span>
            </template>

            <template #append>
              <v-btn class="mr-1" size="x-small" variant="text" @click="restoreFolded(s)">{{ t('sess.restore') }}</v-btn>
              <v-btn color="primary" size="x-small" variant="text" @click="openFolded(s)">{{ t('sess.open') }}</v-btn>
            </template>
          </v-list-item>

          <v-list-item v-if="foldedGroups.length === 0" class="justify-center" disabled>
            <v-list-item-title class="text-medium-emphasis">{{ t('sess.folded.none') }}</v-list-item-title>
          </v-list-item>
        </v-list>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="foldedDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="groupSheet" fullscreen transition="dialog-bottom-transition">
      <v-card class="wx-group-create">
        <v-toolbar class="wx-group-toolbar" density="compact" flat>
          <v-btn icon="mdi-close" variant="text" @click="groupSheet = false" />
          <v-toolbar-title class="text-body-large font-weight-medium">{{ t('group.create') }}</v-toolbar-title>
          <v-spacer />

          <v-btn color="primary" :disabled="gMembers.length < 2" variant="text" @click="openNameDialog">
            {{ t('common.next') }}
          </v-btn>
        </v-toolbar>

        <v-text-field
          v-model="gQuery"
          class="ma-2"
          clearable
          density="compact"
          hide-details
          :placeholder="t('common.search')"
          prepend-inner-icon="mdi-magnify"
          variant="solo"
        />

        <div class="wx-pick-body">

          <div class="wx-pick-left">
            <v-list bg-color="surface">
              <v-list-item
                v-for="c in filteredFriends"
                :key="c.id"
                class="wx-pick-row"
                @click="toggleMember(uidOf(c))"
              >
                <template #prepend>
                  <v-checkbox-btn
                    color="primary"
                    :model-value="gMembers.includes(uidOf(c))"
                    @click.stop
                    @update:model-value="toggleMember(uidOf(c))"
                  />
                </template>

                <user-avatar :nickname="c.user?.nickname" :size="36" :src="c.user?.avatar" />

                <v-list-item-title>{{ c.remark || c.user?.nickname }}</v-list-item-title>
              </v-list-item>

              <div v-if="filteredFriends.length === 0" class="pa-6 text-center text-medium-emphasis">
                {{ t('group.pick.noFriends') }}
              </div>
            </v-list>
          </div>

          <div class="wx-pick-right">
            <v-list bg-color="surface">
              <v-list-item v-for="id in gMembers" :key="id">
                <user-avatar :nickname="nickOf(id)" :size="36" :src="avatarOf(id)" />

                <v-list-item-title>{{ nickOf(id) }}</v-list-item-title>

                <template #append>
                  <v-btn icon="mdi-close" size="x-small" variant="text" @click="toggleMember(id)" />
                </template>
              </v-list-item>

              <div v-if="gMembers.length === 0" class="pa-6 text-center text-medium-emphasis">
                {{ t('group.pick.hint') }}
              </div>
            </v-list>
          </div>
        </div>

        <div class="d-flex align-center justify-space-between px-4 py-2">
          <v-btn variant="text" @click="toggleSelectAll">
            {{ allSelected ? t('group.pick.unselectAll') : t('group.pick.selectAll') }}
          </v-btn>

          <span class="text-body-medium text-medium-emphasis">{{ t('group.pick.selected', { n: gMembers.length }) }}</span>

          <v-btn color="primary" :disabled="gMembers.length < 2" variant="text" @click="submitGroup">
            {{ t('common.done') }}
          </v-btn>
        </div>
      </v-card>
    </v-dialog>

    <v-dialog v-model="nameDialog" max-width="340">
      <v-card>
        <v-card-title class="text-body-large">{{ t('group.name') }}</v-card-title>

        <v-card-text>
          <v-text-field v-model="gName" autofocus :placeholder="t('group.name')" variant="plain" />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="nameDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" @click="submitGroup">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

  </v-sheet>
</template>

<script setup lang="ts">
  import type { ResultItem } from '@/components/SearchResultList.vue'
  import type { Conversation } from '@/types'
  import { computed, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import SearchResultList from '@/components/SearchResultList.vue'
  import SessionList from '@/components/SessionList.vue'
  import { t } from '@/lib/i18n'
  import { avatarColor } from '@/lib/utils'
  import { useContactsStore } from '@/stores/contacts'
  import { useConversationsStore } from '@/stores/conversations'
  import { useThemeStore } from '@/stores/theme'

  const router = useRouter()
  const store = useConversationsStore()
  const contacts = useContactsStore()
  const theme = useThemeStore()

  function toggleTheme () {
    theme.setMode(theme.isDark ? 'light' : 'dark')
  }

  const search = ref(false)
  const kw = ref('')
  const groupSheet = ref(false)
  const gName = ref('')
  const gMembers = ref<string[]>([])
  const gQuery = ref('')
  const nameDialog = ref(false)
  const foldedDialog = ref(false)

  const foldedGroups = computed(() => store.sessions.filter(s => s.kind === 'group' && s.folded))

  const visibleSessions = computed(() => store.sessions.filter(s => !s.folded && !(s.kind === 'system' && s.hidden)))

  function onOpen (id: string) {
    router.push({ name: 'chat-detail', params: { id } })
  }

  async function restoreFolded (s: Conversation) {
    await store.toggleFold(s.id, false)
  }

  function openFolded (s: Conversation) {
    foldedDialog.value = false
    router.push({ name: 'chat-detail', params: { id: s.id } })
  }

  const searchResults = computed<ResultItem[]>(() => {
    const k = kw.value.trim().toLowerCase()
    if (!k) return []
    const convs = store.sessions
      .map(s => ({ s, title: s.kind === 'system' ? t('sys.notice.title') : s.title }))
      .filter(({ s, title }) => title.toLowerCase().includes(k) && !(s.kind === 'system' && s.hidden))
      .map(({ s, title }) => ({ id: s.id, title, subtitle: t('sess.kind'), unread: s.unread > 0 }))
    const ctts = contacts.items
      .filter(c =>
        (c.user?.nickname ?? '').toLowerCase().includes(k)
        || (c.remark ?? '').toLowerCase().includes(k)
        || (c.user?.wxId ?? '').toLowerCase().includes(k))
      .map(c => ({
        id: c.user?.id ?? c.id,
        title: c.remark || c.user?.nickname || '',
        subtitle: (c.user?.wxId || c.user?.phone) ? t('contacts.tag.phone', { phone: c.user?.wxId || c.user?.phone }) : t('contacts.tag'),
      }))
    return [...convs, ...ctts]
  })

  function closeSearch () {
    search.value = false
    kw.value = ''
  }

  function onSearchPick (it: ResultItem) {
    closeSearch()
    if (store.sessions.some(s => s.id === it.id)) {
      router.push({ name: 'chat-detail', params: { id: it.id } })
    } else {
      router.push({ name: 'contact-profile', params: { id: it.id } })
    }
  }

  const filteredFriends = computed(() => {
    const k = gQuery.value.trim().toLowerCase()
    if (!k) return contacts.items
    return contacts.items.filter(c =>
      (c.user?.nickname ?? '').toLowerCase().includes(k)
      || (c.remark ?? '').toLowerCase().includes(k)
      || (c.user?.wxId ?? '').toLowerCase().includes(k))
  })

  function uidOf (c: { user?: { id: string } | null, id: string }) {
    return c.user?.id ?? c.id
  }

  const contactById = computed(() => {
    const m = new Map<string, typeof contacts.items[number]>()
    for (const c of contacts.items) m.set(c.user?.id ?? c.id, c)
    return m
  })
  function nickOf (id: string) {
    return contactById.value.get(id)?.remark
      || contactById.value.get(id)?.user?.nickname
      || t('group.pick.friend')
  }
  function avatarOf (id: string) {
    return contactById.value.get(id)?.user?.avatar || ''
  }

  const allSelected = computed(() =>
    filteredFriends.value.length > 0
    && filteredFriends.value.every(c => gMembers.value.includes(c.user?.id ?? c.id)))

  function toggleMember (id: string) {
    const i = gMembers.value.indexOf(id)
    if (i === -1) {
      gMembers.value.push(id)
    } else {
      gMembers.value.splice(i, 1)
    }
  }

  function toggleSelectAll () {
    gMembers.value = allSelected.value ? [] : filteredFriends.value.map(c => c.user?.id ?? c.id)
  }

  onMounted(async () => {
    await Promise.allSettled([store.loadSessions(), contacts.load(), contacts.loadGroups()])
  })

  async function createGroup () {
    gQuery.value = ''
    gMembers.value = []
    gName.value = ''
    groupSheet.value = true
  }

  function openNameDialog () {
    nameDialog.value = true
  }

  async function submitGroup () {
    // 群聊下限：至少 2 位好友（服务端同样校验）
    if (gMembers.value.length < 2) return
    try {
      const g = await contacts.createGroup(gName.value || t('group.defaultName'), gMembers.value)
      groupSheet.value = false
      nameDialog.value = false
      await store.loadSessions()
      router.push({ name: 'group', params: { id: g.id } })
    } catch {

      nameDialog.value = false
    }
  }
</script>

<style scoped>
.wx-folded-entry {
  border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
}

.wx-search-body {
  max-height: 60vh;
  overflow-y: auto;
}

.wx-group-create {
  height: 100%;
  display: flex;
  flex-direction: column;
  background: #ededed;
}

.wx-group-toolbar {
  flex: 0 0 auto;
  height: 48px;
}

.wx-group-create > .v-input {
  flex: 0 0 auto;
}

.wx-pick-body {
  display: flex;
  flex: 1 1 auto;
  min-height: 0;
  gap: 10px;
  padding: 0 8px 8px;
  overflow: hidden;
}

.wx-pick-body > .v-list {
  height: 100%;
  overflow-y: auto;
  border-radius: 10px;
}

.wx-pick-left {
  flex: 1 1 58%;
  min-width: 0;
  overflow-y: auto;
  border-radius: 10px;
  background: rgb(var(--v-theme-surface));
}

.wx-pick-right {
  flex: 1 1 42%;
  min-width: 0;
  overflow-y: auto;
  border-radius: 10px;
  background: rgb(var(--v-theme-surface));
}

.wx-pick-row {
  cursor: pointer;
}

@media (max-width: 560px) {
  .wx-pick-body {
    flex-direction: column;
  }

  .wx-pick-left,
  .wx-pick-right {
    flex: 1 1 50%;
    min-height: 140px;
  }

  .wx-pick-left {
    border-bottom-right-radius: 0;
    border-bottom-left-radius: 0;
  }

  .wx-pick-right {
    border-top-left-radius: 0;
    border-top-right-radius: 0;
  }
}
</style>
