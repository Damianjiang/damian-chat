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
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'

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
  <div class="page">
    <PageHeader :title="t('users.title')">
      <template #actions>
        <v-btn
          variant="text"
          :loading="loading"
          @click="load"
        >
          {{ t('common.refresh') }}
        </v-btn>
        <v-btn color="primary" @click="openCreate">
          {{ t('users.create') }}
        </v-btn>
      </template>
    </PageHeader>

    <v-card class="surface-card">
      <div class="card-head">
        <h3 class="card-head__title">
          {{ t('users.listTitle') }}
          <span class="count-badge">{{ total }}</span>
        </h3>
      </div>
      <div class="card-body">
        <div class="users-toolbar">
          <v-text-field
            v-model="keyword"
            :placeholder="t('users.searchPlaceholder')"
            prepend-inner-icon="mdi-magnify"
            clearable
            density="compact"
            class="users-toolbar__search"
          />
          <v-select
            v-model="statusFilter"
            :items="filterOptions"
            item-title="title"
            item-value="value"
            density="compact"
            class="users-toolbar__filter"
          />
        </div>

        <div class="table-wrap">
          <table class="admin-table admin-table--wide">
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
              <tr v-if="users.length === 0" class="table-empty">
                <td colspan="8">
                  <EmptyState
                    icon="mdi-account-off-outline"
                    :title="t('users.empty')"
                    :hint="t('users.emptyHint')"
                  />
                </td>
              </tr>
              <tr v-else-if="filteredUsers.length === 0" class="table-empty">
                <td colspan="8">
                  <EmptyState
                    icon="mdi-account-search-outline"
                    :title="t('users.filter.empty')"
                    :hint="t('users.filter.emptyHint')"
                  />
                </td>
              </tr>
              <tr v-for="u in filteredUsers" :key="u.id">
                <td class="cell-nowrap mono" :data-label="t('users.col.account')">{{ u.account }}</td>
                <td class="cell-nowrap" :data-label="t('users.col.nickname')">{{ u.nickname || t('common.dash') }}</td>
                <td class="cell-nowrap mono" :data-label="t('users.col.wxId')">{{ u.wxId || t('common.dash') }}</td>
                <td class="cell-nowrap" :data-label="t('users.col.status')">
                  <v-chip v-if="u.banned" color="error" variant="tonal" size="small">
                    {{ t('users.status.banned') }}
                  </v-chip>
                  <v-chip v-if="u.isBot" color="secondary" variant="tonal" size="small" class="ml-1">
                    {{ t('users.status.bot') }}
                  </v-chip>
                  <span v-if="!u.banned && !u.isBot" class="text-muted">{{ t('users.status.normal') }}</span>
                </td>
                <td class="cell-nowrap mono" :data-label="t('users.col.createdAt')">{{ formatTime(u.createdAt) }}</td>
                <td class="cell-nowrap mono" :data-label="t('users.col.lastSeen')">{{ u.lastSeen ? formatTime(u.lastSeen) : t('common.dash') }}</td>
                <td :data-label="t('users.col.contacts')">{{ u.contacts }}</td>
                <td class="cell-actions" :data-label="t('common.actions')">
                  <v-btn size="small" variant="text" @click="openDetail(u)">
                    {{ t('users.action.detail') }}
                  </v-btn>
                  <v-btn size="small" variant="text" @click="openReset(u)">
                    {{ t('users.action.reset') }}
                  </v-btn>
                  <v-btn
                    size="small"
                    variant="text"
                    :color="u.banned ? 'success' : 'warning'"
                    @click="askBan(u)"
                  >
                    {{ u.banned ? t('users.action.unban') : t('users.action.ban') }}
                  </v-btn>
                  <v-btn size="small" variant="text" color="error" @click="askDelete(u)">
                    {{ t('users.action.delete') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-dialog v-model="detailOpen" max-width="680px" class="admin-dialog" scrollable>
      <v-card>
        <v-card-title>
          {{ t('users.detail.title') }}
        </v-card-title>
        <v-card-text>
          <div v-if="detailLoading && !detail" class="boot-block">
            <v-progress-circular indeterminate color="primary" size="32" width="3" />
            <span>{{ t('common.loading') }}</span>
          </div>
          <template v-else-if="detail">
            <div class="detail-grid">
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.account') }}</span>
                <span class="mono">{{ detail.account }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.nickname') }}</span>
                <span>{{ detail.nickname || t('common.dash') }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.wxId') }}</span>
                <span class="mono">{{ detail.wxId || t('common.dash') }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.email') }}</span>
                <span class="mono">{{ detail.email || t('common.dash') }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.status') }}</span>
                <span class="d-flex flex-wrap ga-1">
                  <v-chip v-if="detail.banned" color="error" variant="tonal" size="small">{{ t('users.status.banned') }}</v-chip>
                  <v-chip v-if="detail.isBot" color="secondary" variant="tonal" size="small">{{ t('users.status.bot') }}</v-chip>
                  <v-chip v-if="!detail.banned && !detail.isBot" color="success" variant="tonal" size="small">{{ t('users.status.normal') }}</v-chip>
                </span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.signature') }}</span>
                <span>{{ detail.signature || t('common.dash') }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.region') }}</span>
                <span>{{ detail.region || t('common.dash') }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.gender') }}</span>
                <span>{{ detail.gender || t('common.dash') }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.contacts') }}</span>
                <span>{{ detail.contacts }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.messages') }}</span>
                <span>{{ detail.messages }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.createdAt') }}</span>
                <span class="mono">{{ formatTime(detail.createdAt) }}</span>
              </div>
              <div class="detail-row">
                <span class="detail-row__label">{{ t('users.detail.passwordChangedAt') }}</span>
                <span class="mono">{{ detail.passwordChangedAt ? formatTime(detail.passwordChangedAt) : t('common.dash') }}</span>
              </div>
            </div>

            <h4 class="detail-section">
              {{ t('users.detail.sessions') }}
              <span class="count-badge">{{ detail.sessions.length }}</span>
            </h4>
            <div v-if="detail.sessions.length === 0" class="text-muted detail-empty">
              {{ t('users.detail.sessions.empty') }}
            </div>
            <div v-else class="table-wrap">
              <table class="admin-table">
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
                    <td class="cell-wrap break-all" :data-label="t('users.detail.session.device')">{{ s.device || t('common.dash') }}</td>
                    <td class="cell-nowrap mono" :data-label="t('users.detail.session.ip')">{{ s.lastIp || t('common.dash') }}</td>
                    <td class="cell-nowrap mono" :data-label="t('users.detail.session.lastSeen')">{{ formatTime(s.lastSeen) }}</td>
                    <td class="cell-nowrap mono" :data-label="t('users.detail.session.createdAt')">{{ formatTime(s.createdAt) }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </template>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="detailOpen = false">{{ t('users.detail.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="createOpen" max-width="520px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('users.create.title') }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model="createForm.phone"
            :label="t('users.create.accountLabel')"
            :hint="t('users.create.accountHint')"
            persistent-hint
            autocomplete="off"
          />
          <v-text-field
            v-model="createForm.nickname"
            :label="t('users.create.nicknameLabel')"
            :hint="t('users.create.nicknameHint')"
            persistent-hint
            autocomplete="off"
          />
          <v-text-field
            v-model="createForm.password"
            :label="t('users.create.passwordLabel')"
            :hint="t('users.create.passwordHint')"
            persistent-hint
            type="password"
            autocomplete="new-password"
          />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="createOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :loading="createSaving" @click="submitCreate">
            {{ t('users.create.submit') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="createdOpen" max-width="480px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('users.created.title') }}</v-card-title>
        <v-card-text>
          <v-alert type="warning" variant="tonal" border="start" class="mb-3">
            {{ t('users.created.alert') }}
          </v-alert>
          <div class="created-rows">
            <div class="created-row">
              <span class="created-row__label">{{ t('users.created.account') }}</span>
              <span class="mono">{{ created?.phone }}</span>
            </div>
            <div class="created-row">
              <span class="created-row__label">{{ t('users.created.nickname') }}</span>
              <span>{{ created?.nickname || t('common.dash') }}</span>
            </div>
            <div class="created-row">
              <span class="created-row__label">{{ t('users.created.wxId') }}</span>
              <span class="mono">{{ created?.wxId }}</span>
            </div>
            <div class="created-row created-row--password">
              <span class="created-row__label">{{ t('users.created.password') }}</span>
              <span class="mono created-row__password">{{ created?.password }}</span>
            </div>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="copyCreated">
            {{ t('users.created.copy') }}
          </v-btn>
          <v-btn color="primary" @click="created = null; createdOpen = false">
            {{ t('common.close') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="resetOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('users.reset.title') }}</v-card-title>
        <v-card-text>
          <v-alert type="info" variant="tonal" border="start" class="mb-3">
            {{ t('users.reset.alert') }}
          </v-alert>
          <v-text-field
            v-model="resetForm.password"
            :label="t('users.reset.passwordLabel')"
            type="password"
            autocomplete="new-password"
          />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" @click="resetOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :loading="resetSaving" @click="submitReset">
            {{ t('users.reset.submit') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="confirmOpen" max-width="480px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('users.confirm.title') }}</v-card-title>
        <v-card-text>{{ confirmMessage }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="confirmBusy" @click="confirmOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn :color="confirmColor" :loading="confirmBusy" @click="submitConfirm">
            {{ confirmActionLabel }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.users-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-bottom: 14px;
}

.users-toolbar__search {
  flex: 1 1 260px;
  min-width: 200px;
}

.users-toolbar__filter {
  flex: 0 1 160px;
  min-width: 130px;
}

.detail-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 10px 18px;
}

.detail-row {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  word-break: break-word;
}

.detail-row__label {
  font-size: 0.72rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.detail-section {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 20px 0 10px;
  font-size: 0.92rem;
  font-weight: 700;
}

.detail-empty {
  font-size: 0.82rem;
  padding: 10px 0;
}

.created-rows {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.created-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.created-row__label {
  font-size: 0.8rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.created-row--password {
  padding: 10px 12px;
  border-radius: 6px;
  background: rgb(var(--v-theme-surface-variant));
  border: 1px solid rgba(var(--v-theme-border), 0.7);
}

.created-row__password {
  font-weight: 600;
  letter-spacing: 0.5px;
}

@media (max-width: 600px) {
  .users-toolbar {
    gap: 8px;
  }

  .users-toolbar__search,
  .users-toolbar__filter {
    flex: 1 1 100%;
    min-width: 0;
  }

  .detail-grid {
    grid-template-columns: minmax(0, 1fr);
    gap: 8px;
  }
}
</style>
