<script setup lang="ts">

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

import { getOnline, getOverview, refreshCloudflare, type AdminOverview, type CloudflareStats, type MetricPoint, type Online } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'
import TrendChart, { type TrendSeries } from '@/components/TrendChart.vue'

const loading = ref(false)
const booted = ref(false)
const overview = ref<AdminOverview | null>(null)
const online = ref<Online | null>(null)
const updatedAt = ref('')
const autoRefresh = ref(true)
const refreshingCf = ref(false)
let timer: number | undefined
let inFlight = false

async function load (silent = false): Promise<void> {
  // 上一轮请求尚未返回时跳过本轮自动刷新，避免慢网络下请求堆积。
  if (inFlight) return
  inFlight = true
  if (!silent) loading.value = true
  try {
    const [ov, on] = await Promise.all([getOverview(), getOnline()])
    overview.value = ov
    online.value = on
    updatedAt.value = ov.time || new Date().toISOString()
    booted.value = true
  } catch (err) {
    if (!silent) toastError(err)
  } finally {
    inFlight = false
    loading.value = false
  }
}

async function refreshAll (): Promise<void> {
  if (refreshingCf.value) return
  if (overview.value?.cloudflare?.configured) {
    refreshingCf.value = true
    try { await refreshCloudflare() } catch (err) { toastError(err) } finally { refreshingCf.value = false }
  }
  await load()
}

function startTimer (): void {
  stopTimer()
  if (autoRefresh.value) {
    timer = window.setInterval(() => {
      // 页面不可见时暂停轮询，回到前台再恢复，减少无效请求与服务端负载。
      if (document.hidden) return
      void load(true)
    }, 15000)
  }
}

function stopTimer (): void {
  if (timer !== undefined) {
    window.clearInterval(timer)
    timer = undefined
  }
}

function toggleAuto (): void {
  autoRefresh.value = !autoRefresh.value
  showToast(t(autoRefresh.value ? 'overview.autoRefreshOn' : 'overview.autoRefreshOff'), 'info')
}

watch(autoRefresh, () => { startTimer() })

onMounted(() => {
  void load()
  startTimer()
})

onBeforeUnmount(() => { stopTimer() })

function fmtNum (n: number | undefined | null): string {
  if (n === undefined || n === null) return '—'
  return Number(n).toLocaleString()
}

function fmtMb (mb: number | undefined | null): string {
  const v = Number(mb ?? 0)
  if (!Number.isFinite(v)) return '—'
  if (v >= 1024) return `${(v / 1024).toFixed(v >= 10240 ? 0 : 1)} GB`
  return `${Math.round(v)} MB`
}

function fmtPercent (p: number | undefined | null): string {
  const v = Number(p ?? 0)
  if (!Number.isFinite(v)) return '0%'
  return `${v.toFixed(v >= 10 ? 0 : 1)}%`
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
  if (d > 0) return `${t('overview.days', { n: d })} ${t('overview.hours', { n: h })}`
  if (h > 0) return `${t('overview.hours', { n: h })} ${t('overview.minutes', { n: m })}`
  if (m > 0) return t('overview.minutes', { n: m })
  return t('overview.lessThanMinute')
}

function shortDate (d: string): string {

  const m = /^\d{4}-(\d{2})-(\d{2})/.exec(d)
  return m ? `${m[1]}-${m[2]}` : d
}

const growth = computed(() => overview.value?.users.growth ?? [])
const growthMax = computed(() => Math.max(1, ...growth.value.map(d => d.count ?? 0)))
const growthTotal = computed(() => growth.value.reduce((acc, d) => acc + (d.count ?? 0), 0))

function growthRatio (count: number | undefined): number {
  const c = count ?? 0
  if (c <= 0) return 0.02
  return Math.max(0.04, Math.min(1, c / growthMax.value))
}

function showLabel (index: number, total: number): boolean {
  if (total <= 3) return true
  if (index === 0 || index === total - 1) return true
  if (total <= 8) return index === Math.floor((total - 1) / 2)
  return index % 7 === 0
}

const attackDaily = computed(() => overview.value?.attacks.daily ?? [])
const attackMax = computed(() => {
  let m = 1
  for (const d of attackDaily.value) {
    m = Math.max(m, (d.blocked ?? 0) + (d.banned ?? 0) + (d.honeypot ?? 0), d.blocked ?? 0)
  }
  return m
})

function barRatio (v: number | undefined): number {
  const n = v ?? 0
  if (n <= 0) return 0
  return Math.max(0.03, Math.min(1, n / attackMax.value))
}

function attackTotal (d: { blocked?: number; banned?: number; honeypot?: number }): number {
  return (d.blocked ?? 0) + (d.banned ?? 0) + (d.honeypot ?? 0)
}

const server = computed(() => overview.value?.server ?? null)
const users = computed(() => overview.value?.users ?? null)
const attacks = computed(() => overview.value?.attacks ?? null)

const versionLabel = computed(() => {
  const s = server.value
  if (!s) return '—'
  if (s.appVersion) return `v${s.appVersion}`
  if (s.buildVersion) {
    const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})/.exec(s.buildVersion)
    return m ? `${m[1]} ${m[2]}` : s.buildVersion
  }
  return '—'
})

const buildLabel = computed(() => {
  const b = server.value?.buildVersion ?? ''
  if (!b) return '—'
  return b.length > 30 ? `${b.slice(0, 29)}…` : b
})

const serverRows = computed(() => {
  const s = server.value
  if (!s) return []
  return [
    { label: t('overview.server.uptime'), value: fmtUptime(overview.value?.uptimeSeconds) },
    { label: t('overview.server.version'), value: versionLabel.value },
    { label: t('overview.server.build'), value: buildLabel.value },
    { label: t('overview.server.cpu'), value: `${fmtPercent(s.cpuPercent)} · ${s.numCpu} CPU` },
    { label: t('overview.server.mem'), value: t('overview.server.memUsed', { used: fmtMb(s.sysMemUsedMb), total: fmtMb(s.sysMemTotalMb) }) },
    { label: t('overview.server.disk'), value: t('overview.server.diskUsed', { used: fmtMb((s.diskTotalMb ?? 0) - (s.diskFreeMb ?? 0)), total: fmtMb(s.diskTotalMb), free: fmtMb(s.diskFreeMb) }) },
    { label: t('overview.server.dataSize'), value: fmtMb(s.dataSizeMb) },
    { label: t('overview.server.dataFiles'), value: fmtNum(s.dataFiles) },
    { label: t('overview.server.onlineUsers'), value: fmtNum(s.onlineUsers) },
    { label: t('overview.server.goroutines'), value: fmtNum(s.goroutines) },
    { label: t('overview.server.heap'), value: `${fmtMb(s.heapMb)} · ${t('overview.server.alloc')} ${fmtMb(s.allocMb)}` },
    { label: t('overview.server.sys'), value: fmtMb(s.sysMb) },
    { label: t('overview.server.gc'), value: fmtNum(s.gcCount) },
    { label: t('overview.server.network'), value: `↓ ${fmtRate(s.rxBps)} · ↑ ${fmtRate(s.txBps)}` },
    { label: t('overview.server.netTotal'), value: `↓ ${fmtBytes(s.rxTotalBytes)} · ↑ ${fmtBytes(s.txTotalBytes)}` },
    { label: t('overview.server.goVersion'), value: s.goVersion || '—' },
    { label: t('overview.server.osArch'), value: s.osArch || '—' },
  ]
})

const cf = computed<CloudflareStats | null>(() => overview.value?.cloudflare ?? null)
const cfConfigured = computed(() => !!cf.value?.configured)
const cfDays = computed(() => cf.value?.days ?? [])
const cfHours = computed(() => cf.value?.hours ?? [])
const cfMax = computed(() => Math.max(1, ...cfDays.value.map(d => d.requests ?? 0)))

const history = computed<MetricPoint[]>(() => overview.value?.history ?? [])
const historyMinutes = computed(() => Math.max(1, Math.round(history.value.length * (overview.value?.historyIntervalSeconds ?? 6) / 60)))
const historyLabels = computed(() => history.value.map(p => shortClock(p.ts)))
const resourceSeries = computed<TrendSeries[]>(() => [
  { name: t('overview.charts.cpu'), color: 'rgb(var(--v-theme-primary))', values: history.value.map(p => p.cpu ?? 0) },
  { name: t('overview.charts.mem'), color: 'rgb(var(--v-theme-secondary))', values: history.value.map(p => p.mem ?? 0) },
])
const trafficSeries = computed<TrendSeries[]>(() => [
  { name: t('overview.charts.down'), color: 'rgb(var(--v-theme-success))', values: history.value.map(p => p.rxBps ?? 0) },
  { name: t('overview.charts.up'), color: 'rgb(var(--v-theme-info))', values: history.value.map(p => p.txBps ?? 0) },
])
const cfHourSeries = computed<TrendSeries[]>(() => cfHours.value.length
  ? [{ name: t('overview.cf.requests'), color: 'rgb(var(--v-theme-primary))', values: cfHours.value.map(h => h.requests ?? 0) }]
  : [])
const cfBytesSeries = computed<TrendSeries[]>(() => cfDays.value.length
  ? [{ name: t('overview.cf.bytes'), color: 'rgb(var(--v-theme-info))', values: cfDays.value.map(d => d.bytes ?? 0) }]
  : [])

function shortClock (unixSeconds: number): string {
  if (!Number.isFinite(unixSeconds) || unixSeconds <= 0) return ''
  const d = new Date(unixSeconds * 1000)
  const p = (n: number) => String(n).padStart(2, '0')
  return `${p(d.getHours())}:${p(d.getMinutes())}`
}

function cfBar (v: number | undefined): number {
  const n = Number(v ?? 0)
  if (n <= 0) return 2
  return Math.max(3, Math.min(100, (n / cfMax.value) * 100))
}

const recentAttacks = computed(() => overview.value?.recentAttacks ?? [])
const onlineUsers = computed(() => online.value?.users ?? [])

function clampPct (n: number | undefined | null): number {
  const v = Number(n ?? 0)
  if (!Number.isFinite(v)) return 0
  return Math.max(0, Math.min(100, v))
}

function pctRatio (n: number | undefined | null): number {
  return clampPct(n) / 100
}
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('overview.title') }}</h1>
      <div class="d-flex flex-wrap ga-2">
        <v-btn variant="text" @click="toggleAuto">
          <span class="d-none d-sm-inline">{{ t('overview.autoRefresh') }}</span>
          <span class="d-sm-none">{{ autoRefresh ? '15s' : 'OFF' }}</span>
        </v-btn>
        <v-btn variant="text" :loading="loading || refreshingCf" @click="refreshAll()">{{ t('common.refresh') }}</v-btn>
      </div>
    </div>

    <v-sheet v-if="!booted" color="transparent" class="d-flex flex-column align-center justify-center ga-3 py-12">
      <v-progress-circular indeterminate color="primary" size="34" width="3" />
      <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
    </v-sheet>

    <template v-else-if="overview && server && users && attacks">
      <div class="text-caption text-medium-emphasis mb-3">
        {{ t('overview.updatedAt', { time: formatTime(updatedAt) }) }}
      </div>

      <v-row dense class="mb-2">
        <v-col cols="6" md="4" lg="2">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.users') }}</div>
              <div class="text-h5 font-weight-medium">{{ fmtNum(users.total) }}</div>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.usersToday', { n: users.todayNew }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="6" md="4" lg="2">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.online') }}</div>
              <div class="text-h5 font-weight-medium">{{ fmtNum(users.online) }}</div>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.onlineSub') }}</div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="6" md="4" lg="2">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.blocked') }}</div>
              <div class="text-h5 font-weight-medium">{{ fmtNum(attacks.blockedTotal) }}</div>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.blockedToday', { n: attacks.blockedToday }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="6" md="4" lg="2">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.bans') }}</div>
              <div class="text-h5 font-weight-medium">{{ fmtNum(attacks.bansTotal) }}</div>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.bansSub', { n: attacks.activeBans }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="6" md="4" lg="2">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.honeypot') }}</div>
              <div class="text-h5 font-weight-medium">{{ fmtNum(attacks.honeypotTotal) }}</div>
              <div class="text-caption text-medium-emphasis">
                {{ t('overview.kpi.honeypotSub', { n: attacks.honeypotToday, state: attacks.honeypotOn ? t('overview.kpi.honeypotOn') : t('overview.kpi.honeypotOff') }) }}
              </div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="6" md="4" lg="2">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.cpu') }}</div>
              <div class="text-h5 font-weight-medium">{{ fmtPercent(server.cpuPercent) }}</div>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.cpuSub', { n: server.numCpu }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

      <v-row dense class="mb-2">
        <v-col cols="12" md="4">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="d-flex align-center justify-space-between mb-2">
                <span class="text-body-2 text-medium-emphasis">{{ t('overview.kpi.memory') }}</span>
                <span class="text-subtitle-1 font-weight-medium">{{ fmtPercent(server.sysMemPercent) }}</span>
              </div>
              <v-progress-linear :model-value="pctRatio(server.sysMemPercent) * 100" color="primary" height="6" rounded />
              <div class="text-caption text-medium-emphasis mt-2">{{ t('overview.kpi.memorySub', { used: fmtMb(server.sysMemUsedMb), total: fmtMb(server.sysMemTotalMb) }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="12" md="4">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="d-flex align-center justify-space-between mb-2">
                <span class="text-body-2 text-medium-emphasis">{{ t('overview.kpi.disk') }}</span>
                <span class="text-subtitle-1 font-weight-medium">{{ fmtPercent(server.diskUsedPercent) }}</span>
              </div>
              <v-progress-linear :model-value="pctRatio(server.diskUsedPercent) * 100" color="secondary" height="6" rounded />
              <div class="text-caption text-medium-emphasis mt-2">{{ t('overview.kpi.diskSub', { free: fmtMb(server.diskFreeMb), total: fmtMb(server.diskTotalMb) }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="12" md="4">
          <v-card variant="flat" class="h-100">
            <v-card-text>
              <div class="d-flex align-center justify-space-between mb-2">
                <span class="text-body-2 text-medium-emphasis">{{ t('overview.kpi.runtime') }}</span>
                <span class="text-subtitle-1 font-weight-medium">{{ versionLabel }}</span>
              </div>
              <div class="text-caption text-medium-emphasis">{{ t('overview.kpi.runtimeSub', { uptime: fmtUptime(overview.uptimeSeconds) }) }}</div>
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

      <v-row dense class="mb-2">
        <v-col cols="12" lg="6">
          <v-card variant="flat" class="h-100">
            <v-card-title class="d-flex flex-wrap align-center ga-2">
              <v-icon icon="mdi-chart-line" size="19" />
              <span class="text-subtitle-1 font-weight-medium">{{ t('overview.charts.resource') }}</span>
              <v-spacer />
              <span class="text-caption text-medium-emphasis">{{ t('overview.charts.recent', { n: historyMinutes }) }}</span>
            </v-card-title>
            <v-card-text>
              <div class="d-flex flex-wrap ga-3 mb-2">
                <span v-for="s in resourceSeries" :key="s.name" class="d-flex align-center ga-1 text-caption text-medium-emphasis">
                  <span class="wx-trend-legend" :style="{ background: s.color }" />{{ s.name }}
                </span>
              </div>
              <trend-chart
                :series="history.length ? resourceSeries : []"
                :labels="historyLabels"
                :max="100"
                :height="190"
                :format="v => fmtPercent(v)"
                :empty-text="t('overview.charts.empty')"
              />
            </v-card-text>
          </v-card>
        </v-col>
        <v-col cols="12" lg="6">
          <v-card variant="flat" class="h-100">
            <v-card-title class="d-flex flex-wrap align-center ga-2">
              <v-icon icon="mdi-chart-areaspline" size="19" />
              <span class="text-subtitle-1 font-weight-medium">{{ t('overview.charts.traffic') }}</span>
              <v-spacer />
              <span class="text-caption text-medium-emphasis">{{ t('overview.charts.recent', { n: historyMinutes }) }}</span>
            </v-card-title>
            <v-card-text>
              <div class="d-flex flex-wrap ga-3 mb-2">
                <span v-for="s in trafficSeries" :key="s.name" class="d-flex align-center ga-1 text-caption text-medium-emphasis">
                  <span class="wx-trend-legend" :style="{ background: s.color }" />{{ s.name }}
                </span>
              </div>
              <trend-chart
                :series="history.length ? trafficSeries : []"
                :labels="historyLabels"
                :height="190"
                :format="v => fmtRate(v)"
                :empty-text="t('overview.charts.empty')"
              />
              <div class="text-caption text-medium-emphasis mt-2">
                {{ t('overview.charts.totalTraffic', { down: fmtBytes(server.rxTotalBytes), up: fmtBytes(server.txTotalBytes) }) }}
              </div>
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

      <v-row dense class="mb-2">
        <v-col cols="12" lg="6">
          <v-card variant="flat" class="h-100">
            <v-card-title class="d-flex flex-wrap align-center ga-2">
              <span class="text-subtitle-1 font-weight-medium">{{ t('overview.growth.title') }}</span>
              <v-spacer />
              <span class="text-caption text-medium-emphasis">{{ t('overview.growth.total', { days: users.growthDays, n: growthTotal }) }}</span>
              <v-chip size="x-small" variant="tonal" color="primary">{{ t('overview.growth.today', { n: users.todayNew }) }}</v-chip>
            </v-card-title>
            <v-card-text>
              <v-empty-state v-if="growth.length === 0" class="py-8" icon="mdi-chart-bar" :title="t('overview.growth.empty')" />
              <div v-else class="d-flex align-end ga-1 pa-2" style="height: 200px">
                <div
                  v-for="(d, i) in growth"
                  :key="d.date"
                  class="flex-grow-1 d-flex flex-column align-center h-100"
                  :title="`${d.date}: ${d.count ?? 0}`"
                >
                  <span class="text-caption text-medium-emphasis">{{ d.count ?? 0 }}</span>
                  <div class="flex-grow-1 d-flex align-end w-100 px-1">
                    <div class="w-100 bg-primary rounded-t" :style="{ height: Math.max(2, growthRatio(d.count) * 100) + '%' }" />
                  </div>
                  <span class="text-caption text-medium-emphasis">{{ showLabel(i, growth.length) ? shortDate(d.date) : '' }}</span>
                </div>
              </div>
            </v-card-text>
          </v-card>
        </v-col>

        <v-col cols="12" lg="6">
          <v-card variant="flat" class="h-100">
            <v-card-title class="d-flex flex-wrap align-center ga-2">
              <span class="text-subtitle-1 font-weight-medium">{{ t('overview.attacks.title') }}</span>
              <v-spacer />
              <span class="text-caption text-medium-emphasis">{{ t('overview.attacks.totalBlocked', { n: attacks.blockedTotal }) }}</span>
              <v-chip size="x-small" variant="tonal" color="primary">{{ t('overview.attacks.todayBlocked', { n: attacks.blockedToday }) }}</v-chip>
            </v-card-title>
            <v-card-text>
              <div class="d-flex flex-wrap ga-2 mb-2">
                <v-chip size="small" variant="tonal" color="error">{{ t('overview.attacks.blocked') }}: {{ fmtNum(attacks.blockedTotal) }}</v-chip>
                <v-chip size="small" variant="tonal" color="warning">{{ t('overview.attacks.banned') }}: {{ fmtNum(attacks.bansTotal) }}</v-chip>
                <v-chip size="small" variant="tonal" color="secondary">{{ t('overview.attacks.honeypot') }}: {{ fmtNum(attacks.honeypotTotal) }}</v-chip>
              </div>
              <v-empty-state
                v-if="attackDaily.length === 0 || attackMax <= 1 && attacks.blockedTotal === 0 && attacks.honeypotTotal === 0 && attacks.bansTotal === 0"
                class="py-8"
                icon="mdi-shield-check-outline"
                :title="t('overview.attacks.empty')"
              />
              <div v-else class="d-flex align-end ga-1 pa-2" style="height: 200px">
                <div
                  v-for="(d, i) in attackDaily"
                  :key="d.date"
                  class="flex-grow-1 d-flex flex-column align-center h-100"
                  :title="`${d.date}: ${t('overview.attacks.blocked')} ${d.blocked ?? 0} · ${t('overview.attacks.banned')} ${d.banned ?? 0} · ${t('overview.attacks.honeypot')} ${d.honeypot ?? 0}`"
                >
                  <span class="text-caption text-medium-emphasis">{{ attackTotal(d) }}</span>
                  <div class="flex-grow-1 d-flex align-end justify-center ga-1 w-100 px-1">
                    <div class="bg-error rounded-t" :style="{ width: '22%', height: Math.max(2, barRatio(d.blocked) * 100) + '%' }" />
                    <div class="bg-warning rounded-t" :style="{ width: '22%', height: Math.max(2, barRatio(d.banned) * 100) + '%' }" />
                    <div class="bg-secondary rounded-t" :style="{ width: '22%', height: Math.max(2, barRatio(d.honeypot) * 100) + '%' }" />
                  </div>
                  <span class="text-caption text-medium-emphasis">{{ showLabel(i, attackDaily.length) ? shortDate(d.date) : '' }}</span>
                </div>
              </div>
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

      <v-card v-if="cfConfigured" variant="flat" class="mb-2">
        <v-card-title class="d-flex flex-wrap align-center ga-2">
          <v-icon icon="mdi-cloud-outline" size="20" />
          <span class="text-subtitle-1 font-weight-medium">{{ t('overview.cf.title') }}</span>
          <v-spacer />
          <v-chip v-if="cf?.ok" size="x-small" color="success" variant="tonal">{{ cf?.today?.date || t('common.dash') }}</v-chip>
          <v-chip v-else-if="cf?.pending" size="x-small" color="info" variant="tonal">{{ t('overview.cf.pending') }}</v-chip>
          <v-chip v-else size="x-small" color="error" variant="tonal">{{ t('overview.cf.unavailable') }}</v-chip>
          <span v-if="cf?.updatedAt" class="text-caption text-medium-emphasis">{{ t('overview.cf.updatedAt', { time: formatTime(cf.updatedAt) }) }}</span>
        </v-card-title>
        <v-card-text>
          <v-alert v-if="cf && !cf.ok && !cf.pending" class="mb-3" density="compact" type="warning" variant="tonal" :text="t('overview.cf.unavailable')" />
          <template v-if="cf?.ok">
            <v-row dense class="mb-2">
              <v-col cols="6" md="3">
                <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.todayRequests') }}</div>
                  <div class="text-h6 font-weight-medium">{{ fmtNum(cf.requests) }}</div>
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.yesterday', { n: fmtNum(cf.yesterday?.requests ?? 0) }) }}</div>
                </v-sheet>
              </v-col>
              <v-col cols="6" md="3">
                <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.todayBytes') }}</div>
                  <div class="text-h6 font-weight-medium">{{ fmtBytes(cf.bytes) }}</div>
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.yesterday', { n: fmtBytes(cf.yesterday?.bytes ?? 0) }) }}</div>
                </v-sheet>
              </v-col>
              <v-col cols="6" md="3">
                <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.cachedBytes') }}</div>
                  <div class="text-h6 font-weight-medium">{{ fmtBytes(cf.cachedBytes) }}</div>
                </v-sheet>
              </v-col>
              <v-col cols="6" md="3">
                <v-sheet color="surface-variant" rounded="lg" class="pa-3 h-100">
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.threats') }}</div>
                  <div class="text-h6 font-weight-medium">{{ fmtNum(cf.threats) }}</div>
                  <div class="text-caption text-medium-emphasis">{{ t('overview.cf.uniques') }}: {{ fmtNum(cf.uniques) }}</div>
                </v-sheet>
              </v-col>
            </v-row>
            <template v-if="cfHourSeries.length">
              <div class="text-caption text-medium-emphasis mb-1">{{ t('overview.cf.hours') }}</div>
              <trend-chart
                :series="cfHourSeries"
                :labels="cfHours.map(h => shortClock(h.ts))"
                :height="150"
                :format="v => fmtNum(v)"
                :empty-text="t('overview.cf.unavailable')"
              />
            </template>
            <template v-if="cfBytesSeries.length">
              <div class="text-caption text-medium-emphasis mb-1 mt-3">{{ t('overview.cf.bytes7d') }}</div>
              <trend-chart
                :series="cfBytesSeries"
                :labels="cfDays.map(d => shortDate(d.date))"
                :height="150"
                :format="v => fmtBytes(v)"
                :empty-text="t('overview.cf.unavailable')"
              />
            </template>
            <div class="text-caption text-medium-emphasis mb-1 mt-3">{{ t('overview.cf.sevenDays') }}</div>
            <div v-if="cfDays.length" class="d-flex align-end ga-1" style="height: 120px">
              <div
                v-for="d in cfDays"
                :key="d.date"
                class="flex-grow-1 d-flex flex-column align-center h-100"
                :title="`${d.date}: ${fmtNum(d.requests)} · ${fmtBytes(d.bytes)} · ${t('overview.cf.threats')} ${fmtNum(d.threats)}`"
              >
                <span class="text-caption text-medium-emphasis">{{ d.requests }}</span>
                <div class="flex-grow-1 d-flex align-end w-100 px-1">
                  <div class="w-100 bg-primary rounded-t" :style="{ height: cfBar(d.requests) + '%' }" />
                </div>
                <span class="text-caption text-medium-emphasis">{{ shortDate(d.date) }}</span>
              </div>
            </div>
          </template>
          <div v-else class="text-center py-6">
            <v-progress-circular v-if="cf?.pending" indeterminate color="primary" size="26" width="3" />
            <div v-else class="text-caption text-medium-emphasis">{{ t('overview.cf.unavailable') }}</div>
          </div>
        </v-card-text>
      </v-card>

      <v-row dense class="mb-2">
        <v-col cols="12" lg="6">
          <v-card variant="flat" class="h-100">
            <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('overview.server.title') }}</v-card-title>
            <v-card-text>
              <v-row dense>
                <v-col v-for="row in serverRows" :key="row.label" cols="12" sm="6">
                  <v-sheet color="surface-variant" rounded="lg" class="pa-3">
                    <div class="text-caption text-medium-emphasis">{{ row.label }}</div>
                    <div class="text-body-2 font-weight-medium">{{ row.value }}</div>
                  </v-sheet>
                </v-col>
              </v-row>
            </v-card-text>
          </v-card>
        </v-col>

        <v-col cols="12" lg="6">
          <v-card variant="flat" class="h-100">
            <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-medium">
              {{ t('overview.recent.title') }}
              <v-chip size="x-small" variant="tonal" color="primary">{{ recentAttacks.length }}</v-chip>
            </v-card-title>
            <v-card-text>
              <v-empty-state v-if="recentAttacks.length === 0" class="py-8" icon="mdi-shield-check-outline" :title="t('overview.recent.empty')" />
              <v-table v-else hover density="comfortable" class="text-body-2">
                <thead>
                  <tr>
                    <th>{{ t('overview.recent.col.time') }}</th>
                    <th>{{ t('overview.recent.col.kind') }}</th>
                    <th>{{ t('overview.recent.col.ip') }}</th>
                    <th>{{ t('overview.recent.col.detail') }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(ev, i) in recentAttacks" :key="`${ev.ts}-${i}`">
                    <td class="text-no-wrap">{{ formatTime(ev.ts) }}</td>
                    <td class="text-no-wrap">
                      <v-chip size="small" variant="tonal">{{ ev.kind === 'honeypot' ? t('overview.recent.honeypot') : t('overview.recent.firewall') }}</v-chip>
                    </td>
                    <td class="text-no-wrap">{{ ev.ip || t('common.dash') }}</td>
                    <td style="word-break: break-all">{{ ev.detail || t('common.dash') }}</td>
                  </tr>
                </tbody>
              </v-table>
            </v-card-text>
          </v-card>
        </v-col>
      </v-row>

      <v-card variant="flat">
        <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-medium">
          {{ t('overview.online.title') }}
          <v-chip size="x-small" variant="tonal" color="primary">{{ online?.count ?? users.online }}</v-chip>
        </v-card-title>
        <v-card-text>
          <v-empty-state v-if="onlineUsers.length === 0" class="py-8" icon="mdi-account-clock-outline" :title="t('overview.online.empty')" />
          <v-list v-else lines="two">
            <v-list-item v-for="u in onlineUsers" :key="u.userId">
              <template #prepend>
                <v-avatar color="primary" variant="tonal">
                  <span>{{ (u.nickname || u.userId).slice(0, 1).toUpperCase() }}</span>
                </v-avatar>
              </template>
              <v-list-item-title>{{ u.nickname || u.userId }}</v-list-item-title>
              <v-list-item-subtitle>{{ u.account || u.userId }}</v-list-item-subtitle>
              <template #append>
                <div class="text-right">
                  <div class="text-caption text-medium-emphasis">{{ t('overview.online.lastActive') }}</div>
                  <div class="text-caption">{{ formatTime(u.lastActive) }}</div>
                </div>
              </template>
            </v-list-item>
          </v-list>
        </v-card-text>
      </v-card>
    </template>
  </div>
</template>

<style scoped>
  .wx-trend-legend { display: inline-block; width: 10px; height: 10px; border-radius: 50%; }
</style>