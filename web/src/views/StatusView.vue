<template>
  <v-sheet class="wx-status-root bg-background d-flex flex-column overflow-hidden" color="background" style="height: 100dvh">
    <v-toolbar flat border="b" color="surface" density="compact">
      <v-btn icon="mdi-arrow-left" variant="text" :aria-label="t('status.back')" :title="t('status.back')" @click="goBack" />
      <v-toolbar-title class="text-subtitle-1 font-weight-medium">{{ t('status.title') }}</v-toolbar-title>
      <v-spacer />
      <span class="text-caption text-medium-emphasis mr-2 d-none d-sm-inline">{{ t('status.autoRefresh') }}</span>
      <v-btn
        icon="mdi-refresh"
        size="small"
        variant="tonal"
        class="mr-2"
        :loading="loading"
        :aria-label="t('status.refresh')"
        :title="t('status.refresh')"
        @click="load()"
      />
    </v-toolbar>

    <div class="flex-grow-1 overflow-y-auto">
      <v-container style="max-width: 960px" class="py-6">
        <div v-if="loading && !data" class="d-flex flex-column align-center justify-center ga-3 py-12">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span class="text-medium-emphasis">{{ t('status.loading') }}</span>
        </div>

        <v-alert v-else-if="errorMsg && !data" class="mb-4" type="error" variant="tonal">{{ errorMsg }}</v-alert>

        <v-alert v-else-if="data && !data.enabled" class="mb-4" type="info" variant="tonal">
          <div class="font-weight-medium">{{ t('status.disabled') }}</div>
          <div class="text-caption">{{ t('status.disabledHint') }}</div>
        </v-alert>

        <template v-else-if="data?.enabled">
          <v-alert v-if="errorMsg" class="mb-3" density="compact" type="warning" variant="tonal">{{ errorMsg }}</v-alert>

          <v-card variant="flat" rounded="lg" class="mb-4">
            <v-card-text class="d-flex flex-column flex-sm-row align-center ga-4">
              <v-avatar size="64" rounded="lg">
                <v-img :alt="displaySiteName" src="/icon-192.png" cover />
              </v-avatar>
              <div class="flex-grow-1 text-center text-sm-left">
                <div class="text-h6 font-weight-medium">{{ displaySiteName }}</div>
                <div class="d-flex flex-wrap justify-center justify-sm-start align-center ga-2 mt-2">
                  <v-chip color="success" size="small" variant="tonal">
                    <v-icon icon="mdi-check-circle-outline" size="15" class="mr-1" />
                    {{ t('status.running') }}
                  </v-chip>
                  <v-chip v-if="runtime?.appVersion" size="small" variant="tonal">v{{ runtime.appVersion }}</v-chip>
                  <v-chip v-if="data.time" size="small" variant="tonal">{{ t('status.updatedAt', { time: formatTime(data.time) }) }}</v-chip>
                </div>
              </div>
            </v-card-text>
          </v-card>

          <v-row dense>
            <v-col v-if="data.cpu" cols="12" md="6">
              <v-card variant="flat" rounded="lg" class="h-100">
                <v-card-text>
                  <div class="d-flex align-center justify-space-between mb-2">
                    <span class="text-body-2 text-medium-emphasis">
                      <v-icon icon="mdi-cpu-64-bit" size="18" class="mr-1" />{{ t('status.cpu.title') }}
                    </span>
                    <span class="text-h6 font-weight-medium wx-status-pct">{{ fmtPercent(data.cpu.percent) }}</span>
                  </div>
                  <v-progress-linear :model-value="clampPct(data.cpu.percent)" color="primary" height="8" rounded />
                  <div class="text-caption text-medium-emphasis mt-2">{{ t('status.cpu.sub', { n: data.cpu.cores }) }}</div>
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="data.memory" cols="12" md="6">
              <v-card variant="flat" rounded="lg" class="h-100">
                <v-card-text>
                  <div class="d-flex align-center justify-space-between mb-2">
                    <span class="text-body-2 text-medium-emphasis">
                      <v-icon icon="mdi-memory" size="18" class="mr-1" />{{ t('status.memory.title') }}
                    </span>
                    <span class="text-h6 font-weight-medium wx-status-pct">{{ fmtPercent(data.memory.percent) }}</span>
                  </div>
                  <v-progress-linear :model-value="clampPct(data.memory.percent)" color="secondary" height="8" rounded />
                  <div class="text-caption text-medium-emphasis mt-2">
                    {{ t('status.memory.used', { used: fmtMb(data.memory.usedMb), total: fmtMb(data.memory.totalMb) }) }}
                  </div>
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="data.storage" cols="12" md="6">
              <v-card variant="flat" rounded="lg" class="h-100">
                <v-card-text>
                  <div class="d-flex align-center justify-space-between mb-2">
                    <span class="text-body-2 text-medium-emphasis">
                      <v-icon icon="mdi-harddisk" size="18" class="mr-1" />{{ t('status.storage.title') }}
                    </span>
                    <span class="text-h6 font-weight-medium wx-status-pct">{{ fmtPercent(data.storage.diskUsedPercent) }}</span>
                  </div>
                  <v-progress-linear :model-value="clampPct(data.storage.diskUsedPercent)" color="info" height="8" rounded />
                  <div class="text-caption text-medium-emphasis mt-2">
                    {{ t('status.storage.disk', { used: fmtMb(data.storage.diskUsedMb), total: fmtMb(data.storage.diskTotalMb), free: fmtMb(data.storage.diskFreeMb) }) }}
                  </div>
                  <div class="text-caption text-medium-emphasis mt-1">
                    {{ t('status.storage.data', { size: fmtMb(data.storage.dataSizeMb), files: fmtNum(data.storage.dataFiles) }) }}
                  </div>
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="data.network" cols="12" md="6">
              <v-card variant="flat" rounded="lg" class="h-100">
                <v-card-text>
                  <div class="text-body-2 text-medium-emphasis mb-2">
                    <v-icon icon="mdi-swap-vertical" size="18" class="mr-1" />{{ t('status.network.title') }}
                  </div>
                  <div class="d-flex flex-wrap ga-4">
                    <div class="flex-grow-1">
                      <div class="text-caption text-medium-emphasis">{{ t('status.network.down') }}</div>
                      <div class="text-h6 font-weight-medium text-success">↓ {{ fmtRate(data.network.rxBps) }}</div>
                    </div>
                    <div class="flex-grow-1">
                      <div class="text-caption text-medium-emphasis">{{ t('status.network.up') }}</div>
                      <div class="text-h6 font-weight-medium text-info">↑ {{ fmtRate(data.network.txBps) }}</div>
                    </div>
                  </div>
                  <div class="text-caption text-medium-emphasis mt-2">
                    {{ t('status.network.total', { down: fmtBytes(data.network.rxTotalBytes), up: fmtBytes(data.network.txTotalBytes) }) }}
                  </div>
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="resourceSeries.length" cols="12" lg="6">
              <v-card variant="flat" rounded="lg" class="h-100">
                <v-card-title class="d-flex flex-wrap align-center ga-2">
                  <v-icon icon="mdi-chart-line" size="18" />
                  <span class="text-subtitle-2 font-weight-medium">{{ t('status.chart.resource') }}</span>
                  <v-spacer />
                  <span class="text-caption text-medium-emphasis">{{ t('status.chart.recent', { n: historyMinutes }) }}</span>
                </v-card-title>
                <v-card-text>
                  <div class="d-flex flex-wrap ga-3 mb-2">
                    <span v-for="s in resourceSeries" :key="s.name" class="d-flex align-center ga-1 text-caption text-medium-emphasis">
                      <span class="wx-trend-legend" :style="{ background: s.color }" />{{ s.name }}
                    </span>
                  </div>
                  <trend-chart
                    :series="resourceSeries"
                    :labels="historyLabels"
                    :max="100"
                    :height="170"
                    :format="v => fmtPercent(v)"
                    :empty-text="t('status.chart.empty')"
                  />
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="trafficSeries.length" cols="12" lg="6">
              <v-card variant="flat" rounded="lg" class="h-100">
                <v-card-title class="d-flex flex-wrap align-center ga-2">
                  <v-icon icon="mdi-chart-areaspline" size="18" />
                  <span class="text-subtitle-2 font-weight-medium">{{ t('status.chart.traffic') }}</span>
                  <v-spacer />
                  <span class="text-caption text-medium-emphasis">{{ t('status.chart.recent', { n: historyMinutes }) }}</span>
                </v-card-title>
                <v-card-text>
                  <div class="d-flex flex-wrap ga-3 mb-2">
                    <span v-for="s in trafficSeries" :key="s.name" class="d-flex align-center ga-1 text-caption text-medium-emphasis">
                      <span class="wx-trend-legend" :style="{ background: s.color }" />{{ s.name }}
                    </span>
                  </div>
                  <trend-chart
                    :series="trafficSeries"
                    :labels="historyLabels"
                    :height="170"
                    :format="v => fmtRate(v)"
                    :empty-text="t('status.chart.empty')"
                  />
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="runtime" cols="12">
              <v-card variant="flat" rounded="lg">
                <v-card-title class="text-body-2 text-medium-emphasis font-weight-regular py-2">
                  {{ t('status.runtime.title') }}
                </v-card-title>
                <v-card-text>
                  <v-row dense>
                    <v-col cols="6" sm="4" md="3">
                      <div class="text-caption text-medium-emphasis">{{ t('status.runtime.version') }}</div>
                      <div class="text-body-2 font-weight-medium">{{ runtime.appVersion ? 'v' + runtime.appVersion : '—' }}</div>
                    </v-col>
                    <v-col cols="6" sm="4" md="3">
                      <div class="text-caption text-medium-emphasis">{{ t('status.runtime.uptime') }}</div>
                      <div class="text-body-2 font-weight-medium">{{ fmtUptime(runtime.uptimeSeconds) }}</div>
                    </v-col>
                    <v-col cols="6" sm="4" md="3">
                      <div class="text-caption text-medium-emphasis">{{ t('status.runtime.online') }}</div>
                      <div class="text-body-2 font-weight-medium">{{ fmtNum(runtime.onlineUsers) }}</div>
                    </v-col>
                    <v-col cols="6" sm="4" md="3">
                      <div class="text-caption text-medium-emphasis">{{ t('status.runtime.cores') }}</div>
                      <div class="text-body-2 font-weight-medium">{{ runtime.cores }}</div>
                    </v-col>
                    <v-col cols="12" sm="6" md="6">
                      <div class="text-caption text-medium-emphasis">{{ t('status.runtime.os') }}</div>
                      <div class="text-body-2 font-weight-medium">{{ runtime.osArch || '—' }}</div>
                    </v-col>
                    <v-col cols="12" sm="6" md="6">
                      <div class="text-caption text-medium-emphasis">{{ t('status.runtime.go') }}</div>
                      <div class="text-body-2 font-weight-medium">{{ runtime.goVersion || '—' }}</div>
                    </v-col>
                  </v-row>
                </v-card-text>
              </v-card>
            </v-col>

            <v-col v-if="data.cloudflare?.configured" cols="12">
              <v-card variant="flat" rounded="lg">
                <v-card-title class="d-flex flex-wrap align-center ga-2">
                  <v-icon icon="mdi-cloud-outline" size="20" />
                  <span class="text-subtitle-2 font-weight-medium">{{ t('status.cf.title') }}</span>
                  <v-spacer />
                  <v-chip v-if="data.cloudflare.ok" size="x-small" color="success" variant="tonal">{{ data.cloudflare.today?.date || '' }}</v-chip>
                  <v-chip v-else-if="data.cloudflare.pending" size="x-small" color="info" variant="tonal">{{ t('status.cf.pending') }}</v-chip>
                  <v-chip v-else size="x-small" color="error" variant="tonal">{{ t('status.cf.unavailable') }}</v-chip>
                </v-card-title>
                <v-card-text>
                  <template v-if="data.cloudflare.ok">
                    <v-row dense class="mb-2">
                      <v-col cols="6" md="3">
                        <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.todayRequests') }}</div>
                          <div class="text-h6 font-weight-medium">{{ fmtNum(data.cloudflare.requests) }}</div>
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.yesterday', { n: fmtNum(data.cloudflare.yesterday?.requests ?? 0) }) }}</div>
                        </v-sheet>
                      </v-col>
                      <v-col cols="6" md="3">
                        <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.todayBytes') }}</div>
                          <div class="text-h6 font-weight-medium">{{ fmtBytes(data.cloudflare.bytes) }}</div>
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.yesterday', { n: fmtBytes(data.cloudflare.yesterday?.bytes ?? 0) }) }}</div>
                        </v-sheet>
                      </v-col>
                      <v-col cols="6" md="3">
                        <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.cached') }}</div>
                          <div class="text-h6 font-weight-medium">{{ fmtBytes(data.cloudflare.cachedBytes) }}</div>
                        </v-sheet>
                      </v-col>
                      <v-col cols="6" md="3">
                        <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.threats') }}</div>
                          <div class="text-h6 font-weight-medium">{{ fmtNum(data.cloudflare.threats) }}</div>
                          <div class="text-caption text-medium-emphasis">{{ t('status.cf.uniques') }}: {{ fmtNum(data.cloudflare.uniques) }}</div>
                        </v-sheet>
                      </v-col>
                    </v-row>
                    <template v-if="cfHourSeries.length">
                      <div class="text-caption text-medium-emphasis mb-1">{{ t('status.cf.hours') }}</div>
                      <trend-chart
                        :series="cfHourSeries"
                        :labels="cfHours.map(h => shortClock(h.ts))"
                        :height="140"
                        :format="v => fmtNum(v)"
                        :empty-text="t('status.cf.empty')"
                      />
                    </template>
                    <template v-if="cfBytesSeries.length">
                      <div class="text-caption text-medium-emphasis mb-1 mt-3">{{ t('status.cf.daysBytes') }}</div>
                      <trend-chart
                        :series="cfBytesSeries"
                        :labels="cfDays.map(d => shortDate(d.date))"
                        :height="140"
                        :format="v => fmtBytes(v)"
                        :empty-text="t('status.cf.empty')"
                      />
                    </template>
                    <template v-if="cfDays.length">
                      <div class="text-caption text-medium-emphasis mb-1 mt-3">{{ t('status.cf.sevenDays') }}</div>
                      <div class="d-flex align-end ga-1" style="height: 120px">
                        <div
                          v-for="d in cfDays"
                          :key="d.date"
                          class="flex-grow-1 d-flex flex-column align-center h-100"
                          :title="`${d.date}: ${fmtNum(d.requests)} · ${fmtBytes(d.bytes)}`"
                          @click="cfBarTip = cfBarTip === d.date ? '' : d.date"
                        >
                          <span class="text-caption text-medium-emphasis wx-status-bar-num">{{ fmtNum(d.requests) }}</span>
                          <div class="flex-grow-1 d-flex align-end w-100 px-1">
                            <div class="w-100 bg-primary rounded-t" :style="{ height: cfBar(d.requests) + '%' }" />
                          </div>
                          <span class="text-caption text-medium-emphasis">{{ shortDate(d.date) }}</span>
                        </div>
                      </div>
                      <div v-if="cfBarTip" class="text-caption text-medium-emphasis mt-2">
                        {{ cfBarTip }}: {{ fmtNum(cfDays.find(d => d.date === cfBarTip)?.requests) }} · {{ fmtBytes(cfDays.find(d => d.date === cfBarTip)?.bytes) }}
                      </div>
                    </template>
                    <div v-else class="text-caption text-medium-emphasis">{{ t('status.cf.empty') }}</div>
                  </template>
                  <div v-else class="text-center py-6">
                    <v-progress-circular v-if="data.cloudflare.pending" indeterminate color="primary" size="26" width="3" />
                    <div v-else class="text-caption text-medium-emphasis">{{ t('status.cf.unavailable') }}</div>
                  </div>
                </v-card-text>
              </v-card>
            </v-col>
          </v-row>

          <div class="text-caption text-medium-emphasis text-center mt-5">{{ t('status.footer') }}</div>
        </template>
      </v-container>
    </div>
  </v-sheet>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import { api, getAccessToken } from '@/lib/api'
  import { t } from '@/lib/i18n'
  import { setSiteName, siteName } from '@/lib/site'
  import TrendChart, { type TrendSeries } from '@/components/TrendChart.vue'

  interface MetricPoint {
    ts: number
    cpu?: number
    mem?: number
    rxBps?: number
    txBps?: number
    rxTotal?: number
    txTotal?: number
    heapMb?: number
    goroutines?: number
    online?: number
  }

  interface CloudflareHour {
    ts: number
    requests: number
    bytes: number
  }

  interface CloudflareDay {
    date: string
    requests: number
    bytes: number
    cachedBytes: number
    threats: number
    uniques: number
  }

  interface CloudflareStats {
    configured: boolean
    ok?: boolean
    pending?: boolean
    updatedAt?: string
    today?: { date: string; requests: number; bytes: number }
    yesterday?: { date: string; requests: number; bytes: number }
    requests?: number
    bytes?: number
    cachedBytes?: number
    threats?: number
    uniques?: number
    days?: CloudflareDay[]
    hours?: CloudflareHour[]
  }

  interface StatusData {
    enabled: boolean
    time?: string
    siteName?: string
    cpu?: { percent: number; cores: number }
    memory?: { totalMb: number; usedMb: number; percent: number }
    storage?: {
      diskTotalMb: number
      diskFreeMb: number
      diskUsedMb: number
      diskUsedPercent: number
      dataBytes: number
      dataSizeMb: number
      dataFiles: number
    }
    network?: { rxBps: number; txBps: number; rxTotalBytes: number; txTotalBytes: number }
    runtime?: {
      appVersion?: string
      buildVersion?: string
      uptimeSeconds: number
      onlineUsers: number
      cores: number
      goVersion?: string
      osArch?: string
      startedAt?: string
    }
    cloudflare?: CloudflareStats
    history?: MetricPoint[]
    historyIntervalSeconds?: number
  }

  const router = useRouter()
  const data = ref<StatusData | null>(null)
  const loading = ref(false)
  const errorMsg = ref('')
  let timer: ReturnType<typeof setTimeout> | undefined
  let inFlight = false
  let failures = 0
  let backoffUntil = 0
  const BASE_REFRESH_MS = 3000
  const MAX_REFRESH_MS = 30000

  function nextRefreshDelay (): number {
    const wait = backoffUntil - Date.now()
    if (wait > 0) return wait
    if (failures > 0) {
      return Math.min(MAX_REFRESH_MS, BASE_REFRESH_MS * 2 ** Math.min(failures, 3)) + Math.floor(Math.random() * 400)
    }
    return BASE_REFRESH_MS
  }

  function scheduleRefresh (): void {
    if (timer !== undefined) clearTimeout(timer)
    timer = setTimeout(() => {
      timer = undefined
      if (document.hidden) {
        scheduleRefresh()
        return
      }
      void load(true).finally(() => scheduleRefresh())
    }, nextRefreshDelay())
  }

  const runtime = computed(() => data.value?.runtime ?? null)
  const cfDays = computed(() => data.value?.cloudflare?.days ?? [])
  const cfHours = computed(() => data.value?.cloudflare?.hours ?? [])
  const cfMax = computed(() => Math.max(1, ...cfDays.value.map(d => d.requests ?? 0)))
  const displaySiteName = computed(() => data.value?.siteName || siteName.value || '大面聊天')
  const cfBarTip = ref('')

  const history = computed<MetricPoint[]>(() => data.value?.history ?? [])
  const historyMinutes = computed(() => Math.max(1, Math.round(history.value.length * (data.value?.historyIntervalSeconds ?? 6) / 60)))
  const historyLabels = computed(() => history.value.map(p => shortClock(p.ts)))
  const resourceSeries = computed<TrendSeries[]>(() => {
    const out: TrendSeries[] = []
    if (history.value.some(p => p.cpu !== undefined)) {
      out.push({ name: t('status.cpu.title'), color: 'rgb(var(--v-theme-primary))', values: history.value.map(p => p.cpu ?? 0) })
    }
    if (history.value.some(p => p.mem !== undefined)) {
      out.push({ name: t('status.memory.title'), color: 'rgb(var(--v-theme-secondary))', values: history.value.map(p => p.mem ?? 0) })
    }
    return out
  })
  const trafficSeries = computed<TrendSeries[]>(() => {
    if (!history.value.some(p => p.rxBps !== undefined)) return []
    return [
      { name: t('status.network.down'), color: 'rgb(var(--v-theme-success))', values: history.value.map(p => p.rxBps ?? 0) },
      { name: t('status.network.up'), color: 'rgb(var(--v-theme-info))', values: history.value.map(p => p.txBps ?? 0) },
    ]
  })
  const cfHourSeries = computed<TrendSeries[]>(() => cfHours.value.length
    ? [{ name: t('status.cf.requests'), color: 'rgb(var(--v-theme-primary))', values: cfHours.value.map(h => h.requests ?? 0) }]
    : [])
  const cfBytesSeries = computed<TrendSeries[]>(() => cfDays.value.length
    ? [{ name: t('status.cf.bytes'), color: 'rgb(var(--v-theme-info))', values: cfDays.value.map(d => d.bytes ?? 0) }]
    : [])

  function shortClock (unixSeconds: number): string {
    if (!Number.isFinite(unixSeconds) || unixSeconds <= 0) return ''
    const d = new Date(unixSeconds * 1000)
    const p = (n: number) => String(n).padStart(2, '0')
    return `${p(d.getHours())}:${p(d.getMinutes())}`
  }

  async function load (silent = false): Promise<void> {
    if (inFlight) return
    if (silent && Date.now() < backoffUntil) return
    inFlight = true
    if (!silent) loading.value = true
    try {
      const res = await api.get<StatusData>('/status')
      data.value = res.data
      errorMsg.value = ''
      failures = 0
      backoffUntil = 0
      if (res.data?.siteName) setSiteName(res.data.siteName)
    } catch (err: any) {
      failures = Math.min(failures + 1, 5)
      const status = Number(err?.response?.status ?? 0)
      const retryAfter = Number(err?.response?.headers?.['retry-after'] ?? 0)
      if (status === 429 || (Number.isFinite(retryAfter) && retryAfter > 0)) {
        const seconds = Number.isFinite(retryAfter) && retryAfter > 0 ? retryAfter : 2
        backoffUntil = Date.now() + Math.max(1, seconds) * 1000
        errorMsg.value = t('status.rateLimited')
      } else {
        errorMsg.value = err?.response?.data?.error || err?.message || t('status.loadFailed')
      }
    } finally {
      inFlight = false
      loading.value = false
    }
  }

  function clampPct (n: number | undefined | null): number {
    const v = Number(n ?? 0)
    return Number.isFinite(v) ? Math.max(0, Math.min(100, v)) : 0
  }

  function fmtNum (n: number | undefined | null): string {
    if (n === undefined || n === null || !Number.isFinite(Number(n))) return '—'
    return Number(n).toLocaleString()
  }

  function fmtPercent (n: number | undefined | null): string {
    const v = Number(n ?? 0)
    if (!Number.isFinite(v)) return '0%'
    return `${v.toFixed(v >= 10 ? 0 : 1)}%`
  }

  function fmtMb (mb: number | undefined | null): string {
    const v = Number(mb ?? 0)
    if (!Number.isFinite(v)) return '—'
    if (v >= 1024) return `${(v / 1024).toFixed(v >= 10240 ? 0 : 1)} GB`
    return `${Math.round(v)} MB`
  }

  function fmtBytes (n: number | undefined | null): string {
    const v = Number(n ?? 0)
    if (!Number.isFinite(v) || v <= 0) return '0 B'
    if (v >= 1073741824) return `${(v / 1073741824).toFixed(2)} GB`
    if (v >= 1048576) return `${(v / 1048576).toFixed(2)} MB`
    if (v >= 1024) return `${(v / 1024).toFixed(1)} KB`
    return `${Math.round(v)} B`
  }

  function fmtRate (bps: number | undefined | null): string {
    return `${fmtBytes(bps)}/s`
  }

  function fmtUptime (sec: number | undefined | null): string {
    const s = Math.max(0, Math.floor(Number(sec ?? 0)))
    const d = Math.floor(s / 86400)
    const h = Math.floor((s % 86400) / 3600)
    const m = Math.floor((s % 3600) / 60)
    if (d > 0) return `${d}d ${h}h ${m}m`
    if (h > 0) return `${h}h ${m}m`
    if (m > 0) return `${m}m`
    return `${s}s`
  }

  function formatTime (iso?: string): string {
    try {
      const d = iso ? new Date(iso) : new Date()
      const p = (n: number) => String(n).padStart(2, '0')
      return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
    } catch {
      return ''
    }
  }

  function shortDate (d: string): string {
    const m = /^\d{4}-(\d{2})-(\d{2})/.exec(d)
    return m ? `${m[1]}-${m[2]}` : d
  }

  function cfBar (v: number | undefined): number {
    const n = Number(v ?? 0)
    if (n <= 0) return 2
    return Math.max(3, Math.min(100, (n / cfMax.value) * 100))
  }

  function goBack (): void {
    const state = window.history.state as { back?: unknown } | null
    const back = state && typeof state.back === 'string' ? state.back : ''
    if (back && back !== '/status') {
      router.back()
      return
    }
    if (getAccessToken()) router.replace({ name: 'settings' })
    else router.replace({ name: 'login' })
  }

  onMounted(() => {
    void load()
    scheduleRefresh()
  })

  onBeforeUnmount(() => {
    if (timer !== undefined) clearTimeout(timer)
  })
</script>

<style scoped>
  .wx-trend-legend { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
  .wx-status-pct { flex: 0 0 auto; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .wx-status-bar-num { white-space: nowrap; font-size: 10px; font-variant-numeric: tabular-nums; }
</style>
