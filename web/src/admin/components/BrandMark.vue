<template>
  <svg
    class="brand-mark"
    :width="size"
    :height="size"
    viewBox="0 0 24 24"
    fill="none"
    stroke="currentColor"
    stroke-width="1.8"
    stroke-linecap="round"
    stroke-linejoin="round"
    aria-hidden="true"
  >
    <path d="M4.8 11.4c0-3.4 3.2-6.1 7.2-6.1s7.2 2.7 7.2 6.1-3.2 6.1-7.2 6.1c-.8 0-1.6-.1-2.3-.3l-3.4 1.7 1-2.8c-1.5-1.1-2.5-2.8-2.5-4.7Z" />
    <circle cx="9.2" cy="11.4" r="0.85" fill="currentColor" stroke="none" />
    <circle cx="12" cy="11.4" r="0.85" fill="currentColor" stroke="none" />
    <circle cx="14.8" cy="11.4" r="0.85" fill="currentColor" stroke="none" />
  </svg>
</template>

<script setup lang="ts">
withDefaults(defineProps<{ size?: number | string }>(), { size: 22 })
</script>
