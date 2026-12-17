<script setup lang="ts">

import { computed, onMounted, reactive, ref } from 'vue'

import { t } from '../i18n'
import {
  cleanupData,
  cleanupFiles,
  getLimits,
  putLimits,
  type Limits,
} from '../api'
import { showToast, toastError } from '../toast'
import PageHeader from '../components/PageHeader.vue'
import SaveBar from '../components/SaveBar.vue'

const loading = ref(false)
const saving = ref(false)
const booted = ref(false)
const cleanupBusy = ref(false)

const form = reactive<Limits>({
  maxFileMb: 20,
  uploadSpeedMb: 0,
  downloadSpeedMb: 0,
  maxAvatarMb: 5,
  keepDays: 30,
  maxGroupMembers: 200,
  maxGroupAdmins: 10,
  maxSelectOnCreate: 30,
})

const confirmOpen = ref(false)
const confirmKind = ref<'files' | 'data'>('files')

const confirmMessage = computed(() => (
  confirmKind.value === 'files' ? t('limits.confirm.files') : t('limits.confirm.data')
))

const saved = ref<Limits | null>(null)
const snapshot = ref('')

function serialize (): string {
  return JSON.stringify({
    maxFileMb: Number(form.maxFileMb),
    uploadSpeedMb: Number(form.uploadSpeedMb),
    downloadSpeedMb: Number(form.downloadSpeedMb),
    maxAvatarMb: Number(form.maxAvatarMb),
    keepDays: Number(form.keepDays),
    maxGroupMembers: Number(form.maxGroupMembers),
    maxGroupAdmins: Number(form.maxGroupAdmins),
    maxSelectOnCreate: Number(form.maxSelectOnCreate),
  })
}

const dirty = computed(() => booted.value && serialize() !== snapshot.value)

function discard (): void {
  if (saved.value) Object.assign(form, saved.value)
}

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getLimits()
    saved.value = res
    Object.assign(form, res)
    booted.value = true
    snapshot.value = serialize()
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function save (): Promise<boolean> {
  saving.value = true
  try {
    const updated = await putLimits({
      maxFileMb: Number(form.maxFileMb),
      uploadSpeedMb: Number(form.uploadSpeedMb),
      downloadSpeedMb: Number(form.downloadSpeedMb),
      maxAvatarMb: Number(form.maxAvatarMb),
      keepDays: Number(form.keepDays),
      maxGroupMembers: Number(form.maxGroupMembers),
      maxGroupAdmins: Number(form.maxGroupAdmins),
      maxSelectOnCreate: Number(form.maxSelectOnCreate),
    })
    saved.value = updated
    Object.assign(form, updated)
    snapshot.value = serialize()
    showToast(t('limits.toast.saved'))
    return true
  } catch (err) {
    toastError(err)
    return false
  } finally {
    saving.value = false
  }
}

function askCleanup (kind: 'files' | 'data'): void {
  confirmKind.value = kind
  confirmOpen.value = true
}

async function submitCleanup (): Promise<void> {
  cleanupBusy.value = true
  try {
    if (confirmKind.value === 'files') {
      const res = await cleanupFiles()
      showToast(t('limits.toast.files', { n: res.removed, days: res.keepDays }))
    } else {
      const res = await cleanupData()
      showToast(t('limits.toast.data', { n: res.removedMessages, days: res.keepDays }))
    }
    confirmOpen.value = false
  } catch (err) {
    toastError(err)
  } finally {
    cleanupBusy.value = false
  }
}

onMounted(() => { void load() })
</script>

<template>
  <div class="page">
    <PageHeader :title="t('limits.title')">
      <template #actions>
        <v-btn
          variant="text"
          :loading="loading"
          @click="load"
        >
          {{ t('common.refresh') }}
        </v-btn>
        </template>
    </PageHeader>

    <div v-if="!booted" class="boot-block">
      <v-progress-circular indeterminate color="primary" size="32" width="3" />
      <span>{{ t('common.loading') }}</span>
    </div>

    <template v-else>
      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">{{ t('limits.group.limits') }}</h3>
        </div>
        <div class="card-body">
          <div class="field-grid">
            <v-text-field
              v-model.number="form.maxFileMb"
              :label="t('limits.maxFileMb')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.maxAvatarMb"
              :label="t('limits.maxAvatarMb')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.uploadSpeedMb"
              :label="t('limits.uploadSpeedMb')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.downloadSpeedMb"
              :label="t('limits.downloadSpeedMb')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.keepDays"
              :label="t('limits.keepDays')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.maxGroupMembers"
              :label="t('limits.maxGroupMembers')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.maxGroupAdmins"
              :label="t('limits.maxGroupAdmins')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.maxSelectOnCreate"
              :label="t('limits.maxSelectOnCreate')"
              type="number"
              min="0"
            />
          </div>
        </div>
      </v-card>

      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">{{ t('limits.group.cleanup') }}</h3>
        </div>
        <div class="card-body">
          <v-alert type="warning" variant="tonal" border="start" class="admin-banner">
            {{ t('limits.cleanupAlert') }}
          </v-alert>
          <div class="cleanup-actions">
            <v-btn
              variant="tonal"
              color="warning"
              @click="askCleanup('files')"
            >
              {{ t('limits.cleanupFiles') }}
            </v-btn>
            <v-btn
              variant="tonal"
              color="warning"
              @click="askCleanup('data')"
            >
              {{ t('limits.cleanupData') }}
            </v-btn>
          </div>
        </div>
      </v-card>

      <SaveBar
        :dirty="dirty"
        :saving="saving"
        :disabled="!booted || loading"
        @save="save"
        @discard="discard"
      />
    </template>

    <v-dialog v-model="confirmOpen" max-width="480px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('limits.confirm.title') }}</v-card-title>
        <v-card-text>{{ confirmMessage }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="cleanupBusy" @click="confirmOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn color="warning" :loading="cleanupBusy" @click="submitCleanup">
            {{ t('limits.confirm.submit') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.cleanup-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 16px;
}

@media (max-width: 600px) {
  .cleanup-actions .v-btn {
    flex: 1 1 100%;
  }
}
</style>
