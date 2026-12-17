<template>
  <v-sheet color="background" class="min-vh-100 d-flex align-center justify-center pa-4">
    <div class="w-100" style="max-width: 420px">
      <v-card elevation="2" rounded="lg">
        <div class="d-flex align-center ga-4 pa-4">
          <v-avatar color="primary" size="64">
            <v-icon color="white" icon="mdi-chat" size="34" />
          </v-avatar>
          <div class="d-flex flex-column">
            <span class="text-headline-small font-weight-medium">{{ t('login.brand') }}</span>
            <span class="text-body-2 text-medium-emphasis">{{ t('bg.brand.sub') }}</span>
          </div>
        </div>
        <v-divider />
        <div class="pa-4 d-flex flex-wrap ga-2">
          <v-chip color="primary" variant="flat">{{ t('nav.chat') }}</v-chip>
          <v-chip color="success" variant="flat">{{ t('nav.contacts') }}</v-chip>
          <v-chip color="info" variant="flat">{{ t('nav.moments') }}</v-chip>
          <v-chip color="warning" variant="flat">{{ t('nav.discovery') }}</v-chip>
        </div>
        <v-divider />
        <v-card-text>
          <div class="text-subtitle-1 font-weight-medium mb-4">{{ t('gate.question') }}</div>
          <div class="d-flex flex-column ga-2">
            <v-btn block color="primary" variant="flat" @click="onSeen">{{ t('gate.seen') }}</v-btn>
            <v-btn block variant="outlined" @click="onNotSeen">{{ t('gate.not') }}</v-btn>
          </div>
        </v-card-text>
      </v-card>
      <v-card v-if="blocked" class="mt-4" variant="outlined">
        <v-card-text>
          <div class="text-subtitle-1 font-weight-medium mb-2">{{ t('gate.blocked') }}</div>
          <p class="text-body-2 text-medium-emphasis mb-3">{{ t('gate.upgrade') }}</p>
          <div class="d-flex flex-wrap ga-2">
            <v-chip href="https://www.google.com/chrome/" rel="noopener noreferrer" target="_blank" color="primary" variant="tonal">{{ t('gate.dl.chrome') }}</v-chip>
            <v-chip href="https://www.microsoft.com/edge" rel="noopener noreferrer" target="_blank" color="primary" variant="tonal">{{ t('gate.dl.edge') }}</v-chip>
            <v-chip href="https://www.mozilla.org/firefox/" rel="noopener noreferrer" target="_blank" color="primary" variant="tonal">{{ t('gate.dl.firefox') }}</v-chip>
            <v-chip href="https://www.apple.com/safari/" rel="noopener noreferrer" target="_blank" color="primary" variant="tonal">{{ t('gate.dl.safari') }}</v-chip>
          </div>
        </v-card-text>
      </v-card>
    </div>
  </v-sheet>
</template>

<script setup lang="ts">
  import { ref } from 'vue'
  import { t } from '@/lib/i18n'

  const emit = defineEmits<{ confirmed: [] }>()
  const blocked = ref(false)

  function onSeen () {
    try {
      localStorage.setItem('wx_browser_confirmed', '1')
    } catch {
      document.cookie = 'wx_browser_confirmed=1;path=/;max-age=31536000'
    }
    emit('confirmed')
  }

  function onNotSeen () {
    blocked.value = true
  }
</script>
