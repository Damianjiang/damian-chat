<template>
  <div class="dv-root" :style="{ width: width + 'px' }" @dragstart.prevent>
    <div class="dv-stage" :style="{ width: width + 'px', height: stageHeight + 'px' }">
      <!-- 背景图禁止拖拽/选中/接收指针事件：拖动滑块时绝不会把图片一起拖走 -->
      <img
        class="dv-bg"
        alt=""
        draggable="false"
        :src="imgsrc"
      >

      <!-- 拼块：与缺口同尺寸（默认 40×40），竖直位置由服务端下发的 pieceY 决定，拖动时只改变 X -->
      <img
        v-if="pieceSrc"
        class="dv-piece"
        :class="{ 'is-passing': isPassing, 'is-checking': checking }"
        alt=""
        draggable="false"
        :src="pieceSrc"
        :style="pieceStyle"
      >

      <button
        v-if="showRefresh && !isPassing && !checking"
        type="button"
        class="dv-refresh"
        :aria-label="refreshLabel"
        :title="refreshLabel"
        @click="onRefresh"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="refreshPath" /></svg>
      </button>

      <div v-if="showTips && isPassing" class="dv-tip success">{{ successTip }}</div>
    </div>

    <div class="dv-bar" :class="{ 'is-passing': isPassing, 'is-checking': checking }">
      <div class="dv-fill" :style="fillStyle" />
      <div class="dv-bar-text">
        <template v-if="isPassing">{{ successText }}</template>
        <template v-else-if="checking">{{ checkingText }}</template>
        <template v-else>{{ text }}</template>
      </div>
      <div
        ref="handle"
        class="dv-handle"
        :class="{ 'is-passing': isPassing, 'is-disabled': !canStart }"
        :style="handleStyle"
        role="slider"
        aria-valuemin="0"
        :aria-valuemax="maxOffset"
        :aria-valuenow="Math.round(x)"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerCancel"
        @lostpointercapture="onLostCapture"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="handlePath" /></svg>
      </div>
    </div>
  </div>
</template>

<script>
  import { t } from '@/lib/i18n'
  import { getMdiPath } from '@/lib/mdi-svg'

  // 拼块/滑块尺寸与后端 slotSize 保持一致：拼块从 (0, pieceY) 拖到缺口 (slotX, pieceY)，
  // 松手时的水平位移 dropX 就是服务端比对的落点。
  const PIECE_SIZE = 40
  const IMG_W = 300
  const IMG_H = 150

  export default {
    name: 'DragVerifyImgChip',
    props: {
      isPassing: { type: Boolean, default: false },
      // 外层正在请求服务端校验（此时滑块停在落点，不可再拖，也不提前显示成功）
      checking: { type: Boolean, default: false },
      width: { type: Number, default: IMG_W },
      height: { type: Number, default: 40 },
      pieceSize: { type: Number, default: PIECE_SIZE },
      pieceY: { type: Number, default: 0 },
      text: { type: String, default: 'swiping to the right side' },
      successText: { type: String, default: 'success' },
      checkingText: { type: String, default: '验证中…' },
      handlerIcon: { type: String, default: 'mdi-menu-right' },
      successIcon: { type: String, default: 'mdi-check' },
      refreshIcon: { type: String, default: 'mdi-refresh' },
      refreshLabel: { type: String, default: () => t('login.captcha.refresh') },
      imgsrc: { type: String, default: '' },
      pieceSrc: { type: String, default: '' },
      showRefresh: { type: Boolean, default: false },
      showTips: { type: Boolean, default: true },
      successTip: { type: String, default: () => t('slider.tip.success') },
    },
    emits: ['update:isPassing', 'passcallback', 'refresh', 'handlerMove'],
    data () {
      return {
        dragging: false,
        pointerId: -1,
        x: 0,
        pendingX: 0,
        startClientX: 0,
        startAt: 0,
        raf: 0,
        trajectory: [],
      }
    },
    computed: {
      maxOffset () {
        return Math.max(0, this.width - this.pieceSize)
      },
      stageHeight () {
        return Math.round(this.width * IMG_H / IMG_W)
      },
      canStart () {
        return !this.isPassing && !this.checking
      },
      handlePath () {
        return getMdiPath(this.isPassing ? this.successIcon : this.handlerIcon)
      },
      refreshPath () {
        return getMdiPath(this.refreshIcon)
      },
      pieceStyle () {
        return {
          width: this.pieceSize + 'px',
          height: this.pieceSize + 'px',
          transform: `translate3d(${this.x}px, ${this.pieceY}px, 0)`,
        }
      },
      handleStyle () {
        return {
          width: this.height + 'px',
          height: this.height + 'px',
          transform: `translate3d(${this.x}px, 0, 0)`,
        }
      },
      fillStyle () {
        if (this.isPassing) {
          return { width: '100%' }
        }
        return { width: Math.min(this.width, this.x + this.height / 2) + 'px' }
      },
    },
    watch: {
      imgsrc () { this.reset() },
      pieceSrc () { this.reset() },
      pieceY () { this.reset() },
    },
    beforeUnmount () {
      if (this.raf) cancelAnimationFrame(this.raf)
      this.raf = 0
    },
    methods: {
      reset () {
        this.dragging = false
        this.pointerId = -1
        if (this.raf) cancelAnimationFrame(this.raf)
        this.raf = 0
        this.x = 0
        this.pendingX = 0
        this.trajectory = []
      },
      onRefresh () {
        if (this.checking) return
        this.$emit('refresh')
      },
      onPointerDown (e) {
        if (!this.canStart) return
        if (e.pointerType === 'mouse' && e.button !== 0) return
        e.preventDefault()
        // 每次重新拖动都从起点开始，轨迹与服务端位移口径保持一致
        this.reset()
        this.dragging = true
        this.pointerId = e.pointerId
        this.startClientX = e.clientX
        this.startAt = performance.now()
        this.trajectory = [{ x: 0, t: 0 }]
        const el = this.$refs.handle
        if (el && el.setPointerCapture) {
          try { el.setPointerCapture(e.pointerId) } catch { /* 忽略 */ }
        }
        this.$emit('handlerMove')
      },
      onPointerMove (e) {
        if (!this.dragging || e.pointerId !== this.pointerId) return
        if (e.cancelable) e.preventDefault()
        const raw = e.clientX - this.startClientX
        const nx = Math.min(this.maxOffset, Math.max(0, raw))
        const t = Math.max(0, Math.round(performance.now() - this.startAt))
        // 采样上限 800：极端长按 + 高频鼠标也就几百个事件，封顶防止轨迹无限增长
        if (this.trajectory.length < 800) {
          const last = this.trajectory[this.trajectory.length - 1]
          if (!last || last.x !== Math.round(nx) || last.t !== t) {
            this.trajectory.push({ x: Math.round(nx), t })
          }
        }
        this.pendingX = nx
        if (!this.raf) {
          this.raf = requestAnimationFrame(() => {
            this.raf = 0
            this.x = this.pendingX
          })
        }
      },
      finish (e, submit) {
        if (!this.dragging || (e && e.pointerId !== this.pointerId)) return
        this.dragging = false
        const el = this.$refs.handle
        if (el && el.releasePointerCapture && this.pointerId >= 0) {
          try { el.releasePointerCapture(this.pointerId) } catch { /* 忽略 */ }
        }
        this.pointerId = -1
        if (this.raf) {
          cancelAnimationFrame(this.raf)
          this.raf = 0
        }
        const nx = Math.min(this.maxOffset, Math.max(0, this.pendingX))
        this.x = nx
        const t = Math.max(0, Math.round(performance.now() - this.startAt))
        const dropX = Math.round(nx)
        const last = this.trajectory[this.trajectory.length - 1]
        if (this.trajectory.length < 800 && (!last || last.x !== dropX || last.t !== t)) {
          this.trajectory.push({ x: dropX, t })
        }
        // 只是点了一下没拖动：回弹，不提交校验
        if (!submit || dropX < 8) {
          this.reset()
          return
        }
        // 不在这里提前置为通过：等外层服务端校验通过后再由 isPassing 驱动成功态，
        // 避免出现「先显示验证通过，紧接着又提示验证失败」的闪烁。
        this.$emit('passcallback', { dropX, trajectory: this.trajectory.slice() })
      },
      onPointerUp (e) {
        this.finish(e, true)
      },
      onPointerCancel (e) {
        this.finish(e, false)
      },
      onLostCapture (e) {
        if (this.dragging && e.pointerId === this.pointerId) this.finish(e, false)
      },
    },
  }
</script>

<style scoped>
.dv-root {
  position: relative;
  line-height: 0;
  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
}
.dv-stage {
  position: relative;
  overflow: hidden;
  border-radius: 8px 8px 0 0;
  background: #e9ebee;
}
.dv-bg {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: fill;
  pointer-events: none;
  user-select: none;
  -webkit-user-drag: none;
  -webkit-user-select: none;
}
.dv-piece {
  position: absolute;
  top: 0;
  left: 0;
  display: block;
  border-radius: 8px;
  pointer-events: none;
  user-select: none;
  -webkit-user-drag: none;
  will-change: transform;
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.35);
  transition: box-shadow 0.2s;
}
.dv-piece.is-passing {
  box-shadow: 0 0 0 2px rgba(7, 193, 96, 0.85), 0 2px 8px rgba(0, 0, 0, 0.3);
}
.dv-piece.is-checking {
  box-shadow: 0 0 0 2px rgba(255, 255, 255, 0.85), 0 2px 8px rgba(0, 0, 0, 0.35);
}
.dv-refresh {
  position: absolute;
  top: 6px;
  right: 6px;
  z-index: 5;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 26px;
  height: 26px;
  padding: 0;
  border: none;
  border-radius: 50%;
  background: rgba(255, 255, 255, 0.86);
  color: #4b5563;
  cursor: pointer;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.18);
}
.dv-refresh:hover {
  background: #fff;
  color: #111827;
}
.dv-refresh svg {
  display: block;
  width: 16px;
  height: 16px;
  fill: currentColor;
}
.dv-tip {
  position: absolute;
  left: 50%;
  bottom: 8px;
  z-index: 5;
  transform: translateX(-50%);
  padding: 2px 10px;
  border-radius: 10px;
  font-size: 12px;
  line-height: 18px;
  white-space: nowrap;
  pointer-events: none;
}
.dv-tip.success {
  background: rgba(7, 193, 96, 0.92);
  color: #fff;
}
.dv-bar {
  position: relative;
  height: 40px;
  margin-top: 2px;
  overflow: hidden;
  border-radius: 6px;
  background: #e9ebee;
  line-height: 40px;
}
.dv-bar.is-checking {
  background: #eef0f3;
}
.dv-fill {
  position: absolute;
  top: 0;
  left: 0;
  bottom: 0;
  background: rgba(7, 193, 96, 0.22);
  pointer-events: none;
  transition: width 0.18s ease, background-color 0.18s ease;
}
.dv-bar.is-passing .dv-fill {
  background: #07c160;
  transition: width 0.2s ease, background-color 0.2s ease;
}
.dv-bar-text {
  position: absolute;
  inset: 0;
  z-index: 1;
  padding: 0 8px;
  text-align: center;
  font-size: 13px;
  line-height: 40px;
  color: #4b5563;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  pointer-events: none;
  user-select: none;
}
.dv-bar.is-passing .dv-bar-text {
  color: #fff;
  font-weight: 500;
}
.dv-bar.is-checking .dv-bar-text {
  color: #6b7280;
}
.dv-handle {
  position: absolute;
  top: 0;
  left: 0;
  z-index: 2;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 6px;
  background: #fff;
  color: #6b7280;
  cursor: grab;
  touch-action: none;
  will-change: transform;
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.28);
  transition: background-color 0.18s ease, color 0.18s ease;
}
.dv-handle:active {
  cursor: grabbing;
}
.dv-handle.is-disabled {
  cursor: default;
}
.dv-handle.is-passing {
  background: #07c160;
  color: #fff;
}
.dv-handle svg {
  display: block;
  width: 20px;
  height: 20px;
  fill: currentColor;
  pointer-events: none;
}
</style>
