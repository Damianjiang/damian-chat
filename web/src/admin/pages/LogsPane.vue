<script setup lang="ts">

import { computed, onMounted, ref, watch } from 'vue'

import { getLogs } from '../api'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'


const loading = ref(false)
const logType = ref<'requests' | 'auth' | 'reports' | 'firewall'>('requests')
const lines = ref(100)
const logLines = ref<string[]>([])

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
    const res = await getLogs(logType.value, lines.value)
    logLines.value = res.lines
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

onMounted(() => { void load() })

watch([logType, lines], () => { void load() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('logs.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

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