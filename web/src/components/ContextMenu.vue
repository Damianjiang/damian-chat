<script setup lang="ts">

import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'

const props = defineProps<{
  modelValue: boolean
  x: number
  y: number
  width?: number
  maxHeight?: number
}>()

const emit = defineEmits<{
  'update:modelValue': [v: boolean]
  close: []
}>()

const menuRef = ref<HTMLElement | null>(null)
// adj 初始 = -1（"未计算"哨兵）：menuStyle 里 adj=-1 时回退用 props.x/props.y，避免 ref(0) 导致菜单飞到左上角的旧 bug
const adjLeft = ref(-1)
const adjTop  = ref(-1)

function reposition () {
  const el = menuRef.value
  if (!el) return
  const w = el.offsetWidth
  const h = el.offsetHeight
  const pad = 8
  let left = props.x
  let top = props.y

  if (left + w > window.innerWidth - pad) left = window.innerWidth - w - pad

  if (top + h > window.innerHeight - pad) top = window.innerHeight - h - pad
  left = Math.max(pad, left)
  top = Math.max(pad, top)
  adjLeft.value = left
  adjTop.value = top
}

watch(() => props.modelValue, async (open) => {
  if (!open) {
    // 关闭时重置 adj（避免下次打开闪现旧位置）
    adjLeft.value = -1
    adjTop.value = -1
    return
  }

  await nextTick()

  requestAnimationFrame(() => reposition())
}, { immediate: true })

watch([() => props.x, () => props.y], () => {
  if (!props.modelValue) return
  requestAnimationFrame(() => reposition())
})

function close () {
  emit('update:modelValue', false)
  emit('close')
}

function onKeydown (e: KeyboardEvent) {
  if (e.key === 'Escape') close()
}

function onScrollResize () { close() }

let scrollHookTimer: ReturnType<typeof setTimeout> | null = null

function unhook () {
  if (scrollHookTimer) {
    clearTimeout(scrollHookTimer)
    scrollHookTimer = null
  }
  window.removeEventListener('keydown', onKeydown)
  window.removeEventListener('scroll', onScrollResize, true)
  window.removeEventListener('resize', onScrollResize)
}

watch(() => props.modelValue, (open) => {
  if (open) {
    window.addEventListener('keydown', onKeydown)
    window.addEventListener('resize', onScrollResize)
    if (scrollHookTimer) clearTimeout(scrollHookTimer)
    scrollHookTimer = setTimeout(() => {
      scrollHookTimer = null
      window.addEventListener('scroll', onScrollResize, true)
    }, 160)
  } else {
    unhook()
  }
})

onBeforeUnmount(unhook)

const menuStyle = computed(() => ({
  left: (adjLeft.value >= 0 ? adjLeft.value : props.x) + 'px',
  top:  (adjTop.value  >= 0 ? adjTop.value  : props.y) + 'px',
  ...(props.width ? { width: props.width + 'px' } : {}),
  maxHeight: (props.maxHeight ?? 480) + 'px',
}))
</script>

<template>
  <Teleport to="body">
    <template v-if="modelValue">

      <div class="ctx-backdrop" @click="close" @contextmenu.prevent="close"></div>

      <div
        ref="menuRef"
        class="ctx-menu"
        :style="menuStyle"
        @click.stop="close"
        @contextmenu.prevent.stop
      >
        <slot />
      </div>
    </template>
  </Teleport>
</template>

<style scoped>
.ctx-backdrop {
  position: fixed;
  inset: 0;
  z-index: 2900;
  background: transparent;
}

.ctx-menu {
  position: fixed;
  z-index: 2901;
  background: rgb(var(--v-theme-surface, #fff));
  border-radius: 10px;
  box-shadow:
    0 4px 16px rgba(0, 0, 0, 0.14),
    0 1px 4px rgba(0, 0, 0, 0.08);
  overflow: hidden;
  animation: ctx-in 0.12s ease-out;
}

@keyframes ctx-in {
  from { opacity: 0; transform: scale(0.96); }
  to   { opacity: 1; transform: scale(1); }
}

.v-theme--dark .ctx-menu {
  background: rgb(var(--v-theme-surface, #242424));
  box-shadow:
    0 4px 16px rgba(0, 0, 0, 0.4),
    0 1px 4px rgba(0, 0, 0, 0.3);
}
</style>
