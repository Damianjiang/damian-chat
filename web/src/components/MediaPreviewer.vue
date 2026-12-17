<template>
  <v-dialog v-model="open" fullscreen transition="fade-transition">
    <v-card
      v-if="open && src"
      class="wx-viewer d-flex flex-column"
      color="#111"
      rounded="0"
      @contextmenu="onCardContext"
    >

      <div class="wx-viewer-top">
        <div class="wx-viewer-title text-truncate">{{ displayName }}</div>
        <div class="wx-viewer-actions">
          <v-btn
            v-if="kind === 'text' && textContent"
            color="white"
            icon="mdi-content-copy"
            size="small"
            variant="text"
            :title="t('common.copy')"
            @click="copyTextContent"
          />
          <v-btn
            color="white"
            icon="mdi-download"
            size="small"
            variant="text"
            :title="t('msg.menu.download')"
            @click="saveMedia"
          />
          <v-btn
            color="white"
            icon="mdi-close"
            size="small"
            variant="text"
            :title="t('common.close')"
            @click="open = false"
          />
        </div>
      </div>

      <div v-if="kind === 'image'" class="wx-viewer-body">
        <div
          ref="stageEl"
          class="wx-img-stage"
          :class="{ 'is-grabbing': dragging }"
          @dblclick="onStageDblClick"
          @pointercancel="onPointerUp"
          @pointerdown="onPointerDown"
          @pointermove="onPointerMove"
          @pointerup="onPointerUp"
          @wheel.prevent="onStageWheel"
        >
          <div v-if="imgLoading && !imgError" class="wx-viewer-center wx-viewer-tip">
            <v-progress-circular color="white" indeterminate size="32" />
          </div>
          <div v-if="imgError" class="wx-viewer-center wx-viewer-tip">
            <v-icon color="grey-lighten-1" icon="mdi-image-outline" size="56" />
            <span>{{ t('viewer.image.fail') }}</span>
          </div>
          <img
            v-show="!imgError"
            :alt="displayName"
            class="wx-img-zoom"
            draggable="false"
            :src="src"
            :style="imgTransform"
            @dragstart.prevent
            @error="onImgError"
            @load="onImgLoad"
          >
        </div>

        <div class="wx-viewer-toolbar">
          <v-btn
            color="white"
            icon="mdi-magnify-minus-outline"
            size="small"
            variant="text"
            :title="t('viewer.zoomOut')"
            @click="zoomImage(1 / 1.25)"
          />
          <button class="wx-zoom-label" type="button" :title="t('viewer.resetZoom')" @click="resetImageZoom">{{ imgZoomPercent }}%</button>
          <v-btn
            color="white"
            icon="mdi-magnify-plus-outline"
            size="small"
            variant="text"
            :title="t('viewer.zoomIn')"
            @click="zoomImage(1.25)"
          />
          <span class="wx-toolbar-sep" />
          <v-btn
            color="white"
            icon="mdi-rotate-left"
            size="small"
            variant="text"
            :title="t('viewer.rotateLeft')"
            @click="rotateImage(-90)"
          />
          <v-btn
            color="white"
            icon="mdi-rotate-right"
            size="small"
            variant="text"
            :title="t('viewer.rotateRight')"
            @click="rotateImage(90)"
          />
          <span class="wx-toolbar-sep" />
          <v-btn
            color="white"
            icon="mdi-fit-to-page-outline"
            size="small"
            variant="text"
            :title="t('viewer.reset')"
            @click="resetImage"
          />
        </div>
      </div>

      <div v-else-if="kind === 'video'" class="wx-viewer-body wx-video-stage">
        <video
          :controls="true"
          :muted="false"
          class="wx-media-el"
          playsinline
          :src="src"
          @loadeddata="ready = true"
        />
      </div>

      <div v-else-if="kind === 'audio'" class="wx-viewer-body wx-audio-stage">
        <div class="wx-audio-card">
          <v-icon color="rgb(var(--v-theme-primary))" icon="mdi-music" size="54" />
          <div class="wx-audio-name text-truncate">{{ displayName || t('viewer.audio') }}</div>
          <audio :controls="true" autoplay class="wx-audio-el" :src="src" />
        </div>
      </div>

      <div v-else-if="kind === 'pdf'" class="wx-viewer-body wx-pdf-body">
        <pdf-viewer ref="pdfRef" :src="src" />
      </div>

      <div v-else-if="kind === 'text'" class="wx-viewer-body wx-text-body">
        <div v-if="textLoading" class="wx-viewer-center wx-viewer-tip">
          <v-progress-circular color="white" indeterminate size="32" />
          <span>{{ t('common.loading') }}</span>
        </div>
        <div v-else-if="textError" class="wx-viewer-center wx-viewer-tip">
          <v-icon color="grey-lighten-1" icon="mdi-alert-circle-outline" size="48" />
          <span>{{ textError }}</span>
        </div>
        <div v-else ref="textScrollEl" class="wx-text-scroll">
          <div v-if="textTruncated" class="wx-text-truncated">{{ t('viewer.text.truncated') }}</div>
          <pre
            class="wx-text-pre"
            :class="{ 'is-nowrap': !textWrap }"
            :style="{ fontSize: `${textFontSize}px` }"
          >{{ textContent }}</pre>
        </div>

        <div class="wx-viewer-toolbar">
          <v-btn
            color="white"
            icon="mdi-magnify-minus-outline"
            size="small"
            variant="text"
            :title="t('viewer.zoomOut')"
            @click="zoomText(1 / 1.15)"
          />
          <button class="wx-zoom-label" type="button" :title="t('viewer.resetZoom')" @click="resetTextZoom">{{ textZoomPercent }}%</button>
          <v-btn
            color="white"
            icon="mdi-magnify-plus-outline"
            size="small"
            variant="text"
            :title="t('viewer.zoomIn')"
            @click="zoomText(1.15)"
          />
          <span class="wx-toolbar-sep" />
          <button class="wx-text-toggle" type="button" @click="textWrap = !textWrap">
            {{ textWrap ? t('viewer.text.nowrap') : t('viewer.text.wrap') }}
          </button>
          <v-btn
            color="white"
            icon="mdi-fit-to-page-outline"
            size="small"
            variant="text"
            :title="t('viewer.reset')"
            @click="resetTextView"
          />
        </div>
      </div>

      <div v-else class="wx-viewer-body wx-viewer-center wx-viewer-tip">
        <v-icon color="grey-lighten-1" icon="mdi-file-document-outline" size="64" />
        <div>{{ t('viewer.unsupported') }}</div>
        <v-btn color="white" prepend-icon="mdi-download" variant="outlined" @click="saveMedia">{{ t('msg.menu.download') }}</v-btn>
      </div>

      <ContextMenu v-model="ctxOpen" :width="150" :x="ctxX" :y="ctxY">
        <v-card width="150">
          <v-list density="compact">
            <v-list-item prepend-icon="mdi-download" :title="t('msg.menu.download')" @click="saveMedia" />
            <v-list-item prepend-icon="mdi-content-copy" :title="t('msg.menu.copy')" @click="copyLink" />
          </v-list>
        </v-card>
      </ContextMenu>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
  import ContextMenu from '@/components/ContextMenu.vue'
  import PdfViewer from '@/components/PdfViewer.vue'
  import { t } from '@/lib/i18n'
  import { copyText } from '@/lib/clipboard'
  import { fileUrl } from '@/lib/files'
  import { previewKindOf, type PreviewKind } from '@/lib/media'

  const props = defineProps<{
    imageId?: string
    url?: string
    alt?: string

    fileName?: string
    modelValue: boolean

    kind?: PreviewKind
  }>()

  const emit = defineEmits<{ 'update:modelValue': [v: boolean] }>()

  const open = ref(props.modelValue)
  const ready = ref(false)
  watch(open, v => emit('update:modelValue', v))
  watch(() => props.modelValue, v => {
    open.value = v
  })

  const kind = computed<PreviewKind>(() => {
    if (props.kind && props.kind !== 'unsupported') return props.kind
    if (props.fileName) {
      const k = previewKindOf(props.fileName)
      if (k !== 'unsupported' || props.kind === 'unsupported') return k
    }
    if (props.alt) {
      const k = previewKindOf(props.alt)
      if (k !== 'unsupported') return k
    }
    return props.kind === 'unsupported' ? 'unsupported' : 'image'
  })

  const displayName = computed(() => props.fileName || props.alt || '')

  const src = ref('')
  let srcSeq = 0
  watch(() => [props.url, props.imageId] as const, () => {
    const seq = ++srcSeq
    src.value = ''
    if (props.url) {
      src.value = props.url
    } else if (props.imageId) {
      fileUrl(props.imageId).then(u => {
        if (seq === srcSeq) src.value = u
      })
    }
  }, { immediate: true })

  const stageEl = ref<HTMLElement | null>(null)
  const scale = ref(1)
  const rotation = ref(0)
  const tx = ref(0)
  const ty = ref(0)
  const imgLoading = ref(true)
  const imgError = ref(false)
  const dragging = ref(false)
  const imgZoomPercent = computed(() => Math.round(scale.value * 100))
  const imgTransform = computed(() => ({
    transform: `translate3d(${tx.value}px, ${ty.value}px, 0) scale(${scale.value}) rotate(${rotation.value}deg)`,
  }))

  const MIN_SCALE = 0.2
  const MAX_SCALE = 8
  const pointers = new Map<number, { x: number, y: number }>()
  let dragLast: { x: number, y: number } | null = null
  let pinchStartDist = 1
  let pinchStartScale = 1
  let pinchStartTx = 0
  let pinchStartTy = 0
  let pinchStartMid = { x: 0, y: 0 }

  function clamp (v: number, min: number, max: number) {
    return Math.min(max, Math.max(min, v))
  }

  function resetImageState () {
    scale.value = 1
    rotation.value = 0
    tx.value = 0
    ty.value = 0
    imgLoading.value = true
    imgError.value = false
    dragging.value = false
    pointers.clear()
    dragLast = null
  }

  function onImgLoad () {
    imgLoading.value = false
    imgError.value = false
  }

  function onImgError () {
    imgLoading.value = false
    imgError.value = true
  }

  function setImageScale (next: number) {
    const z = clamp(next, MIN_SCALE, MAX_SCALE)
    if (z === scale.value) return
    scale.value = Math.round(z * 1000) / 1000
    if (scale.value <= 1) {
      tx.value = 0
      ty.value = 0
    }
  }

  function zoomImage (factor: number) {
    setImageScale(scale.value * factor)
  }

  function resetImageZoom () {
    scale.value = 1
    tx.value = 0
    ty.value = 0
  }

  function rotateImage (delta: number) {
    rotation.value = (rotation.value + delta + 360) % 360
    tx.value = 0
    ty.value = 0
  }

  function resetImage () {
    scale.value = 1
    rotation.value = 0
    tx.value = 0
    ty.value = 0
  }

  function onStageDblClick (e: MouseEvent) {
    if (kind.value !== 'image') return

    if (scale.value > 1.02) {
      resetImageZoom()
    } else {
      scale.value = 2
      const el = stageEl.value
      if (el) {
        const rect = el.getBoundingClientRect()

        tx.value = (rect.width / 2 - (e.clientX - rect.left)) * 0.5
        ty.value = (rect.height / 2 - (e.clientY - rect.top)) * 0.5
      }
    }
  }

  function onStageWheel (e: WheelEvent) {
    if (kind.value !== 'image') return
    zoomImage(e.deltaY < 0 ? 1.12 : 1 / 1.12)
  }

  function pointerMetrics () {
    const pts = Array.from(pointers.values()).slice(0, 2)
    if (pts.length < 2) return { dist: 1, mid: { x: 0, y: 0 } }
    const dx = pts[0]!.x - pts[1]!.x
    const dy = pts[0]!.y - pts[1]!.y
    return {
      dist: Math.max(1, Math.hypot(dx, dy)),
      mid: { x: (pts[0]!.x + pts[1]!.x) / 2, y: (pts[0]!.y + pts[1]!.y) / 2 },
    }
  }

  function onPointerDown (e: PointerEvent) {
    if (kind.value !== 'image') return
    if (e.pointerType === 'mouse' && e.button !== 0) return
    try { stageEl.value?.setPointerCapture?.(e.pointerId) } catch {  }
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
    if (pointers.size === 1) {
      dragLast = { x: e.clientX, y: e.clientY }
      dragging.value = scale.value > 1.001 || rotation.value !== 0
    } else if (pointers.size === 2) {
      const m = pointerMetrics()
      pinchStartDist = m.dist
      pinchStartScale = scale.value
      pinchStartTx = tx.value
      pinchStartTy = ty.value
      pinchStartMid = m.mid
      dragLast = null
    }
  }

  function onPointerMove (e: PointerEvent) {
    if (!pointers.has(e.pointerId)) return
    pointers.set(e.pointerId, { x: e.clientX, y: e.clientY })
    if (pointers.size === 1 && dragLast) {
      const canPan = scale.value > 1.001 || rotation.value !== 0
      if (canPan) {
        const dx = e.clientX - dragLast.x
        const dy = e.clientY - dragLast.y
        tx.value += dx
        ty.value += dy
      }
      dragLast = { x: e.clientX, y: e.clientY }
    } else if (pointers.size >= 2) {
      const m = pointerMetrics()
      const ratio = m.dist / pinchStartDist
      setImageScale(pinchStartScale * ratio)
      if (scale.value > 1) {
        tx.value = pinchStartTx + (m.mid.x - pinchStartMid.x)
        ty.value = pinchStartTy + (m.mid.y - pinchStartMid.y)
      }
    }
  }

  function onPointerUp (e: PointerEvent) {
    pointers.delete(e.pointerId)
    try { stageEl.value?.releasePointerCapture?.(e.pointerId) } catch {  }
    if (pointers.size === 1) {
      const p = Array.from(pointers.values())[0]
      dragLast = p ? { x: p.x, y: p.y } : null
    } else if (pointers.size === 0) {
      dragLast = null
      dragging.value = false
    }
  }

  const TEXT_PREVIEW_MAX_BYTES = 2 * 1024 * 1024
  const textContent = ref('')
  const textLoading = ref(false)
  const textError = ref('')
  const textTruncated = ref(false)
  const textWrap = ref(true)
  const textZoomPercent = ref(100)
  const textScrollEl = ref<HTMLElement | null>(null)
  const textFontSize = computed(() => Math.round(14 * textZoomPercent.value / 100))
  let textSeq = 0
  let textAbort: AbortController | null = null

  function decodeTextBuffer (buf: ArrayBuffer): string {
    const bytes = new Uint8Array(buf)
    if (bytes.length >= 2) {
      if (bytes[0] === 0xFF && bytes[1] === 0xFE) {
        try { return new TextDecoder('utf-16le').decode(bytes.subarray(2)) } catch {  }
      }
      if (bytes[0] === 0xFE && bytes[1] === 0xFF) {
        try { return new TextDecoder('utf-16be').decode(bytes.subarray(2)) } catch {  }
      }
    }
    const utf8 = new TextDecoder('utf-8', { fatal: false }).decode(bytes)

    let bad = 0
    for (let i = 0; i < utf8.length; i++) {
      if (utf8.charCodeAt(i) === 0xFFFD) bad++
    }
    if (bad > Math.max(2, Math.floor(utf8.length / 300))) {
      try {
        const gb = new TextDecoder('gb18030', { fatal: false }).decode(bytes)
        let gbBad = 0
        for (let i = 0; i < gb.length; i++) {
          if (gb.charCodeAt(i) === 0xFFFD) gbBad++
        }
        if (gbBad < bad) return gb
      } catch {  }
    }
    return utf8
  }

  async function loadText () {
    const seq = ++textSeq
    if (textAbort) {
      try { textAbort.abort() } catch {  }
      textAbort = null
    }
    textContent.value = ''
    textError.value = ''
    textTruncated.value = false
    textLoading.value = false
    if (!open.value || kind.value !== 'text' || !src.value) return
    textLoading.value = true
    const ctrl = new AbortController()
    textAbort = ctrl
    try {
      const res = await fetch(src.value, { signal: ctrl.signal })
      if (!res.ok) throw new Error('fetch failed')
      const blob = await res.blob()
      if (seq !== textSeq) return
      const readLen = Math.min(blob.size, TEXT_PREVIEW_MAX_BYTES)
      const buf = await blob.slice(0, readLen).arrayBuffer()
      if (seq !== textSeq) return
      if (buf.byteLength === 0) {
        textContent.value = ''
        textTruncated.value = false
      } else {
        textContent.value = decodeTextBuffer(buf)
        textTruncated.value = blob.size > TEXT_PREVIEW_MAX_BYTES
      }
      textLoading.value = false
      await nextTick()
      if (textScrollEl.value) textScrollEl.value.scrollTop = 0
    } catch (err: any) {
      if (err?.name === 'AbortError' || seq !== textSeq) return
      textLoading.value = false
      textError.value = t('viewer.text.fail')
    } finally {
      if (textAbort === ctrl) textAbort = null
    }
  }

  function zoomText (factor: number) {
    textZoomPercent.value = Math.round(clamp(textZoomPercent.value * factor, 60, 300))
  }

  function resetTextZoom () {
    textZoomPercent.value = 100
  }

  function resetTextView () {
    textZoomPercent.value = 100
    textWrap.value = true
  }

  async function copyTextContent () {
    try { await copyText(textContent.value) } catch {  }
  }

  const pdfRef = ref<InstanceType<typeof PdfViewer> | null>(null)

  const ctxOpen = ref(false)
  const ctxX = ref(0)
  const ctxY = ref(0)

  function onCardContext (e: MouseEvent) {
    if (kind.value !== 'image') return
    e.preventDefault()
    ctxX.value = e.clientX
    ctxY.value = e.clientY
    ctxOpen.value = true
  }

  function saveMedia () {
    ctxOpen.value = false
    const a = document.createElement('a')
    a.href = src.value
    a.download = props.fileName || props.alt || 'download'
    a.rel = 'noopener'
    document.body.appendChild(a)
    a.click()
    a.remove()
  }

  async function copyLink () {
    ctxOpen.value = false
    try { await copyText(src.value) } catch {  }
  }

  watch(kind, () => {
    resetImageState()
    void loadText()
  })

  watch(src, () => {
    resetImageState()
    ready.value = false
    void loadText()
  })

  watch(open, async (v) => {
    ctxOpen.value = false
    if (v) {
      resetImageState()
      ready.value = false
      await nextTick()
      void loadText()
    } else {
      ++textSeq
      if (textAbort) {
        try { textAbort.abort() } catch {  }
        textAbort = null
      }
    }
  })

  function onKeydown (e: KeyboardEvent) {
    if (!open.value) return
    const target = e.target as HTMLElement | null
    if (target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.isContentEditable)) return
    const k = e.key
    if (k === 'Escape') {
      open.value = false
      return
    }
    const isPdf = kind.value === 'pdf'
    const isText = kind.value === 'text'
    if (k === '+' || k === '=') {
      if (kind.value === 'image') zoomImage(1.25)
      else if (isText) zoomText(1.15)
      else if (isPdf) pdfRef.value?.zoomIn()
      else return
      e.preventDefault()
    } else if (k === '-' || k === '_') {
      if (kind.value === 'image') zoomImage(1 / 1.25)
      else if (isText) zoomText(1 / 1.15)
      else if (isPdf) pdfRef.value?.zoomOut()
      else return
      e.preventDefault()
    } else if (k === '0') {
      if (kind.value === 'image') resetImage()
      else if (isText) resetTextView()
      else if (isPdf) pdfRef.value?.reset()
      else return
      e.preventDefault()
    } else if (k === 'r' || k === 'R') {
      if (kind.value === 'image') rotateImage(e.shiftKey ? -90 : 90)
      else if (isPdf) {
        if (e.shiftKey) pdfRef.value?.rotateLeft()
        else pdfRef.value?.rotateRight()
      } else return
      e.preventDefault()
    } else if (isPdf && k === 'ArrowLeft') {
      pdfRef.value?.prevPage()
      e.preventDefault()
    } else if (isPdf && k === 'ArrowRight') {
      pdfRef.value?.nextPage()
      e.preventDefault()
    }
  }

  onMounted(() => window.addEventListener('keydown', onKeydown))
  onBeforeUnmount(() => {
    window.removeEventListener('keydown', onKeydown)
    if (textAbort) {
      try { textAbort.abort() } catch {  }
    }
  })
</script>

<style scoped>
.wx-viewer {
  width: 100vw;
  height: 100vh;
  height: 100dvh;
  overflow: hidden;
  user-select: none;
}
.wx-viewer-top {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  gap: 12px;
  height: 52px;
  padding: 0 8px 0 16px;
  background: rgba(17, 17, 17, .96);
  border-bottom: 1px solid rgba(255, 255, 255, .08);
  color: #fff;
  z-index: 2;
}
.wx-viewer-title {
  flex: 1 1 auto;
  min-width: 0;
  font-size: 14px;
  color: #f2f2f2;
}
.wx-viewer-actions {
  flex: 0 0 auto;
  display: inline-flex;
  align-items: center;
  gap: 2px;
}
.wx-viewer-body {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  width: 100%;
  display: flex;
  flex-direction: column;
  background: #000;
  overflow: hidden;
}
.wx-viewer-center {
  position: absolute;
  inset: 0;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
}
.wx-viewer-tip {
  color: #cfcfcf;
  font-size: 13px;
  text-align: center;
  padding: 24px;
}
.wx-viewer-toolbar {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-wrap: wrap;
  gap: 4px 6px;
  padding: 6px 10px;
  background: rgba(20, 20, 20, .9);
  border-top: 1px solid rgba(255, 255, 255, .08);
  color: #fff;
  z-index: 2;
}
.wx-toolbar-sep {
  width: 1px;
  height: 20px;
  margin: 0 4px;
  background: rgba(255, 255, 255, .18);
}
.wx-zoom-label {
  min-width: 54px;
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

.wx-img-stage {
  position: relative;
  flex: 1 1 auto;
  min-height: 0;
  width: 100%;
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
  touch-action: none;
  cursor: grab;
  background:
    radial-gradient(circle at 50% 50%, rgba(255, 255, 255, .04), transparent 65%),
    #0d0d0d;
}
.wx-img-stage.is-grabbing {
  cursor: grabbing;
}
.wx-img-zoom {
  max-width: 100%;
  max-height: 100%;
  width: auto;
  height: auto;
  object-fit: contain;
  transform-origin: center center;
  will-change: transform;
  user-select: none;
  -webkit-user-drag: none;
  pointer-events: none;
}

.wx-video-stage {
  align-items: center;
  justify-content: center;
  background: #000;
}
.wx-media-el {
  width: 100%;
  height: 100%;
  max-height: 100%;
  display: block;
  background: #000;
  outline: none;
}
.wx-audio-stage {
  align-items: center;
  justify-content: center;
  padding: 24px;
  background: radial-gradient(circle at 50% 35%, #232323, #0c0c0c 70%);
}
.wx-audio-card {
  width: min(460px, 92vw);
  padding: 28px 24px 22px;
  border-radius: 18px;
  background: rgba(255, 255, 255, .06);
  border: 1px solid rgba(255, 255, 255, .08);
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 14px;
  color: #fff;
}
.wx-audio-name {
  max-width: 100%;
  font-size: 14px;
  color: #e8e8e8;
}
.wx-audio-el {
  width: 100%;
}

.wx-pdf-body {
  background: #141414;
}

.wx-text-body {
  background: #171717;
}
.wx-text-scroll {
  flex: 1 1 auto;
  min-height: 0;
  width: 100%;
  overflow: auto;
  -webkit-overflow-scrolling: touch;
}
.wx-text-truncated {
  position: sticky;
  top: 0;
  z-index: 1;
  padding: 6px 14px;
  background: rgba(255, 193, 7, .16);
  color: #ffd76a;
  font-size: 12px;
  border-bottom: 1px solid rgba(255, 193, 7, .25);
}
.wx-text-pre {
  margin: 0;
  padding: 16px 18px 28px;
  color: #e8e8e8;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', 'Microsoft YaHei', monospace;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
  overflow-wrap: anywhere;
  tab-size: 4;
  user-select: text;
  -webkit-user-select: text;
}
.wx-text-pre.is-nowrap {
  white-space: pre;
  word-break: normal;
  overflow-wrap: normal;
}
.wx-text-toggle {
  height: 28px;
  padding: 0 10px;
  border: 0;
  border-radius: 6px;
  background: rgba(255, 255, 255, .1);
  color: #fff;
  font-size: 12px;
  cursor: pointer;
}
.wx-text-toggle:hover {
  background: rgba(255, 255, 255, .18);
}

@media (max-width: 600px) {
  .wx-viewer-top {
    height: 48px;
    padding-left: 12px;
  }
  .wx-viewer-toolbar {
    gap: 2px;
    padding: 5px 6px;
  }
  .wx-toolbar-sep {
    margin: 0 2px;
  }
}
</style>
