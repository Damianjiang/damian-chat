<template>
  <v-dialog :model-value="modelValue" max-width="580" persistent @update:model-value="onModelUpdate">
    <v-card>
      <v-card-title class="text-subtitle-1 font-weight-medium d-flex align-center ga-2 py-2 pr-2">
        <v-icon icon="mdi-database-export-outline" />
        <span class="flex-grow-1 text-truncate">{{ t('backup.title') }}</span>
        <v-btn
          icon="mdi-close"
          size="small"
          variant="text"
          :aria-label="t('backup.close')"
          :disabled="busy"
          :title="t('backup.close')"
          @click="close"
        />
      </v-card-title>
      <v-card-text>
        <p class="text-body-2 mb-2">{{ t('backup.desc') }}</p>
        <p class="text-caption text-medium-emphasis mb-3">{{ t('backup.hint') }}</p>

        <v-alert class="mb-3" color="warning" density="compact" variant="tonal">
          <div class="text-body-2 font-weight-medium">{{ t('backup.privacy.title') }}</div>
          <div class="text-caption">{{ t('backup.privacy.desc') }}</div>
        </v-alert>

        <v-alert
          v-if="summary"
          class="mb-3"
          density="compact"
          :text="t('backup.summary', { messages: summary.messages, media: summary.media, settings: summary.settings })"
          type="info"
          variant="tonal"
        />
        <v-alert v-if="errorMsg" class="mb-3" density="compact" :text="errorMsg" type="error" variant="tonal" />

        <template v-if="busy || doneMsg">
          <div class="d-flex justify-space-between text-caption mb-1">
            <span>{{ progress.text }}</span>
            <span>{{ progress.percent }}%</span>
          </div>
          <v-progress-linear :model-value="progress.percent" color="primary" height="10" rounded />
          <div v-if="doneMsg" class="text-body-2 mt-3">{{ doneMsg }}</div>
          <v-alert v-if="warning" class="mt-3" density="compact" :text="warning" type="warning" variant="tonal" />
        </template>

        <input ref="fileInput" accept=".dmbackup,.json,application/json,application/octet-stream" class="d-none" type="file" @change="onFilePicked">
      </v-card-text>
      <v-card-actions class="px-4 pb-3">
        <v-spacer />
        <v-btn
          color="primary"
          :disabled="busy"
          prepend-icon="mdi-upload"
          variant="tonal"
          @click="pickImport"
        >{{ mode === 'import' && busy ? t('backup.importing') : t('backup.import') }}</v-btn>
        <v-btn
          color="primary"
          :disabled="busy"
          prepend-icon="mdi-download"
          variant="flat"
          @click="doExport"
        >{{ mode === 'export' && busy ? t('backup.exporting') : t('backup.export') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>

  <v-dialog v-model="pwdDialog" max-width="420" persistent>
    <v-card>
      <v-card-title class="text-subtitle-1 font-weight-medium d-flex align-center ga-2 py-2 pr-2">
        <v-icon icon="mdi-lock-outline" />
        <span class="flex-grow-1 text-truncate">
          {{ pwdMode === 'export' ? t('backup.pwd.exportTitle') : t('backup.pwd.importTitle') }}
        </span>
        <v-btn
          icon="mdi-close"
          size="small"
          variant="text"
          :aria-label="t('common.cancel')"
          :title="t('common.cancel')"
          @click="cancelPwd"
        />
      </v-card-title>
      <v-card-text>
        <p class="text-body-2 mb-2">
          {{ pwdMode === 'export' ? t('backup.pwd.exportDesc') : t('backup.pwd.importDesc') }}
        </p>
        <p class="text-caption text-warning mb-3">{{ t('backup.pwd.warn') }}</p>

        <v-text-field
          v-model="pwd"
          autocomplete="current-password"
          class="mb-2"
          :error="!!pwdError"
          :error-messages="pwdError ? [pwdError] : []"
          :label="t('backup.pwd.label')"
          :placeholder="t('backup.pwd.ph')"
          prepend-inner-icon="mdi-lock-outline"
          :type="showPwd ? 'text' : 'password'"
          @keyup.enter="confirmPwd"
        />
        <v-text-field
          v-if="pwdMode === 'export'"
          v-model="pwd2"
          autocomplete="new-password"
          :label="t('backup.pwd.confirm')"
          prepend-inner-icon="mdi-lock-check-outline"
          :type="showPwd ? 'text' : 'password'"
          @keyup.enter="confirmPwd"
        />
        <v-checkbox
          v-model="showPwd"
          color="primary"
          density="compact"
          hide-details
          :label="t('backup.pwd.show')"
        />
      </v-card-text>
      <v-card-actions class="px-4 pb-3">
        <v-spacer />
        <v-btn variant="text" @click="cancelPwd">{{ t('common.cancel') }}</v-btn>
        <v-btn color="primary" variant="flat" @click="confirmPwd">
          {{ pwdMode === 'export' ? t('backup.pwd.exportBtn') : t('backup.pwd.importBtn') }}
        </v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
  import { onBeforeUnmount, reactive, ref, watch } from 'vue'
  import { t } from '@/lib/i18n'
  import {
    downloadBackupBlob,
    exportLocalBackup,
    getLocalBackupSummary,
    importLocalBackup,
    isEncryptedBackupFile,
    type BackupProgress,
    type BackupStats,
  } from '@/lib/localBackup'

  const props = defineProps<{ modelValue: boolean }>()
  const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

  const summary = ref<BackupStats | null>(null)
  const busy = ref(false)
  const mode = ref<'' | 'export' | 'import'>('')
  const progress = reactive<BackupProgress>({ percent: 0, text: '' })
  const doneMsg = ref('')
  const warning = ref('')
  const errorMsg = ref('')
  const fileInput = ref<HTMLInputElement | null>(null)
  let reloadTimer: ReturnType<typeof setTimeout> | null = null

  const pwdDialog = ref(false)
  const pwdMode = ref<'export' | 'import'>('export')
  const pwd = ref('')
  const pwd2 = ref('')
  const pwdError = ref('')
  const showPwd = ref(false)
  const pendingFile = ref<File | null>(null)

  function resetState () {
    doneMsg.value = ''
    warning.value = ''
    errorMsg.value = ''
    progress.percent = 0
    progress.text = ''
  }

  async function refreshSummary () {
    try {
      summary.value = await getLocalBackupSummary()
    } catch {  }
  }

  function onModelUpdate (v: boolean): void {
    if (busy.value) return
    if (!v) cancelPwd()
    emit('update:modelValue', v)
  }

  function close (): void {
    if (busy.value) return
    cancelPwd()
    emit('update:modelValue', false)
  }

  watch(() => props.modelValue, v => {
    if (v) {
      resetState()
      void refreshSummary()
    } else {
      cancelPwd()
    }
  })

  function doExport (): void {
    if (busy.value) return
    resetState()
    pwdMode.value = 'export'
    pwd.value = ''
    pwd2.value = ''
    pwdError.value = ''
    showPwd.value = false
    pendingFile.value = null
    pwdDialog.value = true
  }

  function cancelPwd (): void {
    pwdDialog.value = false
    pwd.value = ''
    pwd2.value = ''
    pwdError.value = ''
    showPwd.value = false
    pendingFile.value = null
  }

  function validatePwd (): string {
    const v = pwd.value
    if (!v) return t('backup.pwd.required')
    if (v.length < 8 || v.length > 32) return t('backup.pwd.rule')
    if (pwdMode.value === 'export' && pwd2.value !== v) return t('backup.pwd.mismatch')
    return ''
  }

  async function confirmPwd (): Promise<void> {
    const err = validatePwd()
    if (err) {
      pwdError.value = err
      return
    }
    const password = pwd.value
    const action = pwdMode.value
    const file = pendingFile.value
    pwdDialog.value = false
    pwd.value = ''
    pwd2.value = ''
    pwdError.value = ''
    showPwd.value = false
    pendingFile.value = null
    if (action === 'export') {
      await runExport(password)
    } else if (file) {
      await runImport(file, password)
    }
  }

  async function runExport (password: string): Promise<void> {
    if (busy.value) return
    resetState()
    busy.value = true
    mode.value = 'export'
    progress.text = t('backup.stage.scan')
    try {
      const res = await exportLocalBackup(password, p => {
        progress.percent = p.percent
        progress.text = p.text
      })
      downloadBackupBlob(res.blob, res.filename)
      doneMsg.value = t('backup.exportDone', {
        messages: res.stats.messages,
        media: res.stats.media,
        settings: res.stats.settings,
      }) + ' ' + t('backup.privacy.keepSafe')
      warning.value = res.warning || ''
      await refreshSummary()
    } catch (err: any) {
      errorMsg.value = err?.message || t('backup.err.unknown')
    } finally {
      busy.value = false
      mode.value = ''
    }
  }

  function pickImport (): void {
    if (busy.value) return
    fileInput.value?.click()
  }

  async function onFilePicked (e: Event): Promise<void> {
    const input = e.target as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file || busy.value) return
    resetState()
    if (await isEncryptedBackupFile(file)) {
      pendingFile.value = file
      pwdMode.value = 'import'
      pwd.value = ''
      pwdError.value = ''
      showPwd.value = false
      pwdDialog.value = true
      return
    }
    // 兼容旧版未加密的明文 JSON 备份
    await runImport(file, null)
  }

  async function runImport (file: File, password: string | null): Promise<void> {
    if (busy.value) return
    resetState()
    busy.value = true
    mode.value = 'import'
    progress.text = t('backup.stage.parsing')
    try {
      const res = await importLocalBackup(file, password, p => {
        progress.percent = p.percent
        progress.text = p.text
      })
      doneMsg.value = t('backup.importDone', {
        messages: res.stats.messages,
        media: res.stats.media,
        settings: res.stats.settings,
      })
      warning.value = res.warning || ''
      await refreshSummary()
      if (!res.warning) {
        doneMsg.value += ' ' + t('backup.reloading')
        reloadTimer = setTimeout(() => { window.location.reload() }, 1500)
      }
    } catch (err: any) {
      errorMsg.value = err?.message || t('backup.err.unknown')
    } finally {
      busy.value = false
      mode.value = ''
    }
  }

  onBeforeUnmount(() => {
    if (reloadTimer) clearTimeout(reloadTimer)
    cancelPwd()
  })
</script>
