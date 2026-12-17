<script setup lang="ts">

import { computed, onMounted, ref } from 'vue'

import { getHoneypot, setHoneypot, type Honeypot } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'


const loading = ref(false)
const saving = ref(false)
const data = ref<Honeypot | null>(null)
const enabled = ref(false)
const tarpit = ref(false)
const savedEnabled = ref(false)
const savedTarpit = ref(false)

const dirty = computed(() => !!data.value && (enabled.value !== savedEnabled.value || tarpit.value !== savedTarpit.value))

function discard (): void {
  enabled.value = savedEnabled.value
  tarpit.value = savedTarpit.value
}

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getHoneypot(100)
    data.value = res
    enabled.value = res.enabled
    tarpit.value = res.tarpit
    savedEnabled.value = res.enabled
    savedTarpit.value = res.tarpit
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function saveSwitch (): Promise<boolean> {
  saving.value = true
  try {
    const res = await setHoneypot(enabled.value, tarpit.value)
    enabled.value = res.enabled
    tarpit.value = res.tarpit
    savedEnabled.value = res.enabled
    savedTarpit.value = res.tarpit
    showToast(t('honeypot.saveDone'), 'success')
    await load()
    return true
  } catch (err) {
    toastError(err)
    return false
  } finally {
    saving.value = false
  }
}

onMounted(() => { void load() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('honeypot.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('honeypot.config.title') }}</v-card-title>
      <v-card-text>
        <div class="d-flex flex-column ga-3">
          <v-switch v-model="enabled" :label="t('honeypot.config.enabled')" hide-details />
          <v-switch v-model="tarpit" :label="t('honeypot.config.tarpit')" hide-details />
        </div>
      </v-card-text>
    </v-card>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-medium">
        {{ t('honeypot.events.title') }}
        <v-chip size="x-small" variant="tonal" color="primary">{{ data?.events.length ?? 0 }}</v-chip>
      </v-card-title>
      <v-card-text>
        <div v-if="loading && !data" class="d-flex flex-column align-center justify-center ga-3 py-12">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
        </div>
        <v-empty-state
          v-else-if="!data || data.events.length === 0"
          class="py-8"
          icon="mdi-bug-outline"
          :title="t('honeypot.events.empty')"
          :text="t('honeypot.events.emptyHint')"
        />
        <v-table v-else hover density="comfortable" class="text-body-2">
          <thead>
            <tr>
              <th>{{ t('common.time') }}</th>
              <th>{{ t('honeypot.col.ip') }}</th>
              <th>{{ t('honeypot.col.method') }}</th>
              <th>{{ t('honeypot.col.path') }}</th>
              <th>{{ t('honeypot.col.lure') }}</th>
              <th>{{ t('honeypot.col.delay') }}</th>
              <th>{{ t('honeypot.col.canary') }}</th>
              <th>{{ t('honeypot.col.action') }}</th>
              <th>{{ t('honeypot.col.ua') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(ev, i) in data?.events ?? []" :key="i">
              <td class="text-no-wrap">{{ formatTime(ev.ts) }}</td>
              <td class="text-no-wrap">{{ ev.ip || t('common.dash') }}</td>
              <td class="text-no-wrap"><v-chip size="small" variant="tonal">{{ ev.method || t('common.dash') }}</v-chip></td>
              <td class="text-caption">{{ ev.path }}</td>
              <td class="text-no-wrap">{{ ev.lure || t('common.dash') }}</td>
              <td class="text-no-wrap">{{ ev.delayMs }}</td>
              <td class="text-caption">{{ (ev.canaries ?? []).join(', ') || t('common.dash') }}</td>
              <td class="text-no-wrap">{{ ev.action || t('common.dash') }}</td>
              <td class="text-caption" style="max-width: 320px; word-break: break-word">{{ ev.ua || t('common.dash') }}</td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
    </v-card>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-medium">
        {{ t('honeypot.canaries.title') }}
        <v-chip size="x-small" variant="tonal" color="primary">{{ data?.canaries.length ?? 0 }}</v-chip>
      </v-card-title>
      <v-card-text>
        <v-empty-state
          v-if="!data || data.canaries.length === 0"
          class="py-8"
          icon="mdi-key-variant"
          :title="t('honeypot.canaries.empty')"
          :text="t('honeypot.canaries.emptyHint')"
        />
        <v-table v-else hover density="comfortable" class="text-body-2">
          <thead>
            <tr>
              <th>{{ t('honeypot.col.id') }}</th>
              <th>{{ t('honeypot.col.type') }}</th>
              <th>{{ t('honeypot.col.value') }}</th>
              <th>{{ t('honeypot.col.createdAt') }}</th>
              <th>{{ t('honeypot.col.plantedAt') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="c in data?.canaries ?? []" :key="c.id">
              <td class="text-no-wrap">{{ c.id }}</td>
              <td class="text-no-wrap">{{ c.type }}</td>
              <td class="text-caption" style="word-break: break-all">{{ c.value }}</td>
              <td class="text-no-wrap">{{ formatTime(c.createdAt) }}</td>
              <td class="text-no-wrap">{{ formatTime(c.plantedAt) }}</td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
    </v-card>

    <v-sheet color="surface-variant" rounded="lg" class="d-flex flex-wrap align-center ga-3 pa-3">
      <v-chip :color="dirty ? 'warning' : undefined" :variant="dirty ? 'tonal' : 'text'" size="small">
        {{ dirty ? t('common.saveBar.dirty') : t('common.saveBar.clean') }}
      </v-chip>
      <v-spacer />
      <v-btn v-if="dirty" variant="text" :disabled="saving" @click="discard">{{ t('common.saveBar.discard') }}</v-btn>
      <v-btn color="primary" variant="flat" :loading="saving" :disabled="!data || loading || (!dirty && !saving)" @click="saveSwitch">
        {{ saving ? t('common.saveBar.saving') : t('common.saveBar.save') }}
      </v-btn>
    </v-sheet>
  </div>
</template>