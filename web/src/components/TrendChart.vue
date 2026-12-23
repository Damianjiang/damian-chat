<script setup lang="ts">
  import { computed, onBeforeUnmount, ref } from 'vue'

  export interface TrendSeries {
    name: string
    color: string
    values: number[]
  }

  const props = withDefaults(defineProps<{
    series: TrendSeries[]
    labels?: string[]
    height?: number
    max?: number
    format?: (v: number) => string
    emptyText?: string
  }>(), {
    labels: () => [],
    height: 160,
    max: 0,
    format: (v: number) => String(Math.round(v * 10) / 10),
    emptyText: '',
  })

  const W = 600
  const H = computed(() => Math.max(80, props.height))
  const PAD_X = 8
  const PAD_TOP = 10
  const PAD_BOTTOM = 18

  const pointCount = computed(() => {
    let n = 0
    for (const s of props.series) n = Math.max(n, s.values.length)
    return n
  })

  // 低性能设备/长序列降采样，避免渲染上千个坐标点。
  const step = computed(() => Math.max(1, Math.ceil(pointCount.value / 240)))

  const sampledLabels = computed(() => {
    if (!props.labels.length) return []
    const out: string[] = []
    for (let i = 0; i < props.labels.length; i += step.value) out.push(props.labels[i] ?? '')
    return out
  })

  const maxValue = computed(() => {
    if (props.max > 0) return props.max
    let m = 0
    for (const s of props.series) {
      for (let i = 0; i < s.values.length; i += step.value) {
        const v = Number(s.values[i])
        if (Number.isFinite(v) && v > m) m = v
      }
    }
    return m > 0 ? m * 1.15 : 1
  })

  function xAt (i: number, n: number): number {
    if (n <= 1) return PAD_X + (W - 2 * PAD_X) / 2
    return PAD_X + (i / (n - 1)) * (W - 2 * PAD_X)
  }

  function yAt (v: number): number {
    const val = Number.isFinite(v) ? Math.max(0, v) : 0
    const top = PAD_TOP
    const bottom = H.value - PAD_BOTTOM
    return bottom - (val / maxValue.value) * (bottom - top)
  }

  const paths = computed(() => props.series.map(s => {
    const vals: number[] = []
    for (let i = 0; i < s.values.length; i += step.value) vals.push(Number(s.values[i]) || 0)
    const n = vals.length
    if (n === 0) return { color: s.color, name: s.name, d: '', area: '', dots: [] as { x: number; y: number; label: string }[] }
    const pts = vals.map((v, i) => ({ x: xAt(i, n), y: yAt(v) }))
    const d = pts.map((p, i) => `${i === 0 ? 'M' : 'L'}${p.x.toFixed(1)},${p.y.toFixed(1)}`).join(' ')
    const area = n > 1
      ? `${d} L${pts[n - 1]!.x.toFixed(1)},${(H.value - PAD_BOTTOM).toFixed(1)} L${pts[0]!.x.toFixed(1)},${(H.value - PAD_BOTTOM).toFixed(1)} Z`
      : ''
    const dots = n <= 60
      ? pts.map((p, i) => ({
          x: p.x, y: p.y,
          label: `${s.name} ${props.labels[i * step.value] ?? ''}: ${props.format(vals[i] ?? 0)}`,
        }))
      : []
    return { color: s.color, name: s.name, d, area, dots }
  }))

  const gridY = computed(() => [0.25, 0.5, 0.75].map(r => {
    const bottom = H.value - PAD_BOTTOM
    return bottom - r * (bottom - PAD_TOP)
  }))

  const ticks = computed(() => [
    { r: 1, label: props.format(maxValue.value), top: PAD_TOP },
    ...[0.75, 0.5, 0.25, 0].map(r => ({
      r,
      label: props.format(maxValue.value * r),
      top: H.value - PAD_BOTTOM - r * (H.value - PAD_BOTTOM - PAD_TOP),
    })),
  ])

  const hasData = computed(() => props.series.some(s => s.values.length > 0))

  const tip = ref<{ label: string; left: number; top: number } | null>(null)
  let tipTimer: ReturnType<typeof setTimeout> | undefined

  function onChartClick (e: MouseEvent): void {
    const svg = e.currentTarget as SVGSVGElement
    const rect = svg.getBoundingClientRect()
    if (!rect.width || !hasData.value) return
    const vx = ((e.clientX - rect.left) / rect.width) * W
    const n = Math.max(0, ...props.series.map(s => Math.ceil(s.values.length / step.value)))
    if (n <= 0) return
    const ratio = Math.max(0, Math.min(1, (vx - PAD_X) / (W - 2 * PAD_X)))
    const idx = Math.round(ratio * (n - 1))
    const src = idx * step.value
    const parts = props.series.map(s => `${s.name} ${props.format(Number(s.values[src] ?? 0))}`)
    const time = props.labels[src] ?? ''
    const ys = props.series.map(s => yAt(Number(s.values[src] ?? 0)))
    tip.value = {
      label: `${time ? time + ' · ' : ''}${parts.join(' · ')}`,
      left: (xAt(idx, n) / W) * 100,
      top: Math.max(0, Math.min(...ys) - 10),
    }
    if (tipTimer) clearTimeout(tipTimer)
    tipTimer = setTimeout(() => { tip.value = null }, 4000)
  }

  onBeforeUnmount(() => { if (tipTimer) clearTimeout(tipTimer) })
</script>

<template>
  <div class="wx-trend-chart" :style="{ height: H + 'px' }">
    <div v-if="hasData" class="wx-trend-ticks" aria-hidden="true">
      <span v-for="(tk, i) in ticks" :key="i" :style="{ top: tk.top + 'px' }">{{ tk.label }}</span>
    </div>
    <svg
      v-if="hasData"
      class="wx-trend-chart-svg"
      :viewBox="`0 0 ${W} ${H}`"
      preserveAspectRatio="none"
      role="img"
      :aria-label="series.map(s => s.name).join(' / ')"
      @click="onChartClick"
    >
      <line
        v-for="(y, i) in gridY"
        :key="`g${i}`"
        :x1="PAD_X" :x2="W - PAD_X" :y1="y" :y2="y"
        class="wx-trend-grid"
        vector-effect="non-scaling-stroke"
      />
      <template v-for="(p, pi) in paths" :key="pi">
        <path v-if="p.area" :d="p.area" :fill="p.color" class="wx-trend-area" />
        <path :d="p.d" :stroke="p.color" class="wx-trend-line" vector-effect="non-scaling-stroke" />
        <circle v-for="(dot, di) in p.dots" :key="di" :cx="dot.x" :cy="dot.y" r="3" :fill="p.color" class="wx-trend-dot">
          <title>{{ dot.label }}</title>
        </circle>
      </template>
    </svg>
    <div v-else class="wx-trend-empty text-caption text-medium-emphasis">{{ emptyText }}</div>
    <div
      v-if="tip"
      class="wx-trend-tip text-caption"
      :style="{ left: tip.left + '%', top: tip.top + 'px' }"
      role="status"
      @click="tip = null"
    >{{ tip.label }}</div>
    <div v-if="sampledLabels.length > 1" class="wx-trend-labels text-caption text-medium-emphasis">
      <span v-for="(l, i) in [sampledLabels[0], sampledLabels[Math.floor(sampledLabels.length / 2)], sampledLabels[sampledLabels.length - 1]]" :key="i">{{ l }}</span>
    </div>
  </div>
</template>

<style scoped>
  .wx-trend-chart { position: relative; width: 100%; }
  .wx-trend-chart-svg { display: block; width: 100%; height: calc(100% - 14px); overflow: visible; }
  .wx-trend-grid { stroke: currentColor; stroke-width: 1; stroke-dasharray: 4 4; opacity: .14; }
  .wx-trend-line { fill: none; stroke-width: 2; stroke-linejoin: round; stroke-linecap: round; }
  .wx-trend-area { opacity: .1; }
  .wx-trend-dot { opacity: .85; }
  .wx-trend-empty { display: flex; align-items: center; justify-content: center; height: calc(100% - 14px); }
  .wx-trend-labels { display: flex; justify-content: space-between; height: 14px; line-height: 14px; }
  .wx-trend-ticks { position: absolute; inset: 0; pointer-events: none; z-index: 1; }
  .wx-trend-ticks span {
    position: absolute; left: 2px; transform: translateY(-50%);
    font-size: 10px; line-height: 1; opacity: .65; white-space: nowrap;
    background: rgba(var(--v-theme-surface), .72); border-radius: 3px; padding: 1px 3px;
  }
  .wx-trend-tip {
    position: absolute; z-index: 2; transform: translate(-50%, -100%);
    max-width: 90%; padding: 5px 9px; border-radius: 6px;
    background: rgba(var(--v-theme-surface), .96); box-shadow: 0 2px 10px rgba(0,0,0,.18);
    white-space: normal; word-break: break-word; cursor: pointer; pointer-events: auto;
  }
</style>
