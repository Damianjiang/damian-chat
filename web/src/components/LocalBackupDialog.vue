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

        <input ref="fileInput" accept=".json,application/json" class="d-none" type="file" @change="onFilePicked">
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
</template>

<script setup lang="ts">
  import { onBeforeUnmount, reactive, ref, watch } from 'vue'
  import { t } from '@/lib/i18n'
  import {
    downloadBackupBlob,
    exportLocalBackup,
    getLocalBackupSummary,
    importLocalBackup,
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
    emit('update:modelValue', v)
  }

  function close (): void {
    if (busy.value) return
    emit('update:modelValue', false)
  }

  watch(() => props.modelValue, v => {
    if (v) {
      resetState()
      void refreshSummary()
    }
  })

  async function doExport (): Promise<void> {
    if (busy.value) return
    resetState()
    busy.value = true
    mode.value = 'export'
    progress.text = t('backup.stage.scan')
    try {
      const res = await exportLocalBackup(p => {
        progress.percent = p.percent
        progress.text = p.text
      })
      downloadBackupBlob(res.blob, res.filename)
      doneMsg.value = t('backup.exportDone', {
        messages: res.stats.messages,
        media: res.stats.media,
        settings: res.stats.settings,
      })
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
    busy.value = true
    mode.value = 'import'
    progress.text = t('backup.stage.parsing')
    try {
      const res = await importLocalBackup(file, p => {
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
  })
</script>
