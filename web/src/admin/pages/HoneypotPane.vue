<script setup lang="ts">

import { computed, onMounted, ref } from 'vue'

import { getHoneypot, setHoneypot, type Honeypot } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'

import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import SaveBar from '../components/SaveBar.vue'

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
  <div class="page">
    <PageHeader :title="t('honeypot.title')">
      <template #actions>
        <v-btn variant="text" :loading="loading" @click="load">
          {{ t('common.refresh') }}
        </v-btn>
      </template>
    </PageHeader>

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">{{ t('honeypot.config.title') }}</h2>
      </div>
      <div class="card-body">
        <div class="switch-list">
          <div class="switch-tile">
            <v-switch v-model="enabled" :label="t('honeypot.config.enabled')" />
          </div>
          <div class="switch-tile">
            <v-switch v-model="tarpit" :label="t('honeypot.config.tarpit')" />
          </div>
        </div>
        </div>
    </v-card>

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">
          {{ t('honeypot.events.title') }}
          <span class="count-badge">{{ data?.events.length ?? 0 }}</span>
        </h2>
      </div>
      <div class="card-body">
        <div v-if="loading && !data" class="boot-block">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span>{{ t('common.loading') }}</span>
        </div>
        <EmptyState
          v-else-if="!data || data.events.length === 0"
          icon="mdi-bug-outline"
          :title="t('honeypot.events.empty')"
          :hint="t('honeypot.events.emptyHint')"
        />
        <div v-else class="table-wrap">
          <table class="admin-table admin-table--xwide">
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
                <td class="cell-nowrap mono" :data-label="t('common.time')">{{ formatTime(ev.ts) }}</td>
                <td class="cell-nowrap mono" :data-label="t('honeypot.col.ip')">{{ ev.ip || t('common.dash') }}</td>
                <td class="cell-nowrap" :data-label="t('honeypot.col.method')"><span class="pill method-pill">{{ ev.method || t('common.dash') }}</span></td>
                <td class="cell-path mono" :data-label="t('honeypot.col.path')">{{ ev.path }}</td>
                <td class="cell-nowrap" :data-label="t('honeypot.col.lure')">{{ ev.lure || t('common.dash') }}</td>
                <td class="cell-nowrap" :data-label="t('honeypot.col.delay')">{{ ev.delayMs }}</td>
                <td class="cell-wrap mono" :data-label="t('honeypot.col.canary')">{{ (ev.canaries ?? []).join(', ') || t('common.dash') }}</td>
                <td class="cell-nowrap" :data-label="t('honeypot.col.action')">{{ ev.action || t('common.dash') }}</td>
                <td class="cell-ua" :data-label="t('honeypot.col.ua')">{{ ev.ua || t('common.dash') }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">
          {{ t('honeypot.canaries.title') }}
          <span class="count-badge">{{ data?.canaries.length ?? 0 }}</span>
        </h2>
      </div>
      <div class="card-body">
        <EmptyState
          v-if="!data || data.canaries.length === 0"
          icon="mdi-key-variant"
          :title="t('honeypot.canaries.empty')"
          :hint="t('honeypot.canaries.emptyHint')"
        />
        <div v-else class="table-wrap">
          <table class="admin-table admin-table--wide">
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
                <td class="cell-nowrap mono" :data-label="t('honeypot.col.id')">{{ c.id }}</td>
                <td class="cell-nowrap" :data-label="t('honeypot.col.type')">{{ c.type }}</td>
                <td class="cell-wrap mono break-all" :data-label="t('honeypot.col.value')">{{ c.value }}</td>
                <td class="cell-nowrap mono" :data-label="t('honeypot.col.createdAt')">{{ formatTime(c.createdAt) }}</td>
                <td class="cell-nowrap mono" :data-label="t('honeypot.col.plantedAt')">{{ formatTime(c.plantedAt) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <SaveBar
      :dirty="dirty"
      :saving="saving"
      :disabled="!data || loading"
      @save="saveSwitch"
      @discard="discard"
    />
  </div>
</template>

<style scoped>
.switch-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.method-pill {
  font-family: ui-monospace, 'SFMono-Regular', Consolas, monospace;
  font-size: 0.74rem;
}
</style>
