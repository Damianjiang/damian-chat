<script setup lang="ts">

import { computed, onMounted, ref, watch } from 'vue'

import { getLogs } from '../api'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'

import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'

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
  <div class="page">
    <PageHeader :title="t('logs.title')">
      <template #actions>
        <v-btn variant="text" :loading="loading" @click="load">
          {{ t('common.refresh') }}
        </v-btn>
      </template>
    </PageHeader>

    <v-card class="surface-card">
      <div class="card-body toolbar-row">
        <v-btn-toggle v-model="logType" color="primary" variant="tonal" mandatory class="toolbar-toggle">
          <v-btn v-for="opt in typeItems" :key="opt.value" :value="opt.value" :title="opt.title">
            {{ opt.title }}
          </v-btn>
        </v-btn-toggle>
        <v-select v-model="lines" :items="lineOptions" :label="t('logs.lines')" class="lines-select" />
      </div>
    </v-card>

    <v-card class="surface-card">
      <div class="card-body">
        <div v-if="loading && logLines.length === 0" class="boot-block">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span>{{ t('common.loading') }}</span>
        </div>
        <EmptyState v-else-if="logLines.length === 0" icon="mdi-console-line" :title="t('logs.empty')" :hint="t('logs.emptyHint')" />
        <div v-else class="log-box" :aria-busy="loading">
          <div v-for="(text, i) in formattedLines" :key="`${logType}-${i}`" class="log-line">
            <span class="log-index">{{ i + 1 }}</span>
            <pre class="log-pre">{{ text }}</pre>
          </div>
        </div>
      </div>
    </v-card>
  </div>
</template>

<style scoped>
.toolbar-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px 12px;
}

.toolbar-toggle {
  flex: 1 1 auto;
  min-width: 220px;
}

.lines-select {
  width: 140px;
  min-width: 120px;
  flex: 0 0 auto;
}

.log-box {
  background: rgb(var(--v-theme-surface-variant));
  border: 1px solid rgba(var(--v-theme-border), 0.7);
  border-radius: 6px;
  padding: 12px;
  max-height: 70vh;
  overflow-y: auto;
  overscroll-behavior: contain;
  scrollbar-gutter: stable;
}

.log-line {
  display: flex;
  gap: 10px;
  padding: 6px 0;
  border-bottom: 1px solid rgba(var(--v-theme-border), 0.5);
  content-visibility: auto;
  contain-intrinsic-size: auto 44px;
}

.log-line:last-child {
  border-bottom: none;
}

.log-index {
  flex: 0 0 32px;
  color: rgb(var(--v-theme-on-surface-variant));
  font-family: ui-monospace, 'SFMono-Regular', Consolas, monospace;
  font-size: 12px;
  text-align: right;
  user-select: none;
}

.log-pre {
  margin: 0;
  flex: 1;
  min-width: 0;
  white-space: pre-wrap;
  word-break: break-word;
  color: rgb(var(--v-theme-on-surface));
  font-family: ui-monospace, 'SFMono-Regular', Consolas, monospace;
  font-size: 12.5px;
  line-height: 1.55;
}

@media (max-width: 600px) {
  .toolbar-row {
    align-items: stretch;
  }

  .toolbar-toggle {
    flex: 1 1 100%;
    min-width: 0;
    width: 100%;
    max-width: 100%;
    display: flex;
    flex-wrap: nowrap;
  }

  .toolbar-toggle :deep(.v-btn) {
    flex: 1 1 0;
    min-width: 0;
    padding-inline: 6px;
    font-size: 0.76rem;
  }

  .lines-select {
    width: 100%;
  }

  .log-box {
    max-height: 62vh;
    padding: 8px;
  }

  .log-pre {
    font-size: 12px;
  }

  .log-index {
    flex-basis: 24px;
  }
}
</style>
