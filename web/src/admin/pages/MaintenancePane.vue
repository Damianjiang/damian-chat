<script setup lang="ts">

import { computed, onMounted, ref } from 'vue'

import { getMaintenance, postMaintenanceCleanup, type MaintenanceInfo } from '../api'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'

const info = ref<MaintenanceInfo | null>(null)
const loading = ref(false)
const running = ref(false)
const olderDays = ref(7)
const targets = ref({ logs: true, temp: true, cache: true, data: false })

function fmt (n: number): string {
  if (!n) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let v = n
  while (v >= 1024 && i < units.length - 1) { v /= 1024; i++ }
  return `${v.toFixed(i ? 1 : 0)} ${units[i]}`
}

const usageRows = computed(() => {
  if (!info.value) return []
  return Object.entries(info.value.usage).map(([k, v]) => ({ key: k, ...v }))
})

async function load (): Promise<void> {
  loading.value = true
  try { info.value = await getMaintenance() } catch (err) { toastError(err) } finally { loading.value = false }
}

async function run (): Promise<void> {
  running.value = true
  try {
    await postMaintenanceCleanup({ ...targets.value, olderDays: Number(olderDays.value) })
    showToast(t('maintenance.done'), 'success')
    await load()
  } catch (err) { toastError(err) } finally { running.value = false }
}

onMounted(() => { void load() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('maintenance.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

    <v-row dense>
      <v-col cols="12" sm="6" md="4">
        <v-card variant="tonal" class="pa-4">
          <div class="text-caption text-medium-emphasis">{{ t('maintenance.total') }}</div>
          <div class="text-h5 font-weight-medium">{{ fmt(info?.totalBytes ?? 0) }}</div>
        </v-card>
      </v-col>
      <v-col cols="12" sm="6" md="4">
        <v-card variant="tonal" class="pa-4">
          <div class="text-caption text-medium-emphasis">{{ t('maintenance.diskFree') }}</div>
          <div class="text-h5 font-weight-medium">{{ fmt(info?.diskFree ?? 0) }}</div>
        </v-card>
      </v-col>
      <v-col cols="12" sm="6" md="4">
        <v-card variant="tonal" class="pa-4">
          <div class="text-caption text-medium-emphasis">{{ t('maintenance.shards') }}</div>
          <div class="text-h5 font-weight-medium">{{ info?.maxShards ?? 0 }}</div>
        </v-card>
      </v-col>
    </v-row>

    <v-card variant="flat" class="mt-4 mb-4">
      <v-card-text>
        <div class="text-subtitle-2 mb-3">{{ t('maintenance.usage') }}</div>
        <v-table density="compact">
          <thead>
            <tr>
              <th>{{ t('maintenance.path') }}</th>
              <th>{{ t('maintenance.bytes') }}</th>
              <th>{{ t('maintenance.files') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in usageRows" :key="row.key">
              <td class="text-caption">{{ row.path }}</td>
              <td>{{ fmt(row.bytes) }}</td>
              <td>{{ row.files }}</td>
            </tr>
          </tbody>
        </v-table>
        <div v-for="(shards, name) in (info?.shards ?? {})" :key="name" class="mt-3">
          <div class="text-caption text-medium-emphasis mb-1">{{ name }} · {{ shards.length }}</div>
          <div class="d-flex flex-wrap ga-2">
            <v-chip v-for="s in shards" :key="s.name" size="small" variant="tonal">
              {{ s.name }} · {{ fmt(s.bytes) }}
            </v-chip>
          </div>
        </div>
      </v-card-text>
    </v-card>

    <v-card variant="flat">
      <v-card-text>
        <v-row dense>
          <v-col v-for="key in (['logs', 'temp', 'cache', 'data'] as const)" :key="key" cols="12" sm="6" md="3">
            <v-switch v-model="targets[key]" color="primary" density="compact" hide-details :label="t(`maintenance.${key}`)" />
          </v-col>
          <v-col cols="12" sm="6" md="4">
            <v-text-field v-model.number="olderDays" type="number" min="1" max="3650" :label="t('maintenance.olderDays')" density="compact" />
          </v-col>
          <v-col cols="12" class="d-flex align-center ga-3">
            <v-btn color="primary" :loading="running" @click="run">{{ t('maintenance.run') }}</v-btn>
            <span class="text-caption text-medium-emphasis">{{ t('maintenance.hint') }}</span>
          </v-col>
        </v-row>
      </v-card-text>
    </v-card>
  </div>
</template>
