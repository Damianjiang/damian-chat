<script setup lang="ts">

defineProps<{ title: string }>()
</script>

<template>
  <div class="page-head">
    <h1 class="page-head__title">{{ title }}</h1>
    <div v-if="$slots.actions" class="page-head__actions">
      <slot name="actions" />
    </div>
  </div>
</template>
