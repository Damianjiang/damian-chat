<template>
  <v-dialog :model-value="visible" max-width="380" persistent @update:model-value="v => { if (!v) onClose() }">
    <v-card>
      <v-card-title class="text-subtitle-1 font-weight-medium d-flex align-center">
        {{ mode === 'captcha' ? t('verify.title') : t('slider.title') }}
        <v-spacer />
        <v-btn :aria-label="t('common.close')" icon="mdi-close" size="small" variant="text" @click="onClose" />
      </v-card-title>

      <template v-if="mode === 'slider'">
        <v-card-text class="d-flex justify-center" style="user-select: none; -webkit-user-select: none">
          <drag-verify-img-chip
            v-if="image"
            ref="chipRef"
            v-model:is-passing="chipPassing"
            :bar-width="40"
            :diff-width="30"
            handler-icon="mdi-menu-right"
            :imgsrc="image"
            :slot-x="slotX"
            :slot-y="slotY"
            refresh-icon="mdi-refresh"
            :show-refresh="true"
            :show-tips="true"
            success-icon="mdi-check"
            :success-text="t('slider.ok')"
            :text="t('slider.text')"
            width="300"
            @handler-move="err = ''"
            @passcallback="onPass"
            @passfail="onPassFail"
            @refresh="onRefresh"
          />
          <div v-else class="text-body-2 text-medium-emphasis py-8">{{ t('slider.loading') }}</div>
        </v-card-text>
      </template>

      <template v-else>
        <v-card-text>
          <div class="text-body-2 text-medium-emphasis mb-3">{{ t('verify.captcha.tip') }}</div>
          <div class="d-flex align-center justify-center mb-3">
            <v-sheet
              border
              rounded="lg"
              width="210"
              height="60"
              class="d-flex align-center justify-center overflow-hidden flex-shrink-0"
              :class="captchaLoading ? 'opacity-70' : 'cursor-pointer'"
              :title="t('login.captcha.refresh')"
              @click="!captchaLoading && onCaptchaRefresh()"
            >
              <v-img v-if="captchaImage" :alt="t('login.captcha')" :src="captchaImage" width="210" height="60" cover />
              <span v-else class="text-caption text-medium-emphasis">{{ captchaLoading ? t('verify.loading') : t('login.captcha.fail') }}</span>
            </v-sheet>
          </div>
          <v-text-field
            ref="captchaFieldRef"
            v-model="captchaInput"
            autocomplete="off"
            autocapitalize="characters"
            density="compact"
            hide-details
            maxlength="8"
            :disabled="captchaSubmitting"
            :label="t('login.captcha')"
            :placeholder="t('login.captcha.ph')"
            spellcheck="false"
            @keyup.enter="submitCaptcha"
          />
        </v-card-text>
      </template>

      <v-alert v-if="err" type="error" variant="tonal" density="compact" class="mx-4 mb-4">{{ err }}</v-alert>

      <v-card-actions v-if="mode === 'captcha'">
        <v-btn :disabled="captchaSubmitting || captchaLoading" variant="text" @click="onCaptchaRefresh()">{{ t('verify.captcha.refresh') }}</v-btn>
        <v-spacer />
        <v-btn
          color="primary"
          :disabled="!captchaId || !captchaInput.trim()"
          :loading="captchaSubmitting"
          variant="flat"
          @click="submitCaptcha"
        >{{ t('verify.confirm') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
  import { nextTick, onBeforeUnmount, ref } from 'vue'
  import dragVerifyImgChip from '@/components/vendor/dragVerifyImgChip.vue'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'
  import type { CaptchaPayload, ChallengeMode, VerifyDialogExpose } from '@/lib/verify'

  const emit = defineEmits<{
    (e: 'success', passToken: string): void
    (e: 'captcha', payload: CaptchaPayload): void
    (e: 'close'): void
  }>()

  const visible = ref(false)
  const mode = ref<ChallengeMode>('slider')
  const err = ref('')

  // ---------- 滑块验证 ----------
  const image = ref('')
  const key = ref('')
  const slotX = ref<number | null>(null)
  const slotY = ref<number | null>(null)
  const chipPassing = ref(false)
  const chipRef = ref<any>(null)
  const busy = ref(false)

  // ---------- 图形验证码（环境异常时的弹窗） ----------
  const captchaId = ref('')
  const captchaImage = ref('')
  const captchaInput = ref('')
  const captchaLoading = ref(false)
  const captchaSubmitting = ref(false)
  const captchaFieldRef = ref<{ focus: () => void } | null>(null)
  let captchaSeq = 0

  function serverMsg (e: any): string {
    return e?.response?.data?.ret?.msg ?? e?.response?.data?.error ?? ''
  }

  async function issue (): Promise<void> {
    try {
      const res = await api.post('/captcha/init')
      const d = res.data?.data
      if (d?.key && d?.image) {
        key.value = d.key
        image.value = ''
        // 前端 CV：在图片像素里定位服务端画的「高饱和目标块」，把拼块裁到同一位置。坐标不在 JSON 明文下发，机器人无法直接读走；CV 误差 ~2px，服务端 ±30px 容差兜底。
        const found = await locateTarget(d.image)
        slotX.value = found ? found.x : null
        slotY.value = found ? found.y : null

        image.value = d.image
        chipPassing.value = false
      }
    } catch (error: any) {
      err.value = serverMsg(error) || t('slider.net')
    }
  }

  function locateTarget (dataUrl: string): Promise<{ x: number, y: number } | null> {
    return new Promise(resolve => {
      const img = new Image()
      img.onload = () => {
        try {
          const w = img.naturalWidth || 300
          const h = img.naturalHeight || 150
          const c = document.createElement('canvas')
          c.width = w
          c.height = h
          const ctx = c.getContext('2d', { willReadFrequently: true })
          if (!ctx) return resolve(null)
          ctx.drawImage(img, 0, 0)
          const { data } = ctx.getImageData(0, 0, w, h)
          const thr = 45
          const colCount: number[] = Array.from({ length: w }, () => 0)
          const rowCount: number[] = Array.from({ length: h }, () => 0)
          let any = false
          for (let py = 0; py < h; py++) {
            for (let px = 0; px < w; px++) {
              const i = (py * w + px) * 4
              const r = data[i] ?? 0, g = data[i + 1] ?? 0, b = data[i + 2] ?? 0
              const score = Math.min(r - g, b - g)
              if (score > thr) {
                any = true
                colCount[px] = (colCount[px] ?? 0) + 1
                rowCount[py] = (rowCount[py] ?? 0) + 1
              }
            }
          }
          if (!any) return resolve(null)

          let maxC = 0, maxR = 0
          for (let x = 0; x < w; x++) { const c = colCount[x] ?? 0; if (c > maxC) maxC = c }
          for (let y = 0; y < h; y++) { const c = rowCount[y] ?? 0; if (c > maxR) maxR = c }
          const cThr = Math.max(8, Math.round(maxC * 0.5))
          const rThr = Math.max(8, Math.round(maxR * 0.5))
          let sx = -1, sy = -1
          for (let x = 0; x < w; x++) if ((colCount[x] ?? 0) >= cThr) { sx = x; break }
          for (let y = 0; y < h; y++) if ((rowCount[y] ?? 0) >= rThr) { sy = y; break }
          if (sx < 0 || sy < 0) return resolve(null)
          resolve({ x: sx, y: sy })
        } catch {
          resolve(null)
        }
      }
      img.onerror = () => resolve(null)
      img.src = dataUrl
    })
  }

  // ---------- 图形验证码加载/提交 ----------
  async function loadCaptcha (keepError = false): Promise<void> {
    if (!keepError) err.value = ''
    const seq = ++captchaSeq
    captchaLoading.value = true
    captchaSubmitting.value = false
    captchaInput.value = ''
    try {
      const res = await api.get('/auth/captcha')
      if (seq !== captchaSeq) return
      captchaId.value = res.data?.captchaId ?? ''
      captchaImage.value = res.data?.image ?? ''
      if (!captchaId.value || !captchaImage.value) throw new Error('bad captcha response')
    } catch (error: any) {
      if (seq !== captchaSeq) return
      captchaId.value = ''
      captchaImage.value = ''
      if (!keepError) err.value = error?.response?.data?.error || t('login.captcha.fail')
    } finally {
      if (seq === captchaSeq) {
        captchaLoading.value = false
        await nextTick()
        if (visible.value && mode.value === 'captcha') captchaFieldRef.value?.focus()
      }
    }
  }

  function onCaptchaRefresh (): void {
    void loadCaptcha()
  }

  function submitCaptcha (): void {
    if (mode.value !== 'captcha' || captchaSubmitting.value || captchaLoading.value) return
    const code = captchaInput.value.trim()
    if (!captchaId.value || !code) return
    err.value = ''
    captchaSubmitting.value = true
    emit('captcha', { captchaId: captchaId.value, captcha: code })
  }

  // ---------- 弹窗控制 ----------
  function lockScroll (): void {
    document.documentElement.style.overflow = 'hidden'
    document.body.style.overflow = 'hidden'
  }

  function unlockScroll (): void {
    document.documentElement.style.overflow = ''
    document.body.style.overflow = ''
  }

  async function open (nextMode: ChallengeMode = 'slider', message = ''): Promise<void> {
    mode.value = nextMode === 'captcha' ? 'captcha' : 'slider'
    err.value = ''
    visible.value = true
    lockScroll()
    if (mode.value === 'captcha') {
      captchaId.value = ''
      captchaImage.value = ''
      captchaInput.value = ''
      await loadCaptcha()
      if (message && visible.value && mode.value === 'captcha') err.value = message
    } else {
      chipPassing.value = false
      busy.value = false
      await issue()
      if (message && visible.value && mode.value === 'slider') err.value = message
    }
  }

  function close (): void {
    captchaSeq++
    visible.value = false
    captchaLoading.value = false
    captchaSubmitting.value = false
    unlockScroll()
  }

  function onClose (): void {
    close()
    emit('close')
  }

  function fail (msg: string): void {
    err.value = msg
    if (mode.value === 'captcha') {
      void loadCaptcha(true)
    } else {
      chipPassing.value = false
      void issue()
    }
  }

  function onRefresh (): void {
    err.value = ''
    void issue()
  }

  async function onPass (): Promise<void> {
    if (busy.value) return
    busy.value = true
    try {
      const chip = chipRef.value

      const dragX = Math.round(chip?.dropX ?? 0)
      // 完整轨迹样本 [{x, t}]：服务端校验起点/终点/时长/单步位移/速度曲线，moveCount/dragMs 这类可伪造的自报整数已废弃，改由服务端从样本推导。
      const trajectory = ((chip?.trajectory ?? []) as Array<{ x: number, t: number }>)
        .map(s => ({ x: Math.round(s?.x ?? 0), t: Math.max(0, Math.round(s?.t ?? 0)) }))
      const res = await api.post('/captcha/verify', { key: key.value, dragX, trajectory })
      const body = res.data
      if (body?.ret?.code === 200 && body?.data?.passToken) {
        err.value = ''
        unlockScroll()
        visible.value = false
        emit('success', body.data.passToken)
        return
      }

      err.value = body?.ret?.msg || t('slider.reshuffle')
      chipPassing.value = false
      await issue()
    } catch (error: any) {
      err.value = serverMsg(error) || t('slider.fail')
      chipPassing.value = false
      await issue()
    } finally {
      busy.value = false
    }
  }

  function onPassFail (): void {
    err.value = t('slider.bad')
    chipPassing.value = false
    void issue()
  }

  onBeforeUnmount(() => {
    captchaSeq++
    unlockScroll()
  })

  defineExpose<VerifyDialogExpose>({ open, close, fail })
</script>
