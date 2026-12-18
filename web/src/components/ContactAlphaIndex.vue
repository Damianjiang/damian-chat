<template>
  <div class="wx-alpha-bar" @click="onBarClick">
    <button
      v-for="l in letters"
      :key="l"
      class="wx-alpha-item"
      :class="{ 'is-active': active === l }"
      type="button"
      @click.stop="scrollTo(l)"
    >
      {{ l }}
    </button>
    <button class="wx-alpha-item wx-alpha-top" type="button" @click.stop="scrollTop">↑</button>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref } from 'vue'

  const props = defineProps<{
    letters?: string[]
    container?: HTMLElement | null
  }>()

  const emit = defineEmits<{ 'scroll-to': [letter: string] }>()

  const active = ref('')
  const defaultLetters = ['A', 'B', 'C', 'D', 'E', 'F', 'G', 'H', 'I', 'J', 'K', 'L', 'M', 'N', 'O', 'P', 'Q', 'R', 'S', 'T', 'U', 'V', 'W', 'X', 'Y', 'Z', '#']
  const letters = computed(() => props.letters?.length ? props.letters : defaultLetters)

  function scrollTo (l: string) {
    active.value = l
    emit('scroll-to', l)
  }

  function scrollTop () {
    active.value = ''
    props.container?.scrollTo({ top: 0 })
  }

  function onBarClick () {
    active.value = ''
  }
</script>

<style scoped>
.wx-alpha-bar {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 1px;
  padding: 4px 1px;
  width: 20px;
  border-radius: 10px;
  background: rgba(var(--v-theme-surface), 0.5);
  backdrop-filter: blur(10px);
  -webkit-backdrop-filter: blur(10px);
  user-select: none;
  overflow: hidden;
}

.wx-alpha-item {
  width: 18px;
  height: 16px;
  padding: 0;
  border: 0;
  background: transparent;
  font-family: inherit;
  font-size: 10px;
  font-weight: 500;
  line-height: 1;
  color: rgb(var(--v-theme-on-surface), 0.62);
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  cursor: pointer;
}

.wx-alpha-item:hover,
.wx-alpha-item.is-active {
  color: rgb(var(--v-theme-primary));
  background: rgb(var(--v-theme-on-surface), 0.1);
  font-weight: 700;
}

.wx-alpha-top {
  color: rgb(var(--v-theme-primary));
}
</style>
