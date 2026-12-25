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
            :checking="busy"
            :piece-y="pieceY"
            :checking-text="t('slider.checking')"
            handler-icon="mdi-menu-right"
            :imgsrc="image"
            :piece-src="piece"
            refresh-icon="mdi-refresh"
            :show-refresh="true"
            :show-tips="true"
            success-icon="mdi-check"
            :success-text="t('slider.ok')"
            :text="t('slider.text')"
            :width="300"
            @handler-move="onHandlerMove"
            @passcallback="onPass"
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
  import { isHumanVerifyEnabled, type CaptchaPayload, type ChallengeMode, type VerifyDialogExpose } from '@/lib/verify'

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
  const piece = ref('')
  const pieceY = ref(0)
  const key = ref('')
  const chipPassing = ref(false)
  const chipRef = ref<{ reset?: () => void } | null>(null)
  const busy = ref(false)
  let issueSeq = 0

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

  // 先把新图解码好再切换，避免每次刷新都先清空图片、闪一下「加载中」再重新解码造成卡顿感。
  function preloadImage (src: string): Promise<void> {
    return new Promise(resolve => {
      const img = new Image()
      img.onload = () => {
        if (typeof img.decode === 'function') {
          img.decode().then(() => resolve(), () => resolve())
        } else {
          resolve()
        }
      }
      img.onerror = () => resolve()
      img.src = src
    })
  }

  async function issue (): Promise<void> {
    const seq = ++issueSeq
    try {
      const res = await api.post('/captcha/init')
      if (seq !== issueSeq) return
      const d = res.data?.data
      if (d?.key && d?.image && d?.piece) {
        // 拼块由服务端从真缺口裁出并下发，前端不再扫描像素猜坐标（猜坐标等于把答案交给脚本）；
        // pieceY 是服务端下发的拼块竖直位置，前端据此把拼块放在与缺口同一行，只需水平拖动对齐。
        await Promise.all([preloadImage(d.image), preloadImage(d.piece)])
        if (seq !== issueSeq) return
        key.value = d.key
        piece.value = d.piece
        pieceY.value = Number(d.pieceY) || 0
        image.value = d.image
        chipPassing.value = false
      }
    } catch (error: any) {
      if (seq !== issueSeq) return
      err.value = serverMsg(error) || t('slider.net')
      chipPassing.value = false
      chipRef.value?.reset?.()
    }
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
    if (!isHumanVerifyEnabled()) {
      visible.value = false
      err.value = ''
      unlockScroll()
      emit('success', '')
      return
    }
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
      image.value = ''
      piece.value = ''
      await issue()
      if (message && visible.value && mode.value === 'slider') err.value = message
    }
  }

  function close (): void {
    captchaSeq++
    issueSeq++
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
      chipRef.value?.reset?.()
      void issue()
    }
  }

  function onHandlerMove (): void {
    if (err.value) err.value = ''
  }

  function onRefresh (): void {
    if (busy.value) return
    err.value = ''
    void issue()
  }

  async function onPass (payload: { dropX?: number, trajectory?: Array<{ x: number, t: number }> }): Promise<void> {
    if (busy.value) return
    const dropX = Math.round(payload?.dropX ?? 0)
    if (dropX <= 0) return
    // 完整轨迹样本 [{x, t}]：服务端校验起点/终点/时长/单步位移/速度，自报的整数统计一律不信任。
    const trajectory = (payload?.trajectory ?? [])
      .map(s => ({ x: Math.round(s?.x ?? 0), t: Math.max(0, Math.round(s?.t ?? 0)) }))
    busy.value = true
    try {
      const res = await api.post('/captcha/verify', { key: key.value, dragX: dropX, trajectory })
      const body = res.data
      if (body?.ret?.code === 200 && body?.data?.passToken) {
        // 服务端确认通过后才切到成功态并关闭弹窗
        err.value = ''
        chipPassing.value = true
        unlockScroll()
        visible.value = false
        emit('success', body.data.passToken)
        return
      }

      err.value = body?.ret?.msg || t('slider.reshuffle')
      chipPassing.value = false
      busy.value = false
      await issue()
    } catch (error: any) {
      err.value = serverMsg(error) || t('slider.fail')
      chipPassing.value = false
      busy.value = false
      await issue()
    } finally {
      busy.value = false
    }
  }

  onBeforeUnmount(() => {
    captchaSeq++
    issueSeq++
    unlockScroll()
  })

  defineExpose<VerifyDialogExpose>({ open, close, fail })
</script>
