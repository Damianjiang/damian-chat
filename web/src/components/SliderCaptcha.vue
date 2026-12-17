<template>

  <div v-if="visible" class="sc-mask" @click.self="onClose">
    <div :aria-label="t('slider.title')" class="sc-panel" role="dialog">
      <div class="sc-head">
        <span class="sc-title">{{ t('slider.title') }}</span>
        <button :aria-label="t('common.close')" class="sc-x" type="button" @click="onClose">×</button>
      </div>

      <div class="sc-body" style="user-select: none; -webkit-user-select: none" @click.stop>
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

        <div v-else class="sc-loading">{{ t('slider.loading') }}</div>
      </div>

      <div v-if="err" class="sc-err">{{ err }}</div>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { onBeforeUnmount, ref } from 'vue'
  import dragVerifyImgChip from '@/components/vendor/dragVerifyImgChip.vue'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'

  const emit = defineEmits<{
    (e: 'success', passToken: string): void
    (e: 'close'): void
  }>()

  const visible = ref(false)

  const image = ref('')

  const key = ref('')

  const slotX = ref<number | null>(null)
  const slotY = ref<number | null>(null)

  const chipPassing = ref(false)
  const chipRef = ref<any>(null)

  const err = ref('')
  const busy = ref(false)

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

  async function open () {
    visible.value = true
    chipPassing.value = false
    await issue()
    document.documentElement.style.overflow = 'hidden'
    document.body.style.overflow = 'hidden'
  }

  function unlockScroll () {
    document.documentElement.style.overflow = ''
    document.body.style.overflow = ''
  }

  function resetAndClose () {
    visible.value = false
    unlockScroll()
    emit('close')
  }

  function onClose () {
    resetAndClose()
  }

  function onRefresh () {
    void issue()
  }

  async function onPass () {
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

  function onPassFail () {
    err.value = t('slider.bad')
    chipPassing.value = false
    void issue()
  }

  onBeforeUnmount(() => {
    unlockScroll()
  })

  defineExpose({ open })
</script>

<style scoped>
.sc-mask {
  position: fixed;
  inset: 0;
  z-index: 99999;
  background: rgba(0, 0, 0, 0.45);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
  box-sizing: border-box;
}

.sc-panel {
  width: 336px;
  max-width: 100%;
  background: #fff;
  border-radius: 12px;
  overflow: hidden;
  box-shadow: 0 12px 40px rgba(0, 0, 0, 0.25);
  font-family: inherit;
}

.sc-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 14px;
  border-bottom: 1px solid #eee;
}

.sc-title {
  font-size: 14px;
  font-weight: 500;
  color: #333;
}

.sc-x {
  border: none;
  background: transparent;
  font-size: 20px;
  line-height: 1;
  color: #999;
  cursor: pointer;
  padding: 0 4px;
}
.sc-x:hover { color: #666; }

.sc-body {
  padding: 12px 16px;
}

.sc-body :deep(.dv_handler .dv-icon),
.sc-body :deep(.refresh .dv-icon) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  line-height: 1;
  color: #555;
}
.sc-body :deep(.dv_handler .dv-icon svg),
.sc-body :deep(.refresh .dv-icon svg) {
  display: block;
  width: 1em;
  height: 1em;
  fill: currentColor;
}

.sc-loading {
  width: 300px;
  height: 150px;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #999;
  font-size: 13px;
  background: linear-gradient(135deg, #9fb0c0, #cdd7e0);
  border-radius: 8px;
}

.sc-err {
  margin: 0 16px 14px;
  color: #fa5151;
  font-size: 13px;
  text-align: center;
}

.v-theme--dark .sc-panel {
  background: #1f1f1f;
  color: #eee;
}
.v-theme--dark .sc-title { color: #eee; }
.v-theme--dark .sc-head { border-bottom-color: #333; }
</style>
