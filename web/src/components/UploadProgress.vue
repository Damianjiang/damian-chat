<script setup lang="ts">
import { computed } from 'vue'

const props = withDefaults(defineProps<{
  percent: number
  active?: boolean
  label?: string
}>(), { active: false, label: '' })

const shown = computed(() => props.active || (props.percent > 0 && props.percent < 100))
const value = computed(() => Math.max(0, Math.min(100, Math.round(props.percent))))
</script>

<template>
  <Transition name="upload-slide">
    <div v-if="shown" class="upload-progress">
      <div class="d-flex align-center ga-2 mb-1">
        <v-icon icon="mdi-loading" class="upload-spin" size="16" color="primary" />
        <span class="text-caption flex-grow-1 text-truncate">{{ label || `${value}%` }}</span>
        <span class="text-caption font-weight-medium text-primary">{{ value }}%</span>
      </div>
      <v-progress-linear :model-value="value" color="primary" height="6" rounded striped />
    </div>
  </Transition>
</template>

<style scoped>
.upload-slide-enter-active,
.upload-slide-leave-active {
  transition: opacity 0.24s ease, transform 0.24s ease;
}
.upload-slide-enter-from,
.upload-slide-leave-to {
  opacity: 0;
  transform: translateY(-6px);
}
.upload-spin {
  animation: upload-rotate 0.9s linear infinite;
}
@keyframes upload-rotate {
  to { transform: rotate(360deg); }
}
</style>
