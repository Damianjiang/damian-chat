<script setup lang="ts">

withDefaults(defineProps<{
  icon?: string
  title: string
  hint?: string
}>(), {
  icon: 'mdi-inbox-outline',
  hint: '',
})
</script>

<template>
  <div class="empty-state">
    <v-icon v-if="icon" :icon="icon" size="22" class="empty-state__icon" />
    <div class="empty-state__title">{{ title }}</div>
    <div v-if="hint" class="empty-state__hint">{{ hint }}</div>
    <div v-if="$slots.default" class="mt-2">
      <slot />
    </div>
  </div>
</template>
