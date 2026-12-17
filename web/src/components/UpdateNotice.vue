<template>
  <v-dialog :model-value="showUpdatePrompt" max-width="400" persistent>
    <v-card>
      <v-card-title class="text-subtitle-1 font-weight-medium d-flex align-center">
        <v-icon class="mr-2" color="primary" icon="mdi-update" size="22" />
        {{ t('update.title') }}
      </v-card-title>
      <v-card-text>
        <v-sheet color="surface-variant" rounded="lg" class="pa-3">
          <div class="d-flex align-center justify-space-between ga-3 text-body-2">
            <span class="text-medium-emphasis">{{ t('update.current') }}</span>
            <span>{{ formatBuild(updateState.running) }}</span>
          </div>
          <div class="d-flex align-center justify-space-between ga-3 text-body-2">
            <span class="text-medium-emphasis">{{ t('update.latest') }}</span>
            <span class="text-primary font-weight-medium">{{ formatBuild(updateState.latest) }}</span>
          </div>
        </v-sheet>
        <div class="text-body-2 text-medium-emphasis mt-3">{{ t('update.hint') }}</div>
        <template v-if="updateState.applying">
          <v-progress-linear class="mt-3" color="primary" height="6" :model-value="updateState.progress" rounded />
          <div class="text-body-2 text-primary mt-2">{{ t('update.applying') }}</div>
        </template>
      </v-card-text>
      <v-card-actions>
        <v-btn :disabled="updateState.applying" variant="text" @click="onIgnore">{{ t('update.ignore') }}</v-btn>
        <v-btn :disabled="updateState.applying" variant="text" @click="onSnooze">{{ t('update.later') }}</v-btn>
        <v-spacer />
        <v-btn color="primary" variant="flat" :loading="updateState.applying" @click="onApply">{{ t('update.apply') }}</v-btn>
      </v-card-actions>
    </v-card>
  </v-dialog>
</template>

<script setup lang="ts">
  import { t } from '@/lib/i18n'
  import { applyUpdate, formatBuild, ignoreUpdate, showUpdatePrompt, snoozeUpdate, updateState } from '@/lib/updater'

  function onApply () {
    void applyUpdate()
  }

  function onIgnore () {
    ignoreUpdate()
  }

  function onSnooze () {
    snoozeUpdate()
  }
</script>
