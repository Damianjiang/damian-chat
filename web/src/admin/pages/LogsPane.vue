<script setup lang="ts">

import { computed, onMounted, ref, watch } from 'vue'

import { getLogs, verifyLogs, type AuditVerifyResult, type LogShard } from '../api'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'


const loading = ref(false)
const logType = ref<'requests' | 'auth' | 'reports' | 'firewall'>('requests')
const lines = ref(100)
const logLines = ref<string[]>([])
const verifyResult = ref<AuditVerifyResult | null>(null)
const verifying = ref(false)
const query = ref({ q: '', ip: '', user: '', status: 0 })
const shards = ref<LogShard[]>([])
const total = ref(0)

const typeItems = computed(() => [
  { value: 'requests', title: t('logs.type.requests') },
  { value: 'auth', title: t('logs.type.auth') },
  { value: 'reports', title: t('logs.type.reports') },
  { value: 'firewall', title: t('logs.type.firewall') },
])

const lineOptions = [50, 100, 300, 500, 1000]

function displayLine (raw: string): string {
  if (!raw) return ''
  try {
    const obj = JSON.parse(raw)
    return typeof obj === 'object' && obj !== null ? JSON.stringify(obj, null, 2) : String(obj)
  } catch {
    return raw
  }
}

const formattedLines = computed(() => logLines.value.map(displayLine))

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getLogs(logType.value, lines.value, {
      q: query.value.q.trim() || undefined,
      ip: query.value.ip.trim() || undefined,
      user: query.value.user.trim() || undefined,
      status: query.value.status || undefined,
    })
    logLines.value = res.lines
    shards.value = res.shards ?? []
    total.value = res.total ?? res.lines.length
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function verify (): Promise<void> {
  verifying.value = true
  try {
    verifyResult.value = await verifyLogs(logType.value)
  } catch (err) {
    toastError(err)
  } finally {
    verifying.value = false
  }
}

onMounted(() => { void load() })

watch([logType, lines], () => { verifyResult.value = null; void load() })

function applyFilter (): void { void load() }
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('logs.title') }}</h1>
      <div class="d-flex align-center ga-2">
        <v-btn variant="text" :loading="verifying" @click="verify">{{ t('logs.verify') }}</v-btn>
        <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
      </div>
    </div>

    <v-alert v-if="verifyResult" class="mb-4" density="compact" :type="verifyResult.valid ? 'success' : 'error'" variant="tonal">
      {{ verifyResult.valid ? t('logs.verifyOk', { count: verifyResult.count, anchor: verifyResult.anchored ? t('logs.verifyAnchored') : t('logs.verifyUnanchored') }) : t('logs.verifyFail', { at: verifyResult.brokenAt, reason: verifyResult.message }) }}
      <span v-if="verifyResult.legacy"> · {{ t('logs.verifyLegacy', { n: verifyResult.legacy }) }}</span>
    </v-alert>

    <v-card variant="flat" class="mb-4">
      <v-card-text>
        <div class="d-flex flex-wrap align-center ga-3">
          <v-btn-toggle v-model="logType" color="primary" variant="tonal" mandatory divided>
            <v-btn v-for="opt in typeItems" :key="opt.value" :value="opt.value" :title="opt.title">
              {{ opt.title }}
            </v-btn>
          </v-btn-toggle>
          <v-select v-model="lines" :items="lineOptions" :label="t('logs.lines')" class="flex-shrink-0" style="max-width: 160px" />
        </div>
        <div class="d-flex flex-wrap align-center ga-3 mt-3">
          <v-text-field v-model="query.q" :label="t('logs.filter.q')" density="compact" hide-details style="max-width: 220px" @keyup.enter="applyFilter" />
          <v-text-field v-model="query.ip" :label="t('logs.filter.ip')" density="compact" hide-details style="max-width: 160px" @keyup.enter="applyFilter" />
          <v-text-field v-model="query.user" :label="t('logs.filter.user')" density="compact" hide-details style="max-width: 160px" @keyup.enter="applyFilter" />
          <v-text-field v-model.number="query.status" type="number" :label="t('logs.filter.status')" density="compact" hide-details style="max-width: 130px" @keyup.enter="applyFilter" />
          <v-btn variant="tonal" color="primary" @click="applyFilter">{{ t('logs.filter.apply') }}</v-btn>
        </div>
        <div v-if="shards.length" class="d-flex flex-wrap align-center ga-2 mt-3">
          <span class="text-caption text-medium-emphasis">{{ t('logs.filter.shards', { n: shards.length, total: total }) }}</span>
          <v-chip v-for="s in shards" :key="s.name" size="x-small" variant="tonal">{{ s.name }}</v-chip>
        </div>
      </v-card-text>
    </v-card>

    <v-card variant="flat">
      <v-card-text>
        <div v-if="loading && logLines.length === 0" class="d-flex flex-column align-center justify-center ga-3 py-12">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
        </div>
        <v-empty-state
          v-else-if="logLines.length === 0"
          class="py-8"
          icon="mdi-console-line"
          :title="t('logs.empty')"
          :text="t('logs.emptyHint')"
        />
        <v-sheet v-else color="surface-variant" rounded="md" class="pa-3 overflow-y-auto" style="max-height: 70vh" :aria-busy="loading">
          <div
            v-for="(text, i) in formattedLines"
            :key="`${logType}-${i}`"
            class="d-flex ga-3 py-1"
          >
            <span class="flex-shrink-0 text-caption text-medium-emphasis text-right" style="flex-basis: 32px; user-select: none">{{ i + 1 }}</span>
            <pre class="flex-grow-1 text-body-2 ma-0" style="white-space: pre-wrap; word-break: break-word">{{ text }}</pre>
          </div>
        </v-sheet>
      </v-card-text>
    </v-card>
  </div>
</template>