<template>
  <v-sheet class="bg-background d-flex flex-column h-100 overflow-hidden" flat>
    <v-toolbar density="compact" flat border="b">
      <v-btn v-if="isMobile" icon="mdi-arrow-left" variant="text" @click="goBack" />
      <v-toolbar-title class="text-subtitle-1 font-weight-medium">{{ t('settings.profile') }}</v-toolbar-title>
    </v-toolbar>

    <div class="flex-grow-1 overflow-y-auto pa-4">
      <div class="d-flex flex-column align-center py-4">
        <user-avatar
          :alt="user?.nickname ?? ''"
          :circle="true"
          :nickname="user?.nickname"
          :size="96"
          :src="user?.avatar"
        />
        <div class="text-h6 font-weight-medium mt-3">{{ user?.nickname ?? t('common.loading') }}</div>
        <div v-if="!isOwn && isFriend" class="d-flex align-center ga-2 mt-1">
          <span class="wx-profile-presence-dot" :class="{ 'is-online': friendOnline }" />
          <span class="text-caption" :class="friendOnline ? 'text-success' : 'text-medium-emphasis'">
            {{ friendOnline ? t('presence.online') : t('presence.offline') }}
          </span>
        </div>
        <div v-if="user?.wxId || user?.phone" class="text-body-2 text-medium-emphasis mt-1">{{ t('me.wxid') }}：{{ user?.wxId || user?.phone }}</div>
      </div>

      <v-card variant="outlined" rounded="lg" class="mb-4">
        <v-card-title class="text-caption text-medium-emphasis">{{ t('profile.details') }}</v-card-title>
        <v-list density="compact" lines="two">
          <v-list-item :title="t('profile.remark')">
            <template #append>
              <v-text-field
                v-if="!isOwn"
                v-model="remarkDraft"
                density="compact"
                hide-details
                :placeholder="t('profile.remark.ph')"
                style="max-width: 150px"
                variant="plain"
              />
              <span v-else class="text-body-2 text-medium-emphasis">{{ auth.user?.nickname || '—' }}</span>
            </template>
          </v-list-item>
          <v-list-item :title="t('me.wxid')">
            <template #append>
              <template v-if="user?.wxId">
                <span class="text-body-2">{{ user.wxId }}</span>
                <v-btn
                  :color="copiedWxId ? 'success' : undefined"
                  :icon="copiedWxId ? 'mdi-check-circle' : 'mdi-content-copy'"
                  size="small"
                  variant="text"
                  @click="copyWxId"
                />
              </template>
              <span v-else class="text-body-2 text-medium-emphasis">—</span>
            </template>
          </v-list-item>
          <v-list-item :title="t('me.region')">
            <template #append>
              <span class="text-body-2 text-medium-emphasis">{{ user?.region || '—' }}</span>
            </template>
          </v-list-item>
          <v-list-item :title="t('profile.signature')">
            <template #append>
              <span class="text-body-2 text-medium-emphasis">{{ user?.signature || '—' }}</span>
            </template>
          </v-list-item>
        </v-list>
        <template v-if="!isOwn">
          <v-divider />
          <v-card-actions>
            <v-btn v-if="dirty" color="medium-emphasis" size="small" variant="text" @click="remarkDraft = remarkOrigin">{{ t('common.cancel') }}</v-btn>
            <v-spacer />
            <v-btn color="primary" size="small" variant="flat" :disabled="!dirty" @click="saveRemark">{{ t('profile.remark.save') }}</v-btn>
          </v-card-actions>
        </template>
      </v-card>

      <div class="d-flex flex-column ga-2">
        <v-btn
          v-if="!isOwn && isFriend"
          block
          color="primary"
          prepend-icon="mdi-chat-outline"
          variant="tonal"
          @click="message"
        >{{ t('profile.message') }}</v-btn>

        <v-btn
          v-if="!isOwn && !isFriend"
          block
          color="primary"
          prepend-icon="mdi-account-plus-outline"
          :loading="adding"
          variant="tonal"
          @click="addFriend"
        >{{ t('profile.addFriend') }}</v-btn>

        <template v-if="!isOwn && isFriend">
          <v-btn
            block
            color="error"
            :prepend-icon="blocked ? 'mdi-account-check-outline' : 'mdi-account-off-outline'"
            :variant="blocked ? 'flat' : 'tonal'"
            @click="toggleBlock"
          >{{ blocked ? t('contacts.unblock') : t('contacts.block') }}</v-btn>

          <v-btn
            block
            color="error"
            prepend-icon="mdi-delete-outline"
            variant="tonal"
            @click="removeFriend"
          >{{ t('common.delete') }}</v-btn>
        </template>
      </div>
    </div>

    <v-snackbar v-model="snack" :timeout="2000">{{ snackMsg }}</v-snackbar>
  </v-sheet>
</template>

<script setup lang="ts">
  import type { User } from '@/types'
  import { computed, onMounted, ref, watch } from 'vue'
  import { useRoute, useRouter } from 'vue-router'
  import { api } from '@/lib/api'
  import { isPageMode } from '@/lib/device'
  import { t } from '@/lib/i18n'
  import { confirm } from '@/lib/confirm'
  import UserAvatar from '@/components/UserAvatar.vue'
  import { useAuthStore } from '@/stores/auth'
  import { useContactsStore } from '@/stores/contacts'
  import { useConversationsStore } from '@/stores/conversations'

  const route = useRoute()
  const router = useRouter()
  const auth = useAuthStore()
  const contacts = useContactsStore()

  const isMobile = isPageMode
  const contactId = computed(() => String(route.params.id ?? ''))
  const isOwn = computed(() => contactId.value === auth.user?.id)

  const user = ref<User | null>(null)
  const remarkDraft = ref('')
  const remarkOrigin = ref('')

  const dirty = computed(() => remarkDraft.value !== remarkOrigin.value)
  const adding = ref(false)

  const isFriend = computed(() =>
    !isOwn.value && contacts.items.some(c => c.user?.id === contactId.value),
  )

  const conversations = useConversationsStore()
  const friendOnline = computed(() => {
    if (isOwn.value || !isFriend.value) return false
    const id = contactId.value
    const c = contacts.items.find(x => x.user?.id === id)
    if (c?.blocked) return false
    return conversations.presence[id] ?? !!user.value?.online
  })

  const blocked = computed(() =>
    contacts.items.find(c => c.user?.id === contactId.value)?.blocked ?? false,
  )

  async function addFriend () {
    if (!user.value) return
    adding.value = true
    try {
      const res = await api.post('/contacts', { userId: user.value.id, message: t('profile.add.msg') })
      snackMsg.value = res.data.status === 'accepted' ? t('scan.added') : t('scan.pending')
      snack.value = true
      await contacts.load()
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('scan.fail')
      snack.value = true
    } finally {
      adding.value = false
    }
  }

  const snack = ref(false)
  const snackMsg = ref('')

  const copiedWxId = ref(false)
  let copyTimer: ReturnType<typeof setTimeout> | null = null

  async function copyWxId () {
    const wxid = user.value?.wxId
    if (!wxid) return
    let ok = false
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(wxid)
        ok = true
      }
    } catch {  }
    if (!ok) {
      try {
        const ta = document.createElement('textarea')
        ta.value = wxid
        ta.style.position = 'fixed'
        ta.style.opacity = '0'
        document.body.appendChild(ta)
        ta.select()
        ok = document.execCommand('copy')
        document.body.removeChild(ta)
      } catch { ok = false }
    }
    if (ok) {
      copiedWxId.value = true
      if (copyTimer) clearTimeout(copyTimer)
      copyTimer = setTimeout(() => { copiedWxId.value = false }, 1500)
    } else {
      snackMsg.value = t('profile.copy.fail')
      snack.value = true
    }
  }

  async function load () {
    if (isOwn.value) {
      user.value = auth.user
      return
    }

    if (contacts.items.length === 0) {
      await contacts.load().catch(() => {})
    }
    const c = contacts.items.find((x: any) => x.user?.id === contactId.value)
    if (c?.user) {
      user.value = c.user
      remarkDraft.value = c.remark ?? ''
      remarkOrigin.value = c.remark ?? ''
      return
    }

    try {
      const res = await api.get(`/users/${contactId.value}`)
      user.value = res.data
    } catch {
      user.value = null
    }
  }

  async function saveRemark () {
    const c = contacts.items.find(x => x.user?.id === contactId.value)
    if (!c) return
    try {
      await contacts.setRemark(c.id, remarkDraft.value)
      remarkOrigin.value = remarkDraft.value
    } catch {

    }
  }
  async function message () {

    const conv = useConversationsStore()
    const s = conv.sessions.find(x => x.kind === 'private' && x.memberId === contactId.value)
    if (s) {
      router.push({ name: 'chat-detail', params: { id: s.id } })
      return
    }
    try {
      const res = await api.post('/conversations', { memberId: contactId.value })
      router.push({ name: 'chat-detail', params: { id: res.data.id } })
    } catch {
      // 兜底：进入后由会话页自行处理
      router.push({ name: 'chat' })
    }
  }

  async function toggleBlock () {
    const c = contacts.items.find(x => x.user?.id === contactId.value)
    if (!c) return
    const next = !c.blocked
    const nick = c.user?.nickname ?? t('contacts.peer')
    if (next) {
      const ok = await confirm({
        title: t('contacts.block.confirm'),
        text: t('contacts.block.confirm.text', { name: nick }),
        confirmText: t('contacts.block'),
      })
      if (!ok) return
    } else {
      const ok = await confirm({
        title: t('contacts.unblock.confirm'),
        text: t('contacts.unblock.confirm.text', { name: nick }),
        confirmText: t('contacts.unblock'),
        danger: false,
      })
      if (!ok) return
    }
    try {
      await contacts.toggleBlock(c.id, next)
      snackMsg.value = next ? t('contacts.blocked.ok', { name: nick }) : t('contacts.unblocked.ok', { name: nick })
      snack.value = true
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('contacts.op.fail')
      snack.value = true
    }
  }

  async function removeFriend () {
    const c = contacts.items.find(x => x.user?.id === contactId.value)
    if (!c) return
    const ok = await confirm({
      title: t('contacts.deleteFriend.confirm'),
      text: t('contacts.deleteFriend.confirm.text', { name: c.user?.nickname ?? t('contacts.peer') }),
      confirmText: t('common.delete'),
    })
    if (!ok) return
    try {
      await contacts.removeFriend(c.id)
      snackMsg.value = t('profile.friendRemoved')
      snack.value = true
      router.push({ name: 'contacts' })
    } catch (error: any) {
      snackMsg.value = error?.response?.data?.error ?? t('contacts.deleteFriend.fail')
      snack.value = true
    }
  }

  function goBack () {

    const from = String(route.query.from ?? '')
    const gid = String(route.query.gid ?? '')
    const convId = String(route.query.convId ?? '')
    if (from === 'group' && gid) {
      if (convId) {
        router.push({ name: 'chat-detail', params: { id: convId } })
        return
      }
      router.push({ name: 'group', params: { id: gid } })
      return
    }
    router.push({ name: 'contacts' })
  }

  onMounted(load)

  watch(contactId, (id, old) => {
    if (!id || id === old) return
    user.value = null
    remarkDraft.value = ''
    remarkOrigin.value = ''
    void load()
  })
</script>

<style scoped>
.wx-profile-presence-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: rgba(148, 163, 184, 0.9);
  display: inline-block;
}

.wx-profile-presence-dot.is-online {
  background: #22c55e;
}
</style>
