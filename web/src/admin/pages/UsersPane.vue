<script setup lang="ts">

import { computed, onMounted, reactive, ref } from 'vue'

import { t } from '../i18n'
import {
  createUser,
  deleteUser,
  getUserDetail,
  getUsers,
  resetPassword,
  setBanned,
  type AdminUser,
  type AdminUserDetail,
  type CreatedUser,
} from '../api'
import { copyText, formatTime } from '../format'
import { showToast, toastError } from '../toast'

const loading = ref(false)
const users = ref<AdminUser[]>([])
const total = ref(0)

const keyword = ref('')
const statusFilter = ref<'all' | 'normal' | 'banned' | 'bot'>('all')

const filteredUsers = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  return users.value.filter((u) => {
    if (statusFilter.value === 'banned' && !u.banned) return false
    if (statusFilter.value === 'bot' && !u.isBot) return false
    if (statusFilter.value === 'normal' && (u.banned || u.isBot)) return false
    if (!kw) return true
    const hay = `${u.account}\n${u.nickname}\n${u.wxId}\n${u.email}\n${u.id}`.toLowerCase()
    return hay.includes(kw)
  })
})

const detailOpen = ref(false)
const detailLoading = ref(false)
const detail = ref<AdminUserDetail | null>(null)

async function openDetail (user: AdminUser): Promise<void> {
  detail.value = null
  detailOpen.value = true
  detailLoading.value = true
  try {
    detail.value = await getUserDetail(user.id)
  } catch (err) {
    toastError(err)
    detailOpen.value = false
  } finally {
    detailLoading.value = false
  }
}

const createOpen = ref(false)
const createSaving = ref(false)
const createForm = reactive({ phone: '', nickname: '', password: '' })
const created = ref<CreatedUser | null>(null)
const createdOpen = ref(false)

const resetOpen = ref(false)
const resetSaving = ref(false)
const resetTarget = ref<AdminUser | null>(null)
const resetForm = reactive({ password: '' })

const confirmOpen = ref(false)
const confirmBusy = ref(false)
const confirmAction = ref<'ban' | 'unban' | 'delete'>('delete')
const confirmTarget = ref<AdminUser | null>(null)

const confirmName = computed(() => confirmTarget.value?.nickname || confirmTarget.value?.account || '')
const confirmMessage = computed(() => t(`users.confirm.${confirmAction.value}`, { name: confirmName.value }))
const confirmActionLabel = computed(() => {
  if (confirmAction.value === 'ban') return t('users.confirm.banAction')
  if (confirmAction.value === 'unban') return t('users.confirm.unbanAction')
  return t('users.confirm.deleteAction')
})
const confirmColor = computed(() => {
  if (confirmAction.value === 'delete') return 'error'
  if (confirmAction.value === 'ban') return 'warning'
  return 'success'
})

const filterOptions = computed(() => [
  { value: 'all', title: t('users.filter.all') },
  { value: 'normal', title: t('users.filter.normal') },
  { value: 'banned', title: t('users.filter.banned') },
  { value: 'bot', title: t('users.filter.bot') },
])

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getUsers()
    users.value = res.users
    total.value = res.count
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

function openCreate (): void {
  createForm.phone = ''
  createForm.nickname = ''
  createForm.password = ''
  created.value = null
  createOpen.value = true
}

async function submitCreate (): Promise<void> {
  if (!createForm.phone.trim()) {
    showToast(t('users.validate.accountRequired'), 'warning')
    return
  }
  createSaving.value = true
  try {
    const res = await createUser({
      phone: createForm.phone.trim(),
      nickname: createForm.nickname.trim(),
      password: createForm.password.trim(),
    })
    created.value = res
    createdOpen.value = true
    createOpen.value = false
    showToast(t('users.toast.created'))
    await load()
  } catch (err) {
    toastError(err)
  } finally {
    createSaving.value = false
  }
}

function openReset (user: AdminUser): void {
  resetTarget.value = user
  resetForm.password = ''
  resetOpen.value = true
}

async function submitReset (): Promise<void> {
  if (!resetTarget.value) return
  if (!resetForm.password) {
    showToast(t('users.validate.passwordRequired'), 'warning')
    return
  }
  resetSaving.value = true
  try {
    await resetPassword(resetTarget.value.id, resetForm.password)
    resetOpen.value = false
    showToast(t('users.resetDone'))
  } catch (err) {
    toastError(err)
  } finally {
    resetSaving.value = false
  }
}

function askBan (user: AdminUser): void {
  confirmAction.value = user.banned ? 'unban' : 'ban'
  confirmTarget.value = user
  confirmOpen.value = true
}

function askDelete (user: AdminUser): void {
  confirmAction.value = 'delete'
  confirmTarget.value = user
  confirmOpen.value = true
}

async function submitConfirm (): Promise<void> {
  if (!confirmTarget.value) return
  confirmBusy.value = true
  try {
    if (confirmAction.value === 'ban') {
      await setBanned(confirmTarget.value.id, true)
      showToast(t('users.toast.banned'))
    } else if (confirmAction.value === 'unban') {
      await setBanned(confirmTarget.value.id, false)
      showToast(t('users.toast.unbanned'))
    } else {
      await deleteUser(confirmTarget.value.id)
      showToast(t('users.toast.deleted'))
    }
    confirmOpen.value = false
    await load()
  } catch (err) {
    toastError(err)
  } finally {
    confirmBusy.value = false
  }
}

async function copyCreated (): Promise<void> {
  if (!created.value) return
  const ok = await copyText(created.value.password)
  showToast(ok ? t('users.copied') : t('common.copyFailed'), ok ? 'success' : 'warning')
}

onMounted(() => { void load() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('users.title') }}</h1>
      <div class="d-flex flex-wrap ga-2">
        <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
        <v-btn color="primary" variant="flat" @click="openCreate">{{ t('users.create') }}</v-btn>
      </div>
    </div>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-medium">
        {{ t('users.listTitle') }}
        <v-chip size="x-small" variant="tonal" color="primary">{{ total }}</v-chip>
      </v-card-title>
      <v-card-text>
        <div class="d-flex flex-wrap ga-3 mb-4">
          <v-text-field
            v-model="keyword"
            :placeholder="t('users.searchPlaceholder')"
            prepend-inner-icon="mdi-magnify"
            clearable
            density="compact"
            class="flex-grow-1"
            style="min-width: 220px"
          />
          <v-select
            v-model="statusFilter"
            :items="filterOptions"
            item-title="title"
            item-value="value"
            density="compact"
            style="max-width: 200px"
          />
        </div>

        <v-empty-state
          v-if="users.length === 0"
          class="py-8"
          icon="mdi-account-off-outline"
          :title="t('users.empty')"
          :text="t('users.emptyHint')"
        />
        <v-empty-state
          v-else-if="filteredUsers.length === 0"
          class="py-8"
          icon="mdi-account-search-outline"
          :title="t('users.filter.empty')"
          :text="t('users.filter.emptyHint')"
        />
        <v-table v-else hover density="comfortable" class="text-body-2">
          <thead>
            <tr>
              <th>{{ t('users.col.account') }}</th>
              <th>{{ t('users.col.nickname') }}</th>
              <th>{{ t('users.col.wxId') }}</th>
              <th>{{ t('users.col.status') }}</th>
              <th>{{ t('users.col.createdAt') }}</th>
              <th>{{ t('users.col.lastSeen') }}</th>
              <th>{{ t('users.col.contacts') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="u in filteredUsers" :key="u.id">
              <td class="text-no-wrap">{{ u.account }}</td>
              <td class="text-no-wrap">{{ u.nickname || t('common.dash') }}</td>
              <td class="text-no-wrap">{{ u.wxId || t('common.dash') }}</td>
              <td class="text-no-wrap">
                <v-chip v-if="u.banned" color="error" variant="tonal" size="small">{{ t('users.status.banned') }}</v-chip>
                <v-chip v-if="u.isBot" color="secondary" variant="tonal" size="small" class="ml-1">{{ t('users.status.bot') }}</v-chip>
                <span v-if="!u.banned && !u.isBot" class="text-medium-emphasis">{{ t('users.status.normal') }}</span>
              </td>
              <td class="text-no-wrap">{{ formatTime(u.createdAt) }}</td>
              <td class="text-no-wrap">{{ u.lastSeen ? formatTime(u.lastSeen) : t('common.dash') }}</td>
              <td>{{ u.contacts }}</td>
              <td class="text-no-wrap">
                <v-btn size="small" variant="text" @click="openDetail(u)">{{ t('users.action.detail') }}</v-btn>
                <v-btn size="small" variant="text" @click="openReset(u)">{{ t('users.action.reset') }}</v-btn>
                <v-btn size="small" variant="text" :color="u.banned ? 'success' : 'warning'" @click="askBan(u)">
                  {{ u.banned ? t('users.action.unban') : t('users.action.ban') }}
                </v-btn>
                <v-btn size="small" variant="text" color="error" @click="askDelete(u)">{{ t('users.action.delete') }}</v-btn>
              </td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
    </v-card>

    <v-dialog v-model="detailOpen" max-width="680" scrollable>
      <v-card>
        <v-card-title class="text-h6">{{ t('users.detail.title') }}</v-card-title>
        <v-card-text>
          <div v-if="detailLoading && !detail" class="d-flex flex-column align-center justify-center ga-3 py-12">
            <v-progress-circular indeterminate color="primary" size="32" width="3" />
            <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
          </div>
          <template v-else-if="detail">
            <v-list class="mb-4 bg-surface-variant" density="compact" rounded="lg">
              <v-list-item :title="detail.account" :subtitle="t('users.detail.account')" />
              <v-list-item :title="detail.nickname || t('common.dash')" :subtitle="t('users.detail.nickname')" />
              <v-list-item :title="detail.wxId || t('common.dash')" :subtitle="t('users.detail.wxId')" />
              <v-list-item :title="detail.email || t('common.dash')" :subtitle="t('users.detail.email')" />
              <v-list-item :subtitle="t('users.detail.status')">
                <template #title>
                  <div class="d-flex flex-wrap ga-1">
                    <v-chip v-if="detail.banned" color="error" variant="tonal" size="small">{{ t('users.status.banned') }}</v-chip>
                    <v-chip v-if="detail.isBot" color="secondary" variant="tonal" size="small">{{ t('users.status.bot') }}</v-chip>
                    <v-chip v-if="!detail.banned && !detail.isBot" color="success" variant="tonal" size="small">{{ t('users.status.normal') }}</v-chip>
                  </div>
                </template>
              </v-list-item>
              <v-list-item :title="detail.signature || t('common.dash')" :subtitle="t('users.detail.signature')" />
              <v-list-item :title="detail.region || t('common.dash')" :subtitle="t('users.detail.region')" />
              <v-list-item :title="detail.gender || t('common.dash')" :subtitle="t('users.detail.gender')" />
              <v-list-item :title="String(detail.contacts)" :subtitle="t('users.detail.contacts')" />
              <v-list-item :title="String(detail.messages)" :subtitle="t('users.detail.messages')" />
              <v-list-item :title="formatTime(detail.createdAt)" :subtitle="t('users.detail.createdAt')" />
              <v-list-item :title="detail.passwordChangedAt ? formatTime(detail.passwordChangedAt) : t('common.dash')" :subtitle="t('users.detail.passwordChangedAt')" />
            </v-list>

            <div class="d-flex align-center ga-2 mb-2">
              <span class="text-subtitle-1 font-weight-medium">{{ t('users.detail.sessions') }}</span>
              <v-chip size="x-small" variant="tonal" color="primary">{{ detail.sessions.length }}</v-chip>
            </div>
            <div v-if="detail.sessions.length === 0" class="text-body-2 text-medium-emphasis py-4">
              {{ t('users.detail.sessions.empty') }}
            </div>
            <v-table v-else hover density="comfortable" class="text-body-2">
              <thead>
                <tr>
                  <th>{{ t('users.detail.session.device') }}</th>
                  <th>{{ t('users.detail.session.ip') }}</th>
                  <th>{{ t('users.detail.session.lastSeen') }}</th>
                  <th>{{ t('users.detail.session.createdAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="s in detail.sessions" :key="s.id">
                  <td style="word-break: break-all">{{ s.device || t('common.dash') }}</td>
                  <td class="text-no-wrap">{{ s.lastIp || t('common.dash') }}</td>
                  <td class="text-no-wrap">{{ formatTime(s.lastSeen) }}</td>
                  <td class="text-no-wrap">{{ formatTime(s.createdAt) }}</td>
                </tr>
              </tbody>
            </v-table>
          </template>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="detailOpen = false">{{ t('users.detail.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="createOpen" max-width="520">
      <v-card>
        <v-card-title class="text-h6">{{ t('users.create.title') }}</v-card-title>
        <v-card-text>
          <v-text-field v-model="createForm.phone" :label="t('users.create.accountLabel')" :hint="t('users.create.accountHint')" persistent-hint autocomplete="off" class="mb-2" />
          <v-text-field v-model="createForm.nickname" :label="t('users.create.nicknameLabel')" :hint="t('users.create.nicknameHint')" persistent-hint autocomplete="off" class="mb-2" />
          <v-text-field v-model="createForm.password" :label="t('users.create.passwordLabel')" :hint="t('users.create.passwordHint')" persistent-hint type="password" autocomplete="new-password" />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="createOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="primary" variant="flat" :loading="createSaving" @click="submitCreate">{{ t('users.create.submit') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="createdOpen" max-width="480">
      <v-card>
        <v-card-title class="text-h6">{{ t('users.created.title') }}</v-card-title>
        <v-card-text>
          <v-alert type="warning" variant="tonal" density="compact" class="mb-4">{{ t('users.created.alert') }}</v-alert>
          <v-list class="bg-surface-variant" density="compact" rounded="lg">
            <v-list-item :title="created?.phone ?? ''" :subtitle="t('users.created.account')" />
            <v-list-item :title="created?.nickname || t('common.dash')" :subtitle="t('users.created.nickname')" />
            <v-list-item :title="created?.wxId ?? ''" :subtitle="t('users.created.wxId')" />
            <v-list-item :title="created?.password ?? ''" :subtitle="t('users.created.password')" />
          </v-list>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="copyCreated">{{ t('users.created.copy') }}</v-btn>
          <v-spacer />
          <v-btn color="primary" variant="flat" @click="created = null; createdOpen = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="resetOpen" max-width="440">
      <v-card>
        <v-card-title class="text-h6">{{ t('users.reset.title') }}</v-card-title>
        <v-card-text>
          <v-alert type="info" variant="tonal" density="compact" class="mb-4">{{ t('users.reset.alert') }}</v-alert>
          <v-text-field v-model="resetForm.password" :label="t('users.reset.passwordLabel')" type="password" autocomplete="new-password" />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="resetOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="primary" variant="flat" :loading="resetSaving" @click="submitReset">{{ t('users.reset.submit') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="confirmOpen" max-width="480">
      <v-card>
        <v-card-title class="text-h6">{{ t('users.confirm.title') }}</v-card-title>
        <v-card-text>{{ confirmMessage }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="confirmBusy" @click="confirmOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn :color="confirmColor" variant="flat" :loading="confirmBusy" @click="submitConfirm">{{ confirmActionLabel }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>