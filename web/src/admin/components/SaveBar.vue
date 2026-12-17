<script setup lang="ts">

import { t } from '../i18n'

defineProps<{

  dirty: boolean

  saving?: boolean

  disabled?: boolean

  label?: string
}>()

const emit = defineEmits<{
  (e: 'save'): void
  (e: 'discard'): void
}>()
</script>

<template>
  <div class="save-bar" :class="{ 'save-bar--dirty': dirty }">
    <span class="save-bar__status">
      {{ dirty ? t('common.saveBar.dirty') : t('common.saveBar.clean') }}
    </span>
    <div class="save-bar__actions">
      <v-btn
        v-if="dirty"
        variant="text"
        size="small"
        :disabled="saving"
        @click="emit('discard')"
      >
        {{ t('common.saveBar.discard') }}
      </v-btn>
      <v-btn
        color="primary"
        size="small"
        :loading="saving"
        :disabled="disabled || (!dirty && !saving)"
        @click="emit('save')"
      >
        {{ saving ? t('common.saveBar.saving') : (label || t('common.saveBar.save')) }}
      </v-btn>
    </div>
  </div>
</template>

<style scoped>
@keyframes save-pulse {
  0%, 100% { opacity: 0.45; transform: scale(0.85); }
  50% { opacity: 1; transform: scale(1); }
}

.save-bar {
  position: sticky;
  bottom: 12px;
  z-index: 5;
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  margin-top: 0;
  padding: 8px 10px 8px 14px;
  border-radius: 8px;
  border: 1px solid rgba(var(--v-theme-border), 0.95);
  background: rgb(var(--v-theme-surface));
  transition: border-color 0.18s ease;
}

.save-bar--dirty {
  border-color: rgba(var(--v-theme-warning), 0.65);
}

.save-bar__status {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 0.78rem;
  font-weight: 500;
  color: rgb(var(--v-theme-on-surface-variant));
}

.save-bar__status::before {
  content: '';
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
  opacity: 0.55;
  flex: none;
}

.save-bar--dirty .save-bar__status {
  color: rgb(var(--v-theme-warning));
}

.save-bar--dirty .save-bar__status::before {
  animation: save-pulse 1.6s ease-in-out infinite;
}

.save-bar__actions {
  display: flex;
  align-items: center;
  gap: 4px;
  margin-left: auto;
}

@media (max-width: 480px) {
  .save-bar {
    bottom: 8px;
    padding: 7px 8px 7px 12px;
  }

  .save-bar__actions {
    flex: 1 1 auto;
    justify-content: flex-end;
  }

  .save-bar__actions .v-btn {
    min-width: 0;
  }
}
</style>
