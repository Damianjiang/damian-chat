<template>
  <div class="drag-verify-container">
    <div :style="dragVerifyImgStyle">
      <img
        ref="checkImg"
        alt=""
        crossOrigin="anonymous"
        :src="imgsrc"
        style="width:100%"
        @load="checkimgLoaded"
      >

      <canvas
        ref="movecanvas"
        class="move-canvas"
        :class="{goFirst:isOk}"
      />

      <div
        v-if="showRefresh && !isPassing"
        class="refresh"
      >
        <i
          class="dv-icon refresh-icon"
          :class="refreshIcon"
          @click="refreshimg"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="refreshPath" /></svg>
        </i>
      </div>

      <div
        v-if="showTips && isPassing"
        class="tips success"
      >{{ successTip }}</div>

      <div
        v-if="showTips && !isPassing && showErrorTip"
        class="tips danger"
      >{{ failTip }}</div>
    </div>

    <div
      ref="dragVerify"
      class="drag_verify"
      :style="dragVerifyStyle"
    >

      <div
        ref="progressBar"
        class="dv_progress_bar"
        :class="{goFirst2:isOk}"
        :style="progressBarStyle"
      >
        {{ successMessage }}
      </div>

      <div
        ref="message"
        class="dv_text"
        :style="textStyle"
      >
        {{ message }}
      </div>

      <div
        ref="handler"
        class="dv_handler dv_handler_bg"
        :class="{goFirst:isOk}"
        :style="handlerStyle"
        @mousedown="dragStart"
        @touchstart="dragStart"
      >
        <i
          class="dv-icon handler-icon"
          :class="[handlerIcon, { 'is-success': passed }]"
        >
          <svg viewBox="0 0 24 24" aria-hidden="true"><path :d="handlerPath" /></svg>
        </i>
      </div>
    </div>
  </div>
</template>
<script>
  import { t } from '@/lib/i18n'
  import { getMdiPath } from '@/lib/mdi-svg'

  export default {
    name: 'DragVerifyImgChip',
    props: {
      isPassing: {
        type: Boolean,
        default: false,
      },
      width: {
        type: Number,
        default: 250,
      },
      height: {
        type: Number,
        default: 40,
      },
      text: {
        type: String,
        default: 'swiping to the right side',
      },
      successText: {
        type: String,
        default: 'success',
      },
      background: {
        type: String,
        default: '#eee',
      },
      progressBarBg: {
        type: String,
        default: '#76c61d',
      },
      completedBg: {
        type: String,
        default: '#76c61d',
      },
      circle: {
        type: Boolean,
        default: false,
      },
      radius: {
        type: String,
        default: '4px',
      },
      handlerIcon: {
        type: String,
        default: 'mdi-menu-right',
      },
      successIcon: {
        type: String,
        default: 'mdi-check',
      },
      handlerBg: {
        type: String,
        default: '#fff',
      },
      textSize: {
        type: String,
        default: '14px',
      },
      textColor: {
        type: String,
        default: '#333',
      },
      imgsrc: {
        type: String,
      },
      barWidth: {
        type: Number,
        default: 40,
      },
      barRadius: {
        type: Number,
        default: 8,
      },
      showRefresh: {
        type: Boolean,
        default: false,
      },
      refreshIcon: {
        type: String,
        default: 'mdi-refresh',
      },
      showTips: {
        type: Boolean,
        default: true,
      },
      successTip: {
        type: String,
        default: () => t('slider.tip.success'),
      },
      failTip: {
        type: String,
        default: () => t('slider.tip.fail'),
      },
      // 服务端裁好的拼块图（真缺口区域的原始像素）。前端不再扫描像素猜坐标。
      pieceSrc: {
        type: String,
        default: '',
      },
    },
    data () {
      return {
        isMoving: false,
        x: 0,
        isOk: false,
        passed: false,
        showErrorTip: false,
        // 拖动轨迹样本 [{x, t}]，供外层上报服务端校验
        trajectory: [],
        // 松手时滑块位移，由服务端与保密缺口坐标比对
        dropX: 0,
        moveCount: 0,
        dragMs: 0,
        dragStartAt: 0,
      }
    },
    computed: {
      handlerPath: function () {
        return getMdiPath(this.passed ? this.successIcon : this.handlerIcon)
      },
      refreshPath: function () {
        return getMdiPath(this.refreshIcon)
      },
      handlerStyle: function () {
        return {
          width: this.height + 'px',
          height: this.height + 'px',
          background: this.handlerBg,
        }
      },
      message: function () {
        return this.isPassing ? '' : this.text
      },
      successMessage: function () {
        return this.isPassing ? this.successText : ''
      },
      dragVerifyStyle: function () {
        return {
          width: this.width + 'px',
          height: this.height + 'px',
          lineHeight: this.height + 'px',
          background: this.background,
          borderRadius: this.circle ? this.height / 2 + 'px' : this.radius,
        }
      },
      dragVerifyImgStyle: function () {
        return {
          width: this.width + 'px',
          position: 'relative',
          overflow: 'hidden',
        }
      },
      progressBarStyle: function () {
        return {
          background: this.progressBarBg,
          height: this.height + 'px',
          borderRadius: this.circle
            ? this.height / 2 + 'px 0 0 ' + this.height / 2 + 'px'
            : this.radius,
        }
      },
      textStyle: function () {
        return {
          height: this.height + 'px',
          width: this.width + 'px',
          fontSize: this.textSize,
        }
      },
    },
    watch: {
      imgsrc: {
        immediate: false,
        handler: function () {
          this.reImg()
        },
      },
    },
    mounted: function () {
      // 拖动期间把 move/up 挂到 document：滑块只有 40px 高，鼠标一旦移出容器，
      // 绑在容器上的 mousemove 就收不到，表现为「滑不动 / 滑到一半卡住」。
      this.onDocMove = this.dragMoving.bind(this)
      this.onDocEnd = this.dragFinish.bind(this)
      document.addEventListener('mousemove', this.onDocMove)
      document.addEventListener('mouseup', this.onDocEnd)
      document.addEventListener('touchmove', this.onDocMove, { passive: false })
      document.addEventListener('touchend', this.onDocEnd)
      // 防御：ref 未就绪（DOM 未挂载 / 早期渲染）时不能读 .style，否则抛
      // "Cannot read properties of null (reading 'style')" 崩掉整个登录页。
      const dragEl = this.$refs.dragVerify
      if (!dragEl || !dragEl.style) return
      dragEl.style.setProperty('--textColor', this.textColor)
      dragEl.style.setProperty('--width', Math.floor(this.width / 2) + 'px')
      dragEl.style.setProperty('--pwidth', -Math.floor(this.width / 2) + 'px')
    },
    beforeUnmount: function () {
      document.removeEventListener('mousemove', this.onDocMove)
      document.removeEventListener('mouseup', this.onDocEnd)
      document.removeEventListener('touchmove', this.onDocMove)
      document.removeEventListener('touchend', this.onDocEnd)
    },
    methods: {
      draw: function (ctx, x, y, operation) {
        const l = this.barWidth
        const r = this.barRadius
        const PI = Math.PI
        ctx.beginPath()
        ctx.moveTo(x, y)
        ctx.arc(x + l / 2, y - r + 2, r, 0.72 * PI, 2.26 * PI)
        ctx.lineTo(x + l, y)
        ctx.arc(x + l + r - 2, y + l / 2, r, 1.21 * PI, 2.78 * PI)
        ctx.lineTo(x + l, y + l)
        ctx.lineTo(x, y + l)
        ctx.arc(x + r - 2, y + l / 2, r + 0.4, 2.76 * PI, 1.24 * PI, true)
        ctx.lineTo(x, y)
        ctx.lineWidth = 2
        ctx.fillStyle = 'rgba(255, 255, 255, 0.8)'
        ctx.strokeStyle = 'rgba(255, 255, 255, 0.8)'
        ctx.stroke()
        ctx[operation]()
        ctx.globalCompositeOperation = 'destination-over'
      },
      checkimgLoaded: function () {
        // 防御：img/canvas 尚未挂载完成时 ref 为 null，读 .width/.style 会崩
        const checkImg = this.$refs.checkImg
        const movecanvas = this.$refs.movecanvas
        if (!checkImg || !movecanvas) {
          return
        }
        // 拼块图由服务端从真缺口裁出并下发；前端不再扫描像素定位缺口，也不掌握真缺口坐标。
        // 真人靠拼块图案与缺口对齐的视觉反馈判断落点，落点正确性交给服务端校验。
        const L = this.barWidth + this.barRadius * 2 + 3
        movecanvas.setAttribute('width', String(L))
        movecanvas.setAttribute('height', String(L))
        movecanvas.style.display = 'block'
        const ctx = movecanvas.getContext('2d')
        ctx.clearRect(0, 0, L, L)
        if (this.pieceSrc) {
          const piece = new Image()
          piece.onload = () => {
            ctx.clearRect(0, 0, L, L)
            ctx.drawImage(piece, 0, 0, L, L)
          }
          piece.src = this.pieceSrc
        }
      },
      dragStart: function (e) {
        if (!this.isPassing) {
          this.isMoving = true
          const point = e.touches && e.touches[0] ? e.touches[0] : e
          this.x = point.pageX
          this.moveCount = 0
          this.dragMs = 0
          this.dragStartAt = Date.now()
          this.dropX = 0
          this.trajectory = [{ x: 0, t: 0 }]
        }
        this.showBar = true
        this.showErrorTip = false
        this.$emit('handlerMove')
      },
      dragMoving: function (e) {
        if (this.isMoving && !this.isPassing) {
          const point = e.touches && e.touches[0] ? e.touches[0] : e
          // 触摸拖动时阻止页面滚动，否则手指滑的是页面而不是滑块
          if (e.cancelable && e.touches) e.preventDefault()
          const max = this.width - this.height
          const _x = Math.min(max, Math.max(0, point.pageX - this.x))
          const handler = this.$refs.handler
          const progressBar = this.$refs.progressBar
          const movecanvas = this.$refs.movecanvas
          if (!handler || !progressBar || !movecanvas) {
            return
          }
          handler.style.left = _x + 'px'
          progressBar.style.width = _x + this.height / 2 + 'px'
          movecanvas.style.left = _x + 'px'
          this.moveCount++
          // 采样上限 800：极端长按+高频鼠标也就几百个事件，封顶防内存被恶意拖拽撑爆
          if (this.trajectory.length < 800) {
            this.trajectory.push({ x: _x, t: Date.now() - this.dragStartAt })
          }
        }
      },
      dragFinish: function (e) {
        if (this.isMoving && !this.isPassing) {
          const point = e.changedTouches && e.changedTouches[0]
            ? e.changedTouches[0]
            : (e.touches && e.touches[0] ? e.touches[0] : e)
          const max = this.width - this.height
          const _x = Math.min(max, Math.max(0, (point.pageX || 0) - this.x))
          this.dragMs = this.dragStartAt > 0 ? Date.now() - this.dragStartAt : 0
          // 收尾样本 + 真实落点（与缺口位置对齐与否由组件本地判定，服务端再按保密坐标复核）
          this.dropX = _x
          if (this.trajectory.length < 800) {
            this.trajectory.push({ x: _x, t: this.dragMs })
          }
          // 落点正确性由服务端用私有缺口坐标判定；前端不持有真坐标，避免脚本读出答案。
          // 松手即上报，服务端拒绝时由外层 issue() 换图回滚。
          this.passVerify()
          this.isMoving = false
        }
      },
      passVerify: function () {
        this.$emit('update:isPassing', true)
        this.isMoving = false
        const progressBar = this.$refs.progressBar
        const message = this.$refs.message
        // 防御：ref 未就绪则跳过样式设置（避免 null.style 崩溃），但照常上报通过
        this.passed = true
        if (progressBar) {
          progressBar.style.background = this.completedBg
          progressBar.style.color = '#fff'
          progressBar.style.fontSize = this.textSize
        }
        if (message) {
          message.style['-webkit-text-fill-color'] = 'unset'
          message.style.animation = 'slidetounlock2 3s infinite'
        }
        setTimeout(() => {
          if (this.$refs.movecanvas) this.$refs.movecanvas.style.display = 'none'
        }, 100)
        this.$emit('passcallback')
      },
      reset: function () {
        this.reImg()
        this.checkimgLoaded()
      },
      reImg: function () {
        this.$emit('update:isPassing', false)
        const oriData = this.$options.data()
        for (const key in oriData) {
          if (Object.prototype.hasOwnProperty.call(oriData, key)) {
            this[key] = oriData[key]
          }
        }
        const handler = this.$refs.handler
        const message = this.$refs.message
        const progressBar = this.$refs.progressBar
        const movecanvas = this.$refs.movecanvas
        // 防御：ref 未就绪（组件未挂载 / 早期 watch）时跳过样式重置，避免 null.style 崩
        if (!handler || !message || !progressBar || !movecanvas) {
          return
        }
        handler.style.left = '0'
        progressBar.style.width = '0'
        this.passed = false
        message.style['-webkit-text-fill-color'] = 'transparent'
        message.style.animation = 'slidetounlock 3s infinite'
        message.style.color = this.background
        movecanvas.style.left = '0px'
      },
      refreshimg: function () {
        this.$emit('refresh')
      },
    },
  }
</script>
<style scoped>
.drag_verify {
  position: relative;
  background-color: #e8e8e8;
  text-align: center;
  overflow: hidden;
}
.drag_verify .dv_handler {
  position: absolute;
  top: 0px;
  left: 0px;
  cursor: move;
}
.drag_verify .dv_handler .dv-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 100%;
  height: 100%;
  font-style: normal;
  color: #666;
  line-height: 1;
}
.drag_verify .dv_handler .dv-icon svg {
  display: block;
  width: 18px;
  height: 18px;
  fill: currentColor;
}
.drag_verify .dv_handler .dv-icon.is-success {
  color: #6c6;
}
.drag_verify .dv_progress_bar {
  position: absolute;
  height: 34px;
  width: 0px;
}
.drag_verify .dv_text {
  position: absolute;
  top: 0px;
  color: transparent;
  -moz-user-select: none;
  -webkit-user-select: none;
  user-select: none;
  -o-user-select: none;
  -ms-user-select: none;
  background: -webkit-gradient(
    linear,
    left top,
    right top,
    color-stop(0, var(--textColor)),
    color-stop(0.4, var(--textColor)),
    color-stop(0.5, #fff),
    color-stop(0.6, var(--textColor)),
    color-stop(1, var(--textColor))
  );
  -webkit-background-clip: text;
  -webkit-text-fill-color: transparent;
  -webkit-text-size-adjust: none;
  animation: slidetounlock 3s infinite;
}
.drag_verify .dv_text * {
  -webkit-text-fill-color: var(--textColor);
}
.goFirst {
  left: 0px !important;
  transition: left 0.5s;
}
.goFirst2 {
  width: 0px !important;
  transition: width 0.5s;
}
.drag-verify-container {
  position: relative;
  line-height: 0;
}
.refresh {
  position: absolute;
  right: 5px;
  top: 5px;
  cursor: pointer;
  z-index: 200;
  line-height: 0;
}
.refresh .dv-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  color: #555;
  font-style: normal;
  background: rgba(255, 255, 255, 0.75);
  border-radius: 50%;
}
.refresh .dv-icon svg {
  display: block;
  width: 16px;
  height: 16px;
  fill: currentColor;
}
.tips {
  position: absolute;
  bottom: 0;
  height: 20px;
  line-height: 20px;
  text-align: center;
  width: 100%;
  font-size: 12px;
  z-index: 200;
}
.tips.success {
  background: rgba(255, 255, 255, 0.6);
  color: green;
}
.tips.danger {
  background: rgba(0, 0, 0, 0.6);
  color: yellow;
}
.main-canvas {
  width: 100%;
  height: 100%;
  position: absolute;
  top: 0;
  left: 0;
}
.move-canvas {
  position: absolute;
  top: 0;
  left: 0;
}
</style>
<style>
@-webkit-keyframes slidetounlock {
  0% {
    background-position: var(--pwidth) 0;
  }
  100% {
    background-position: var(--width) 0;
  }
}
@-webkit-keyframes slidetounlock2 {
  0% {
    background-position: var(--pwidth) 0;
  }
  100% {
    background-position: var(--pwidth) 0;
  }
}
</style>
