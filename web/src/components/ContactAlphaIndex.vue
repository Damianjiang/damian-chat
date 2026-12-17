<template>
  <div class="d-flex flex-column align-center ga-0 py-1" style="width: 20px; user-select: none" @click="onBarClick">
    <v-btn
      v-for="l in letters"
      :key="l"
      size="x-small"
      variant="text"
      density="compact"
      :color="active === l ? 'primary' : undefined"
      class="px-0"
      style="min-width: 18px; height: 16px; font-size: 10px"
      @click.stop="scrollTo(l)"
    >
      {{ l }}
    </v-btn>
    <v-btn size="x-small" variant="text" density="compact" color="primary" class="px-0" style="min-width: 18px; height: 16px" @click.stop="scrollTop">^</v-btn>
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
