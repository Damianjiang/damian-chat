<script setup lang="ts">

import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

import { getOnline, getOverview, type AdminOverview, type Online } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'
import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'

const loading = ref(false)
const booted = ref(false)
const overview = ref<AdminOverview | null>(null)
const online = ref<Online | null>(null)
const updatedAt = ref('')
const autoRefresh = ref(true)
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

const serverRows = computed(() => {
  const s = server.value
  if (!s) return []
  return [
    { label: t('overview.server.uptime'), value: fmtUptime(overview.value?.uptimeSeconds) },
    { label: t('overview.server.cpu'), value: `${fmtPercent(s.cpuPercent)} · ${s.numCpu} CPU` },
    { label: t('overview.server.mem'), value: t('overview.server.memUsed', { used: fmtMb(s.sysMemUsedMb), total: fmtMb(s.sysMemTotalMb) }) },
    { label: t('overview.server.disk'), value: t('overview.server.diskUsed', { used: fmtMb((s.diskTotalMb ?? 0) - (s.diskFreeMb ?? 0)), total: fmtMb(s.diskTotalMb), free: fmtMb(s.diskFreeMb) }) },
    { label: t('overview.server.dataSize'), value: fmtMb(s.dataSizeMb) },
    { label: t('overview.server.dataFiles'), value: fmtNum(s.dataFiles) },
    { label: t('overview.server.onlineUsers'), value: fmtNum(s.onlineUsers) },
  ]
})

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
  <div class="page">
    <PageHeader :title="t('overview.title')">
      <template #actions>
        <v-btn
          variant="text"
          @click="toggleAuto"
        >
          <span class="d-none d-sm-inline">{{ t('overview.autoRefresh') }}</span>
          <span class="d-sm-none">{{ autoRefresh ? '15s' : 'OFF' }}</span>
        </v-btn>
        <v-btn
          variant="text"
          :loading="loading"
          @click="load()"
        >
          {{ t('common.refresh') }}
        </v-btn>
      </template>
    </PageHeader>

    <div v-if="!booted" class="boot-block">
      <v-progress-circular indeterminate color="primary" size="34" width="3" />
      <span>{{ t('common.loading') }}</span>
    </div>

    <template v-else-if="overview && server && users && attacks">
      <div class="overview-updated">
        {{ t('overview.updatedAt', { time: formatTime(updatedAt) }) }}
      </div>

      <div class="kpi-panel">
        <div class="kpi-card">
          <div class="kpi-label">{{ t('overview.kpi.users') }}</div>
          <div class="kpi-value">{{ fmtNum(users.total) }}</div>
          <div class="kpi-sub">{{ t('overview.kpi.usersToday', { n: users.todayNew }) }}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">{{ t('overview.kpi.online') }}</div>
          <div class="kpi-value">{{ fmtNum(users.online) }}</div>
          <div class="kpi-sub">{{ t('overview.kpi.onlineSub') }}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">{{ t('overview.kpi.blocked') }}</div>
          <div class="kpi-value">{{ fmtNum(attacks.blockedTotal) }}</div>
          <div class="kpi-sub">{{ t('overview.kpi.blockedToday', { n: attacks.blockedToday }) }}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">{{ t('overview.kpi.bans') }}</div>
          <div class="kpi-value">{{ fmtNum(attacks.bansTotal) }}</div>
          <div class="kpi-sub">{{ t('overview.kpi.bansSub', { n: attacks.activeBans }) }}</div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">{{ t('overview.kpi.honeypot') }}</div>
          <div class="kpi-value">{{ fmtNum(attacks.honeypotTotal) }}</div>
          <div class="kpi-sub">
            {{ t('overview.kpi.honeypotSub', { n: attacks.honeypotToday, state: attacks.honeypotOn ? t('overview.kpi.honeypotOn') : t('overview.kpi.honeypotOff') }) }}
          </div>
        </div>
        <div class="kpi-card">
          <div class="kpi-label">{{ t('overview.kpi.cpu') }}</div>
          <div class="kpi-value">{{ fmtPercent(server.cpuPercent) }}</div>
          <div class="kpi-sub">{{ t('overview.kpi.cpuSub', { n: server.numCpu }) }}</div>
        </div>
      </div>

      <div class="res-grid">
        <div class="res-card">
          <div class="res-head">
            <span class="res-label">{{ t('overview.kpi.memory') }}</span>
            <span class="res-value">{{ fmtPercent(server.sysMemPercent) }}</span>
          </div>
          <div class="res-meter"><div class="res-meter__fill res-meter__fill--primary" :style="{ transform: `scaleX(${pctRatio(server.sysMemPercent)})` }" /></div>
          <div class="res-sub">{{ t('overview.kpi.memorySub', { used: fmtMb(server.sysMemUsedMb), total: fmtMb(server.sysMemTotalMb) }) }}</div>
        </div>
        <div class="res-card">
          <div class="res-head">
            <span class="res-label">{{ t('overview.kpi.disk') }}</span>
            <span class="res-value">{{ fmtPercent(server.diskUsedPercent) }}</span>
          </div>
          <div class="res-meter"><div class="res-meter__fill res-meter__fill--muted" :style="{ transform: `scaleX(${pctRatio(server.diskUsedPercent)})` }" /></div>
          <div class="res-sub">{{ t('overview.kpi.diskSub', { free: fmtMb(server.diskFreeMb), total: fmtMb(server.diskTotalMb) }) }}</div>
        </div>
        <div class="res-card">
          <div class="res-head">
            <span class="res-label">{{ t('overview.kpi.runtime') }}</span>
            <span class="res-value res-value--sm">{{ server.numCpu }} CPU</span>
          </div>
          <div class="res-sub mt-2">{{ t('overview.kpi.runtimeSub', { uptime: fmtUptime(overview.uptimeSeconds) }) }}</div>
        </div>
      </div>

      <div class="chart-grid">
        <v-card class="surface-card">
          <div class="card-head">
            <h3 class="card-head__title">{{ t('overview.growth.title') }}</h3>
            <div class="chart-summary">
              <span class="chart-summary__main">{{ t('overview.growth.total', { days: users.growthDays, n: growthTotal }) }}</span>
              <span class="chart-summary__sub">{{ t('overview.growth.today', { n: users.todayNew }) }}</span>
            </div>
          </div>
          <div class="card-body">
            <EmptyState v-if="growth.length === 0" icon="mdi-chart-bar" :title="t('overview.growth.empty')" />
            <div v-else class="chart">
              <div class="chart-bars">
                <div
                  v-for="(d, i) in growth"
                  :key="d.date"
                  class="chart-col"
                  :title="`${d.date}: ${d.count ?? 0}`"
                >
                  <div class="chart-col__num" :class="{ 'chart-col__num--zero': !(d.count ?? 0) }">
                    {{ d.count ?? 0 }}
                  </div>
                  <div class="chart-col__track">
                    <div class="chart-col__bar chart-col__bar--primary" :style="{ transform: `scaleY(${growthRatio(d.count)})`, animationDelay: `${Math.min(i, 14) * 18}ms` }" />
                  </div>
                  <div class="chart-col__label">
                    {{ showLabel(i, growth.length) ? shortDate(d.date) : '' }}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </v-card>

        <v-card class="surface-card">
          <div class="card-head">
            <h3 class="card-head__title">{{ t('overview.attacks.title') }}</h3>
            <div class="chart-summary">
              <span class="chart-summary__main">{{ t('overview.attacks.totalBlocked', { n: attacks.blockedTotal }) }}</span>
              <span class="chart-summary__sub">{{ t('overview.attacks.todayBlocked', { n: attacks.blockedToday }) }}</span>
            </div>
          </div>
          <div class="card-body">
            <div class="chart-legend">
              <span class="legend-item"><i class="legend-dot legend-dot--error" />{{ t('overview.attacks.blocked') }}: {{ fmtNum(attacks.blockedTotal) }}</span>
              <span class="legend-item"><i class="legend-dot legend-dot--warning" />{{ t('overview.attacks.banned') }}: {{ fmtNum(attacks.bansTotal) }}</span>
              <span class="legend-item"><i class="legend-dot legend-dot--secondary" />{{ t('overview.attacks.honeypot') }}: {{ fmtNum(attacks.honeypotTotal) }}</span>
            </div>
            <EmptyState v-if="attackDaily.length === 0 || attackMax <= 1 && attacks.blockedTotal === 0 && attacks.honeypotTotal === 0 && attacks.bansTotal === 0" icon="mdi-shield-check-outline" :title="t('overview.attacks.empty')" />
            <div v-else class="chart">
              <div class="chart-bars">
                <div
                  v-for="(d, i) in attackDaily"
                  :key="d.date"
                  class="chart-col"
                  :title="`${d.date}: ${t('overview.attacks.blocked')} ${d.blocked ?? 0} · ${t('overview.attacks.banned')} ${d.banned ?? 0} · ${t('overview.attacks.honeypot')} ${d.honeypot ?? 0}`"
                >
                  <div class="chart-col__num" :class="{ 'chart-col__num--zero': attackTotal(d) === 0 }">
                    {{ attackTotal(d) }}
                  </div>
                  <div class="chart-col__track chart-col__track--grouped">
                    <div class="chart-col__group">
                      <div class="chart-col__bar chart-col__bar--error" :style="{ transform: `scaleY(${barRatio(d.blocked)})`, animationDelay: `${Math.min(i, 14) * 18}ms` }" />
                      <div class="chart-col__bar chart-col__bar--warning" :style="{ transform: `scaleY(${barRatio(d.banned)})`, animationDelay: `${Math.min(i, 14) * 18}ms` }" />
                      <div class="chart-col__bar chart-col__bar--secondary" :style="{ transform: `scaleY(${barRatio(d.honeypot)})`, animationDelay: `${Math.min(i, 14) * 18}ms` }" />
                    </div>
                  </div>
                  <div class="chart-col__label">
                    {{ showLabel(i, attackDaily.length) ? shortDate(d.date) : '' }}
                  </div>
                </div>
              </div>
            </div>
          </div>
        </v-card>
      </div>

      <div class="split-grid">
        <v-card class="surface-card">
          <div class="card-head">
            <h3 class="card-head__title">{{ t('overview.server.title') }}</h3>
          </div>
          <div class="card-body">
            <div class="server-grid">
              <div v-for="row in serverRows" :key="row.label" class="server-item">
                <div class="server-item__label">{{ row.label }}</div>
                <div class="server-item__value">{{ row.value }}</div>
              </div>
            </div>
          </div>
        </v-card>

        <v-card class="surface-card">
          <div class="card-head">
            <h3 class="card-head__title">
              {{ t('overview.recent.title') }}
              <span class="count-badge">{{ recentAttacks.length }}</span>
            </h3>
          </div>
          <div class="card-body">
            <EmptyState v-if="recentAttacks.length === 0" icon="mdi-shield-check-outline" :title="t('overview.recent.empty')" />
            <div v-else class="table-wrap">
              <table class="admin-table admin-table--wide">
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
                    <td class="cell-nowrap mono" :data-label="t('overview.recent.col.time')">{{ formatTime(ev.ts) }}</td>
                    <td class="cell-nowrap" :data-label="t('overview.recent.col.kind')">
                      <span class="pill">
                        {{ ev.kind === 'honeypot' ? t('overview.recent.honeypot') : t('overview.recent.firewall') }}
                      </span>
                    </td>
                    <td class="cell-nowrap mono" :data-label="t('overview.recent.col.ip')">{{ ev.ip || t('common.dash') }}</td>
                    <td class="cell-wrap break-all" :data-label="t('overview.recent.col.detail')">{{ ev.detail || t('common.dash') }}</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </div>
        </v-card>
      </div>

      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">
            {{ t('overview.online.title') }}
            <span class="count-badge">{{ online?.count ?? users.online }}</span>
          </h3>
        </div>
        <div class="card-body">
          <EmptyState v-if="onlineUsers.length === 0" icon="mdi-account-clock-outline" :title="t('overview.online.empty')" />
          <div v-else class="online-list">
            <div v-for="u in onlineUsers" :key="u.userId" class="online-item">
              <span class="online-avatar">{{ (u.nickname || u.userId).slice(0, 1).toUpperCase() }}</span>
              <div class="online-meta">
                <div class="online-name">{{ u.nickname || u.userId }}</div>
                <div class="online-id mono">{{ u.userId }}</div>
              </div>
              <div class="online-time">
                <span class="online-time__label">{{ t('overview.online.lastActive') }}</span>
                <span class="mono">{{ formatTime(u.lastActive) }}</span>
              </div>
            </div>
          </div>
        </div>
      </v-card>
    </template>
  </div>
</template>

<style scoped>
@keyframes overview-rise {
  from { opacity: 0; transform: translateY(8px); }
}

@keyframes overview-bar-grow {
  from { transform: scaleY(0); }
}

@keyframes overview-meter-grow {
  from { transform: scaleX(0); }
}

.overview-updated {
  margin-top: -10px;
  font-size: 0.74rem;
  color: rgb(var(--v-theme-on-surface-variant));
  animation: overview-rise 300ms var(--admin-ease) both;
}

.kpi-panel {
  display: grid;
  grid-template-columns: repeat(6, minmax(0, 1fr));
  gap: 1px;
  background: rgb(var(--v-theme-border));
  border: 1px solid rgb(var(--v-theme-border));
  border-radius: 8px;
  overflow: hidden;
  animation: overview-rise 360ms var(--admin-ease) 40ms both;
}

.kpi-card {
  padding: 14px 16px;
  background: rgb(var(--v-theme-surface));
  min-width: 0;
  transition: background-color 180ms ease;
}

@media (hover: hover) and (pointer: fine) {
  .kpi-card:hover {
    background: rgb(var(--v-theme-surface-light));
  }
}

.kpi-label {
  margin-bottom: 4px;
  font-size: 0.75rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.kpi-value {
  font-size: 1.4rem;
  font-weight: 600;
  line-height: 1.25;
  letter-spacing: -0.01em;
  font-variant-numeric: tabular-nums;
}

.kpi-sub {
  margin-top: 2px;
  font-size: 0.72rem;
  line-height: 1.45;
  color: rgb(var(--v-theme-on-surface-variant));
  word-break: break-word;
}

.res-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border: 1px solid rgb(var(--v-theme-border));
  border-radius: 8px;
  background: rgb(var(--v-theme-surface));
  overflow: hidden;
  animation: overview-rise 360ms var(--admin-ease) 90ms both;
}

.res-card {
  padding: 14px 16px;
  border-left: 1px solid rgb(var(--v-theme-border));
  min-width: 0;
}

.res-card:first-child {
  border-left: 0;
}

.res-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}

.res-label {
  font-size: 0.75rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.res-value {
  font-size: 1rem;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.res-value--sm {
  font-size: 0.78rem;
  font-weight: 500;
}

.res-meter {
  height: 4px;
  margin: 8px 0 6px;
  border-radius: 2px;
  background: rgba(var(--v-theme-on-surface), 0.08);
  overflow: hidden;
}

.res-meter__fill {
  width: 100%;
  height: 100%;
  border-radius: 2px;
  transform-origin: left center;
  transition: transform 420ms var(--admin-ease);
  animation: overview-meter-grow 480ms var(--admin-ease) backwards;
}

.res-meter__fill--primary { background: rgb(var(--v-theme-primary)); }
.res-meter__fill--muted { background: rgb(var(--v-theme-on-surface-variant)); }

.res-sub {
  font-size: 0.72rem;
  line-height: 1.5;
  color: rgb(var(--v-theme-on-surface-variant));
  font-variant-numeric: tabular-nums;
}

.chart-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 360px), 1fr));
  gap: 16px;
  animation: overview-rise 380ms var(--admin-ease) 130ms both;
}

.chart-summary {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  margin-left: auto;
  text-align: right;
}

.chart-summary__main {
  font-size: 0.82rem;
  font-weight: 600;
}

.chart-summary__sub {
  font-size: 0.72rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.chart {
  width: 100%;
}

.chart-bars {
  display: flex;
  align-items: stretch;
  gap: 2px;
  min-width: 0;
  height: 190px;
}

.chart-col {
  flex: 1 1 0;
  min-width: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

.chart-col__num {
  font-size: 0.64rem;
  line-height: 1;
  font-variant-numeric: tabular-nums;
  color: rgb(var(--v-theme-on-surface-variant));
}

.chart-col__num--zero {
  opacity: 0.35;
}

.chart-col__track {
  position: relative;
  flex: 1 1 auto;
  width: 100%;
  border-bottom: 1px solid rgba(var(--v-theme-border), 0.85);
}

.chart-col__bar {
  position: absolute;
  top: 0;
  bottom: 0;
  left: 0;
  right: 0;
  width: 100%;
  max-width: 26px;
  margin-inline: auto;
  border-radius: 3px 3px 0 0;
  transform-origin: center bottom;
  transition: transform 420ms var(--admin-ease);
  animation: overview-bar-grow 520ms var(--admin-ease) backwards;
}

.chart-col__group {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: flex-end;
  justify-content: center;
  gap: 1px;
}

.chart-col__track--grouped .chart-col__bar {
  position: static;
  flex: 0 0 33%;
  width: 33%;
  max-width: 8px;
  height: 100%;
  margin: 0;
}

.chart-col__bar--primary { background: rgba(var(--v-theme-primary), 0.82); }
.chart-col__bar--error { background: rgb(var(--v-theme-error)); }
.chart-col__bar--warning { background: rgb(var(--v-theme-warning)); }
.chart-col__bar--secondary { background: rgb(var(--v-theme-secondary)); }

.chart-col__label {
  height: 14px;
  font-size: 0.62rem;
  line-height: 1;
  white-space: nowrap;
  font-variant-numeric: tabular-nums;
  color: rgb(var(--v-theme-on-surface-variant));
}

.chart-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 14px;
  margin-bottom: 12px;
  font-size: 0.74rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.legend-dot {
  width: 8px;
  height: 8px;
  border-radius: 2px;
  display: inline-block;
}

.legend-dot--error { background: rgb(var(--v-theme-error)); }
.legend-dot--warning { background: rgb(var(--v-theme-warning)); }
.legend-dot--secondary { background: rgb(var(--v-theme-secondary)); }

.split-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.25fr);
  gap: 16px;
  align-items: start;
  animation: overview-rise 380ms var(--admin-ease) 170ms both;
}

.page > .surface-card {
  animation: overview-rise 380ms var(--admin-ease) 210ms both;
}

.server-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 20px;
}

.server-item {
  padding: 8px 0;
  border-bottom: 1px solid rgba(var(--v-theme-border), 0.6);
  min-width: 0;
}

.server-item:nth-last-child(-n+2) {
  border-bottom: 0;
}

.server-item__label {
  margin-bottom: 2px;
  font-size: 0.72rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.server-item__value {
  font-size: 0.84rem;
  font-weight: 500;
  line-height: 1.4;
  word-break: break-word;
  font-variant-numeric: tabular-nums;
}

.online-list {
  display: flex;
  flex-direction: column;
}

.online-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 10px 0;
  border-bottom: 1px solid rgba(var(--v-theme-border), 0.6);
  min-width: 0;
}

.online-item:first-child {
  padding-top: 2px;
}

.online-item:last-child {
  padding-bottom: 0;
  border-bottom: 0;
}

.online-avatar {
  flex: none;
  width: 28px;
  height: 28px;
  border-radius: 50%;
  display: grid;
  place-items: center;
  font-size: 0.74rem;
  font-weight: 600;
  color: rgb(var(--v-theme-on-surface-variant));
  background: rgb(var(--v-theme-surface-variant));
}

.online-meta {
  flex: 1 1 auto;
  min-width: 0;
}

.online-name {
  font-size: 0.86rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.online-id {
  font-size: 0.7rem;
  color: rgb(var(--v-theme-on-surface-variant));
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.online-time {
  flex: none;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 1px;
  font-size: 0.7rem;
  color: rgb(var(--v-theme-on-surface-variant));
}

.online-time__label {
  opacity: 0.75;
}

@media (max-width: 1180px) {
  .kpi-panel {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 960px) {
  .split-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}

@media (max-width: 768px) {
  .res-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .res-card {
    border-left: 0;
    border-top: 1px solid rgb(var(--v-theme-border));
  }

  .res-card:first-child {
    border-top: 0;
  }
}

@media (max-width: 600px) {
  .kpi-panel {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .kpi-card {
    padding: 12px;
  }

  .kpi-label {
    font-size: 0.72rem;
    line-height: 1.3;
  }

  .kpi-value {
    font-size: 1.2rem;
  }

  .kpi-sub {
    font-size: 0.68rem;
  }

  .chart-grid,
  .split-grid {
    gap: 12px;
  }

  .chart-bars {
    height: 150px;
  }

  .chart-col__num {
    display: none;
  }

  .chart-col__label {
    font-size: 0.56rem;
  }

  .server-grid {
    column-gap: 14px;
  }

  .online-item {
    flex-wrap: wrap;
  }

  .online-meta {
    flex: 1 1 120px;
  }

  .online-time {
    flex: 1 1 100%;
    flex-direction: row;
    align-items: center;
    justify-content: space-between;
    padding-left: 38px;
  }
}
</style>
