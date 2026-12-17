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
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('limits.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

    <v-sheet v-if="!booted" color="transparent" class="d-flex flex-column align-center justify-center ga-3 py-12">
      <v-progress-circular indeterminate color="primary" size="32" width="3" />
      <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
    </v-sheet>

    <template v-else>
      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('limits.group.limits') }}</v-card-title>
        <v-card-text>
          <v-row dense>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.maxFileMb" :label="t('limits.maxFileMb')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.maxAvatarMb" :label="t('limits.maxAvatarMb')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.uploadSpeedMb" :label="t('limits.uploadSpeedMb')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.downloadSpeedMb" :label="t('limits.downloadSpeedMb')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.keepDays" :label="t('limits.keepDays')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.maxGroupMembers" :label="t('limits.maxGroupMembers')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.maxGroupAdmins" :label="t('limits.maxGroupAdmins')" type="number" min="0" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field v-model.number="form.maxSelectOnCreate" :label="t('limits.maxSelectOnCreate')" type="number" min="0" />
            </v-col>
          </v-row>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('limits.group.cleanup') }}</v-card-title>
        <v-card-text>
          <v-alert type="warning" variant="tonal" density="compact" class="mb-4">
            {{ t('limits.cleanupAlert') }}
          </v-alert>
          <div class="d-flex flex-wrap ga-2">
            <v-btn variant="tonal" color="warning" @click="askCleanup('files')">{{ t('limits.cleanupFiles') }}</v-btn>
            <v-btn variant="tonal" color="warning" @click="askCleanup('data')">{{ t('limits.cleanupData') }}</v-btn>
          </div>
        </v-card-text>
      </v-card>

      <v-sheet color="surface-variant" rounded="lg" class="d-flex flex-wrap align-center ga-3 pa-3">
        <v-chip :color="dirty ? 'warning' : undefined" :variant="dirty ? 'tonal' : 'text'" size="small">
          {{ dirty ? t('common.saveBar.dirty') : t('common.saveBar.clean') }}
        </v-chip>
        <v-spacer />
        <v-btn v-if="dirty" variant="text" :disabled="saving" @click="discard">{{ t('common.saveBar.discard') }}</v-btn>
        <v-btn color="primary" variant="flat" :loading="saving" :disabled="!booted || loading || (!dirty && !saving)" @click="save">
          {{ saving ? t('common.saveBar.saving') : t('common.saveBar.save') }}
        </v-btn>
      </v-sheet>
    </template>

    <v-dialog v-model="confirmOpen" max-width="480">
      <v-card>
        <v-card-title class="text-h6">{{ t('limits.confirm.title') }}</v-card-title>
        <v-card-text>{{ confirmMessage }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="cleanupBusy" @click="confirmOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="warning" variant="flat" :loading="cleanupBusy" @click="submitCleanup">{{ t('limits.confirm.submit') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>