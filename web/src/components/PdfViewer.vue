<template>
  <div class="wx-pdf">
    <div ref="scrollEl" class="wx-pdf-scroll" @wheel="onWheel">
      <div v-if="loading" class="wx-pdf-center">
        <v-progress-circular color="white" indeterminate size="32" />
        <span class="wx-pdf-tip">{{ t('viewer.pdf.loading') }}</span>
      </div>
      <div v-else-if="errorMsg" class="wx-pdf-center">
        <v-icon color="grey-lighten-1" icon="mdi-file-pdf-box" size="52" />
        <span class="wx-pdf-tip">{{ errorMsg }}</span>
        <v-btn color="white" size="small" variant="outlined" @click="load">{{ t('common.retry') }}</v-btn>
      </div>
      <div v-else class="wx-pdf-page">
        <canvas ref="canvasEl" class="wx-pdf-canvas" />
      </div>
    </div>

    <div v-if="!loading && !errorMsg" class="wx-pdf-toolbar">
      <div class="wx-tool-group">
        <v-btn
          color="white"
          :disabled="pageNum <= 1"
          icon="mdi-chevron-left"
          size="small"
          variant="text"
          :title="t('viewer.prevPage')"
          @click="goPage(pageNum - 1)"
        />
        <input
          v-model="pageInput"
          aria-label="page"
          class="wx-page-input"
          inputmode="numeric"
          @blur="commitPage"
          @focus="onPageFocus"
          @keydown.enter="onPageEnter"
        >
        <span class="wx-page-total">/ {{ totalPages }}</span>
        <v-btn
          color="white"
          :disabled="pageNum >= totalPages"
          icon="mdi-chevron-right"
          size="small"
          variant="text"
          :title="t('viewer.nextPage')"
          @click="goPage(pageNum + 1)"
        />
      </div>

      <div class="wx-tool-group">
        <v-btn
          color="white"
          icon="mdi-magnify-minus-outline"
          size="small"
          variant="text"
          :title="t('viewer.zoomOut')"
          @click="changeZoom(zoom / 1.2)"
        />
        <button class="wx-zoom-label" type="button" :title="t('viewer.resetZoom')" @click="resetZoom">{{ zoomPercent }}%</button>
        <v-btn
          color="white"
          icon="mdi-magnify-plus-outline"
          size="small"
          variant="text"
          :title="t('viewer.zoomIn')"
          @click="changeZoom(zoom * 1.2)"
        />
      </div>

      <div class="wx-tool-group">
        <v-btn
          color="white"
          icon="mdi-rotate-left"
          size="small"
          variant="text"
          :title="t('viewer.rotateLeft')"
          @click="rotateBy(-90)"
        />
        <v-btn
          color="white"
          icon="mdi-rotate-right"
          size="small"
          variant="text"
          :title="t('viewer.rotateRight')"
          @click="rotateBy(90)"
        />
        <v-btn
          color="white"
          icon="mdi-fit-to-page-outline"
          size="small"
          variant="text"
          :title="t('viewer.reset')"
          @click="resetView"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
  import { t } from '@/lib/i18n'

  const props = defineProps<{ src: string }>()

  const scrollEl = ref<HTMLElement | null>(null)
  const canvasEl = ref<HTMLCanvasElement | null>(null)
  const loading = ref(true)
  const errorMsg = ref('')
  const pageNum = ref(1)
  const pageInput = ref('1')
  const totalPages = ref(0)
  const zoom = ref(1)
  const rotation = ref(0)
  const zoomPercent = computed(() => Math.round(zoom.value * 100))

  type PdfModule = typeof import('pdfjs-dist/legacy/build/pdf.mjs')
  let pdfjsLib: PdfModule | null = null
  let pdfDoc: any = null
  let loadingTask: any = null
  let renderTask: any = null
  let loadSeq = 0
  let renderSeq = 0
  let disposed = false
  let resizeObserver: ResizeObserver | null = null
  let resizeTimer: number | null = null

  async function ensurePdfjs (): Promise<PdfModule> {
    if (pdfjsLib) return pdfjsLib
    const [lib, workerMod] = await Promise.all([
      import('pdfjs-dist/legacy/build/pdf.mjs'),
      import('pdfjs-dist/legacy/build/pdf.worker.min.mjs?url'),
    ])
    lib.GlobalWorkerOptions.workerSrc = workerMod.default
    pdfjsLib = lib
    return lib
  }

  function cancelRender () {
    renderSeq++
    if (renderTask) {
      try { renderTask.cancel() } catch {  }
      renderTask = null
    }
  }

  function destroyDoc () {
    cancelRender()
    if (pdfDoc) {
      try { pdfDoc.destroy() } catch {  }
      pdfDoc = null
    }
    if (loadingTask) {
      try { loadingTask.destroy() } catch {  }
      loadingTask = null
    }
  }

  function onPageFocus (e: FocusEvent) {
    ;(e.target as HTMLInputElement | null)?.select?.()
  }

  function onPageEnter (e: KeyboardEvent) {
    ;(e.target as HTMLInputElement | null)?.blur?.()
  }

  function errorText (err: any): string {
    const name = err?.name ?? ''
    if (name === 'PasswordException') return t('viewer.pdf.password')
    if (name === 'InvalidPDFException') return t('viewer.pdf.invalid')
    return t('viewer.pdf.fail')
  }

  async function load () {
    const seq = ++loadSeq
    destroyDoc()
    loading.value = true
    errorMsg.value = ''
    totalPages.value = 0
    pageNum.value = 1
    pageInput.value = '1'
    zoom.value = 1
    rotation.value = 0
    if (!props.src) return
    try {
      const lib = await ensurePdfjs()
      if (seq !== loadSeq || disposed) return
      const task = lib.getDocument({
        url: props.src,
        cMapUrl: `${import.meta.env.BASE_URL}pdfjs/cmaps/`,
        cMapPacked: true,
        standardFontDataUrl: `${import.meta.env.BASE_URL}pdfjs/standard_fonts/`,
      })
      loadingTask = task
      const doc = await task.promise
      if (seq !== loadSeq || disposed) {
        try { doc.destroy() } catch {  }
        return
      }
      loadingTask = null
      pdfDoc = doc
      totalPages.value = doc.numPages
      pageInput.value = '1'
      loading.value = false
      await nextTick()
      if (seq !== loadSeq || disposed) return
      await renderPage()
    } catch (err) {
      if (seq !== loadSeq || disposed) return
      loading.value = false
      errorMsg.value = errorText(err)
    }
  }

  async function renderPage () {
    const doc = pdfDoc
    const canvas = canvasEl.value
    if (!doc || !canvas || disposed) return
    const seq = ++renderSeq
    if (renderTask) {
      try { renderTask.cancel() } catch {  }
      renderTask = null
    }
    try {
      const n = Math.min(Math.max(1, pageNum.value), Math.max(1, totalPages.value))
      const page = await doc.getPage(n)
      if (seq !== renderSeq || disposed) return
      const absRotation = ((Number(page.rotate) || 0) + rotation.value) % 360
      const baseVp = page.getViewport({ scale: 1, rotation: absRotation })
      const scroll = scrollEl.value
      const cw = Math.max(180, (scroll?.clientWidth ?? 800) - 24)
      const ch = Math.max(180, (scroll?.clientHeight ?? 600) - 24)
      const fit = Math.max(0.05, Math.min(cw / baseVp.width, ch / baseVp.height, 2))
      const cssScale = fit * zoom.value
      const vp = page.getViewport({ scale: cssScale, rotation: absRotation })
      const cssW = Math.max(1, vp.width)
      const cssH = Math.max(1, vp.height)

      // 高清渲染但限制画布像素规模，避免高倍缩放把手机内存打爆。
      const deviceDpr = Math.min(window.devicePixelRatio || 1, 2)
      const pixelDpr = Math.max(0.5, Math.min(deviceDpr, 4096 / Math.max(1, cssW), 4096 / Math.max(1, cssH)))
      const renderVp = page.getViewport({ scale: cssScale * pixelDpr, rotation: absRotation })
      canvas.width = Math.max(1, Math.floor(renderVp.width))
      canvas.height = Math.max(1, Math.floor(renderVp.height))
      canvas.style.width = `${Math.floor(cssW)}px`
      canvas.style.height = `${Math.floor(cssH)}px`

      const ctx = canvas.getContext('2d', { alpha: false })
      if (!ctx) throw new Error('canvas unavailable')
      ctx.save()
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
      ctx.restore()

      const task = page.render({ canvasContext: ctx, viewport: renderVp } as any)
      renderTask = task
      await task.promise
      if (renderTask === task) renderTask = null
    } catch (err: any) {
      if (err?.name === 'RenderingCancelledException') return
      if (seq === renderSeq && !disposed) {

        errorMsg.value = t('viewer.pdf.renderFail')
        loading.value = false
      }
    }
  }

  function clampZoom (z: number) {
    if (!Number.isFinite(z)) return 1
    return Math.min(4, Math.max(0.3, Math.round(z * 1000) / 1000))
  }

  function changeZoom (z: number) {
    const next = clampZoom(z)
    if (next === zoom.value) return
    zoom.value = next
    void nextTick(() => renderPage())
  }

  function resetZoom () {
    zoom.value = 1
    void nextTick(() => renderPage())
  }

  function rotateBy (delta: number) {
    rotation.value = (rotation.value + delta + 360) % 360
    void nextTick(() => renderPage())
  }

  function resetView () {
    zoom.value = 1
    rotation.value = 0
    void nextTick(() => renderPage())
  }

  function goPage (n: number) {
    const target = Math.min(Math.max(1, Math.floor(n)), Math.max(1, totalPages.value))
    if (target === pageNum.value) {
      pageInput.value = String(pageNum.value)
      return
    }
    pageNum.value = target
    pageInput.value = String(target)
    if (scrollEl.value) scrollEl.value.scrollTop = 0
    void nextTick(() => renderPage())
  }

  function commitPage () {
    const n = parseInt(pageInput.value, 10)
    goPage(Number.isFinite(n) ? n : pageNum.value)
  }

  function onWheel (e: WheelEvent) {

    if (!(e.ctrlKey || e.metaKey)) return
    e.preventDefault()
    changeZoom(zoom.value * (e.deltaY < 0 ? 1.12 : 1 / 1.12))
  }

  function scheduleResizeRender () {
    if (resizeTimer !== null) window.clearTimeout(resizeTimer)
    resizeTimer = window.setTimeout(() => {
      resizeTimer = null
      if (!loading.value && !errorMsg.value && pdfDoc) void renderPage()
    }, 120)
  }

  onMounted(() => {
    disposed = false
    if (typeof ResizeObserver !== 'undefined' && scrollEl.value) {
      resizeObserver = new ResizeObserver(scheduleResizeRender)
      resizeObserver.observe(scrollEl.value)
    }
    void load()
  })

  watch(() => props.src, () => {
    if (!disposed) void load()
  })

  onBeforeUnmount(() => {
    disposed = true
    loadSeq++
    if (resizeTimer !== null) {
      window.clearTimeout(resizeTimer)
      resizeTimer = null
    }
    if (resizeObserver) {
      resizeObserver.disconnect()
      resizeObserver = null
    }
    destroyDoc()
  })

  defineExpose({
    zoomIn: () => changeZoom(zoom.value * 1.2),
    zoomOut: () => changeZoom(zoom.value / 1.2),
    rotateLeft: () => rotateBy(-90),
    rotateRight: () => rotateBy(90),
    reset: resetView,
    nextPage: () => goPage(pageNum.value + 1),
    prevPage: () => goPage(pageNum.value - 1),
  })
</script>

<style scoped>
.wx-pdf {
  display: flex;
  flex-direction: column;
  flex: 1 1 auto;
  min-height: 0;
  width: 100%;
  height: 100%;
}
.wx-pdf-scroll {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  width: 100%;
  overflow: auto;
  display: flex;
  -webkit-overflow-scrolling: touch;
  background: #141414;
}
.wx-pdf-center {
  margin: auto;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  padding: 32px;
  color: #fff;
  text-align: center;
}
.wx-pdf-tip {
  color: #cfcfcf;
  font-size: 13px;
  max-width: 80vw;
  word-break: break-word;
}
.wx-pdf-page {
  margin: auto;
  padding: 12px;
  flex: 0 0 auto;
  line-height: 0;
}
.wx-pdf-canvas {
  display: block;
  background: #fff;
  border-radius: 4px;
  box-shadow: 0 8px 30px rgba(0, 0, 0, .45);
}
.wx-pdf-toolbar {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 6px 14px;
  padding: 6px 10px;
  background: rgba(20, 20, 20, .88);
  border-top: 1px solid rgba(255, 255, 255, .08);
  color: #fff;
}
.wx-tool-group {
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.wx-page-input {
  width: 42px;
  height: 28px;
  border-radius: 6px;
  border: 1px solid rgba(255, 255, 255, .28);
  background: rgba(255, 255, 255, .1);
  color: #fff;
  text-align: center;
  font-size: 13px;
  outline: none;
}
.wx-page-input:focus {
  border-color: rgba(255, 255, 255, .7);
}
.wx-page-total {
  font-size: 12px;
  color: #d8d8d8;
  min-width: 34px;
  padding: 0 2px;
}
.wx-zoom-label {
  min-width: 52px;
  height: 28px;
  padding: 0 6px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: #fff;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  cursor: pointer;
}
.wx-zoom-label:hover {
  background: rgba(255, 255, 255, .12);
}
</style>
