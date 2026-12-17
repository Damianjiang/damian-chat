<script setup lang="ts">

import { computed, onMounted, reactive, ref } from 'vue'

import { t } from '../i18n'
import {
  createAdminAccount,
  deleteAdminAccount,
  getAdminAccounts,
  resetAdminAccountPassword,
  updateAdminAccount,
  type AdminAccount,
} from '../api'
import { adminAuth, isOwner } from '../auth'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'

const loading = ref(false)
const accounts = ref<AdminAccount[]>([])
const perms = ref<string[]>([])

const assignablePerms = computed(() => perms.value.filter(p => p !== 'admins'))

const owner = computed(() => isOwner())
const selfId = computed(() => adminAuth.account?.id ?? '')

const subs = computed(() => accounts.value.filter(a => a.role !== 'owner'))
const owners = computed(() => accounts.value.filter(a => a.role === 'owner'))

function permLabel (p: string): string {
  return t(`admins.perm.${p}`)
}

function permDesc (p: string): string {
  return t(`admins.perm.${p}.desc`)
}

function lastLoginText (raw: string): string {
  if (!raw || raw.startsWith('0001-')) return t('admins.neverLogin')
  return formatTime(raw)
}

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getAdminAccounts()
    accounts.value = res.accounts
    perms.value = res.permissions
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

const createOpen = ref(false)
const createSaving = ref(false)
const createForm = reactive({ username: '', nickname: '', password: '', permissions: [] as string[] })
const createError = ref('')

function openCreate (): void {
  createForm.username = ''
  createForm.nickname = ''
  createForm.password = ''
  createForm.permissions = ['overview', 'users']
  createError.value = ''
  createOpen.value = true
}

function validateUsername (name: string): boolean {
  return /^[A-Za-z][A-Za-z0-9_.-]{2,31}$/.test(name)
}

function validatePassword (pwd: string): boolean {
  return /^(?=.*[A-Za-z])(?=.*\d).{8,32}$/.test(pwd)
}

async function submitCreate (): Promise<void> {
  if (createSaving.value) return
  createError.value = ''
  const username = createForm.username.trim()
  if (!username) {
    createError.value = t('admins.usernameRequired')
    return
  }
  if (!validateUsername(username)) {
    createError.value = t('admins.usernameRule')
    return
  }
  if (!validatePassword(createForm.password)) {
    createError.value = t('admins.passwordRule')
    return
  }
  createSaving.value = true
  try {
    await createAdminAccount({
      username,
      nickname: createForm.nickname.trim(),
      password: createForm.password,
      permissions: [...createForm.permissions],
    })
    createOpen.value = false
    showToast(t('admins.created'), 'success')
    await load()
  } catch (err) {
    createError.value = err instanceof Error ? err.message : String(err)
  } finally {
    createSaving.value = false
  }
}

const editOpen = ref(false)
const editSaving = ref(false)
const editTarget = ref<AdminAccount | null>(null)
const editForm = reactive({ nickname: '', permissions: [] as string[], disabled: false })
const editError = ref('')

function openEdit (acc: AdminAccount): void {
  editTarget.value = acc
  editForm.nickname = acc.nickname
  editForm.permissions = acc.permissions.filter(p => p !== 'overview' && p !== 'admins')
  editForm.disabled = acc.disabled
  editError.value = ''
  editOpen.value = true
}

async function submitEdit (): Promise<void> {
  if (editSaving.value || !editTarget.value) return
  editError.value = ''
  editSaving.value = true
  try {
    await updateAdminAccount(editTarget.value.id, {
      nickname: editForm.nickname.trim(),
      permissions: ['overview', ...editForm.permissions],
      disabled: editForm.disabled,
    })
    editOpen.value = false
    showToast(t('admins.updated'), 'success')
    await load()
  } catch (err) {
    editError.value = err instanceof Error ? err.message : String(err)
  } finally {
    editSaving.value = false
  }
}

const resetOpen = ref(false)
const resetSaving = ref(false)
const resetTarget = ref<AdminAccount | null>(null)
const resetPassword = ref('')
const resetError = ref('')

function openReset (acc: AdminAccount): void {
  resetTarget.value = acc
  resetPassword.value = ''
  resetError.value = ''
  resetOpen.value = true
}

async function submitReset (): Promise<void> {
  if (resetSaving.value || !resetTarget.value) return
  resetError.value = ''
  if (!validatePassword(resetPassword.value)) {
    resetError.value = t('admins.passwordRule')
    return
  }
  resetSaving.value = true
  try {
    await resetAdminAccountPassword(resetTarget.value.id, resetPassword.value)
    resetOpen.value = false
    showToast(t('admins.resetDone'), 'success')
    await load()
  } catch (err) {
    resetError.value = err instanceof Error ? err.message : String(err)
  } finally {
    resetSaving.value = false
  }
}

const deleteOpen = ref(false)
const deleteBusy = ref(false)
const deleteTarget = ref<AdminAccount | null>(null)

function openDelete (acc: AdminAccount): void {
  deleteTarget.value = acc
  deleteOpen.value = true
}

async function submitDelete (): Promise<void> {
  if (deleteBusy.value || !deleteTarget.value) return
  deleteBusy.value = true
  try {
    await deleteAdminAccount(deleteTarget.value.id)
    deleteOpen.value = false
    showToast(t('admins.deleted'), 'success')
    await load()
  } catch (err) {
    toastError(err)
  } finally {
    deleteBusy.value = false
  }
}

function permSummary (acc: AdminAccount): string[] {
  if (acc.role === 'owner') return perms.value
  return acc.permissions
}

onMounted(() => { void load() })
</script>

<template>
  <div class="page">
    <PageHeader :title="t('admins.title')">
      <template #actions>
        <v-btn
          variant="text"
          :loading="loading"
          @click="load"
        >
          {{ t('common.refresh') }}
        </v-btn>
        <v-btn
          v-if="owner"
          color="primary"
          @click="openCreate"
        >
          {{ t('admins.create') }}
        </v-btn>
      </template>
    </PageHeader>

    <v-alert
      v-if="!owner"
      type="info"
      variant="tonal"
      border="start"
      class="admin-banner"
    >
      {{ t('admins.ownerLocked') }}
    </v-alert>

    <v-card class="surface-card">
      <div class="card-head">
        <h3 class="card-head__title">
          {{ t('admins.role.owner') }}
          <span class="count-badge">{{ owners.length }}</span>
        </h3>
      </div>
      <div class="card-body">
        <div class="table-wrap">
          <table class="admin-table admin-table--wide">
            <thead>
              <tr>
                <th>{{ t('admins.col.username') }}</th>
                <th>{{ t('admins.col.nickname') }}</th>
                <th>{{ t('admins.col.permissions') }}</th>
                <th>{{ t('admins.col.status') }}</th>
                <th>{{ t('admins.col.lastLogin') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in owners" :key="a.id">
                <td class="cell-nowrap" :data-label="t('admins.col.username')">
                  <span class="mono">{{ a.username }}</span>
                  <v-chip v-if="a.id === selfId" size="x-small" color="primary" variant="tonal" class="ml-2">
                    {{ t('admins.tag.self') }}
                  </v-chip>
                </td>
                <td :data-label="t('admins.col.nickname')">{{ a.nickname || t('common.dash') }}</td>
                <td :data-label="t('admins.col.permissions')">
                  <span class="pill">{{ t('admins.role.owner') }}</span>
                </td>
                <td :data-label="t('admins.col.status')">
                  <v-chip size="small" color="success" variant="tonal">{{ t('admins.status.enabled') }}</v-chip>
                </td>
                <td class="cell-nowrap mono" :data-label="t('admins.col.lastLogin')">
                  {{ lastLoginText(a.lastLoginAt) }}
                  <span v-if="a.lastLoginIp" class="text-muted"> · {{ a.lastLoginIp }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-card class="surface-card">
      <div class="card-head">
        <h3 class="card-head__title">
          {{ t('admins.role.sub') }}
          <span class="count-badge">{{ subs.length }}</span>
        </h3>
      </div>
      <div class="card-body">
        <EmptyState
          v-if="subs.length === 0"
          icon="mdi-shield-account-outline"
          :title="t('admins.noSub')"
          :hint="owner ? t('admins.create') : ''"
        />
        <div v-else class="table-wrap">
          <table class="admin-table admin-table--xwide">
            <thead>
              <tr>
                <th>{{ t('admins.col.username') }}</th>
                <th>{{ t('admins.col.nickname') }}</th>
                <th>{{ t('admins.col.permissions') }}</th>
                <th>{{ t('admins.col.status') }}</th>
                <th>{{ t('admins.col.lastLogin') }}</th>
                <th v-if="owner">{{ t('admins.col.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in subs" :key="a.id">
                <td class="cell-nowrap" :data-label="t('admins.col.username')">
                  <span class="mono">{{ a.username }}</span>
                  <v-chip v-if="a.id === selfId" size="x-small" color="primary" variant="tonal" class="ml-2">
                    {{ t('admins.tag.self') }}
                  </v-chip>
                </td>
                <td :data-label="t('admins.col.nickname')">{{ a.nickname || t('common.dash') }}</td>
                <td :data-label="t('admins.col.permissions')">
                  <div class="perm-chips">
                    <span v-for="p in permSummary(a)" :key="p" class="pill">
                      {{ permLabel(p) }}
                    </span>
                  </div>
                </td>
                <td :data-label="t('admins.col.status')">
                  <v-chip v-if="a.disabled" size="small" color="error" variant="tonal">
                    {{ t('admins.status.disabled') }}
                  </v-chip>
                  <v-chip v-else size="small" color="success" variant="tonal">
                    {{ t('admins.status.enabled') }}
                  </v-chip>
                </td>
                <td class="cell-nowrap mono" :data-label="t('admins.col.lastLogin')">
                  {{ lastLoginText(a.lastLoginAt) }}
                  <span v-if="a.lastLoginIp" class="text-muted"> · {{ a.lastLoginIp }}</span>
                </td>
                <td v-if="owner" class="cell-actions" :data-label="t('admins.col.actions')">
                  <v-btn size="small" variant="text" @click="openEdit(a)">
                    {{ t('admins.action.edit') }}
                  </v-btn>
                  <v-btn size="small" variant="text" @click="openReset(a)">
                    {{ t('admins.action.reset') }}
                  </v-btn>
                  <v-btn
                    v-if="a.id !== selfId"
                    size="small"
                    variant="text"
                    color="error"
                    @click="openDelete(a)"
                  >
                    {{ t('admins.action.delete') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-dialog v-model="createOpen" max-width="560px" class="admin-dialog" scrollable>
      <v-card>
        <v-card-title>{{ t('admins.createTitle') }}</v-card-title>
        <v-card-text>
          <v-alert v-if="createError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ createError }}
          </v-alert>
          <v-text-field
            v-model="createForm.username"
            :label="t('admins.form.username')"
            :hint="t('admins.form.usernameHint')"
            persistent-hint
            autocomplete="off"
            autocapitalize="off"
            spellcheck="false"
          />
          <v-text-field
            v-model="createForm.nickname"
            :label="t('admins.form.nickname')"
            autocomplete="off"
          />
          <v-text-field
            v-model="createForm.password"
            :label="t('admins.form.password')"
            :hint="t('admins.form.passwordHint')"
            persistent-hint
            type="password"
            autocomplete="new-password"
          />
          <div class="perm-title">{{ t('admins.form.permissions') }}</div>
          <div class="form-hint mb-2">{{ t('admins.form.permissionsHint') }}</div>
          <div class="perm-grid">
            <label v-for="p in assignablePerms" :key="p" class="perm-item">
              <v-checkbox v-model="createForm.permissions" :value="p" :label="permLabel(p)" />
              <span class="perm-item__desc">{{ permDesc(p) }}</span>
            </label>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="createSaving" @click="createOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :loading="createSaving" @click="submitCreate">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="editOpen" max-width="560px" class="admin-dialog" scrollable>
      <v-card>
        <v-card-title>{{ t('admins.editTitle') }} · {{ editTarget?.username }}</v-card-title>
        <v-card-text>
          <v-alert v-if="editError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ editError }}
          </v-alert>
          <v-text-field
            v-model="editForm.nickname"
            :label="t('admins.form.nickname')"
            autocomplete="off"
          />
          <div class="perm-title">{{ t('admins.form.permissions') }}</div>
          <div class="form-hint mb-2">{{ t('admins.form.permissionsHint') }}</div>
          <div class="perm-grid">
            <label v-for="p in assignablePerms" :key="p" class="perm-item">
              <v-checkbox v-model="editForm.permissions" :value="p" :label="permLabel(p)" />
              <span class="perm-item__desc">{{ permDesc(p) }}</span>
            </label>
          </div>
          <v-checkbox
            v-model="editForm.disabled"
            :label="t('admins.form.disabled')"
            class="mt-2"
          />
          <div class="form-hint">{{ t('admins.form.disabledHint') }}</div>
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="editSaving" @click="editOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :loading="editSaving" @click="submitEdit">{{ t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="resetOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('admins.resetTitle') }}</v-card-title>
        <v-card-text>
          <p class="mb-3">{{ t('admins.resetConfirm', { name: resetTarget?.username ?? '' }) }}</p>
          <v-alert v-if="resetError" type="error" variant="tonal" density="compact" class="mb-3">
            {{ resetError }}
          </v-alert>
          <v-text-field
            v-model="resetPassword"
            :label="t('admins.resetPasswordLabel')"
            :hint="t('admins.form.passwordHint')"
            persistent-hint
            type="password"
            autocomplete="new-password"
          />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="resetSaving" @click="resetOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :loading="resetSaving" @click="submitReset">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="deleteOpen" max-width="460px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('admins.deleteTitle') }}</v-card-title>
        <v-card-text>{{ t('admins.deleteConfirm', { name: deleteTarget?.username ?? '' }) }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="deleteBusy" @click="deleteOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="error" :loading="deleteBusy" @click="submitDelete">{{ t('common.delete') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.perm-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.perm-title {
  margin-top: 16px;
  font-size: 0.86rem;
  font-weight: 700;
}

.perm-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 220px), 1fr));
  gap: 6px 14px;
}

.perm-item {
  display: flex;
  flex-direction: column;
  padding: 5px 0;
  border-radius: 0;
  border: 0;
  background: transparent;
  cursor: pointer;
}

.perm-item__desc {
  font-size: 0.7rem;
  line-height: 1.4;
  padding-left: 40px;
  color: rgb(var(--v-theme-on-surface-variant));
}

@media (max-width: 600px) {
  .perm-item__desc {
    padding-left: 0;
    padding-bottom: 4px;
  }
}
</style>
