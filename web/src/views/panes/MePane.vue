<template>
  <v-sheet class="d-flex flex-column h-100 overflow-hidden" flat>

    <div class="flex-grow-1 overflow-y-auto">
    <div class="pa-3">
      <v-sheet
        class="d-flex align-center ga-4 pa-4 rounded-lg"
        color="surface"
        @click="router.push({ name: 'profile' })"
      >
        <user-avatar :nickname="auth.user?.nickname" :size="72" :src="auth.user?.avatar" />

        <div class="flex-grow-1">
          <div class="text-headline-small font-weight-medium text-truncate">{{ auth.user?.nickname }}</div>
          <div class="text-body-small text-medium-emphasis">{{ t('me.wxid') }}：{{ auth.user?.wxId || '-' }}</div>
        </div>

        <v-btn icon="mdi-qrcode" variant="text" @click.stop="qrDialog = true" />
        <v-icon icon="mdi-chevron-right" />
      </v-sheet>
    </div>

    <v-list bg-color="surface" class="mx-2 mb-2">
      <v-list-item @click="router.push({ name: 'search' })">
        <template #prepend><v-icon color="primary" icon="mdi-magnify" /></template>
        <v-list-item-title>{{ t('common.search') }}</v-list-item-title>
        <template #append><v-icon icon="mdi-chevron-right" /></template>
      </v-list-item>
    </v-list>

    <v-list bg-color="surface" class="mx-2 mb-2">
      <v-list-item @click="router.push({ name: 'favorites' })">
        <template #prepend><v-icon color="primary" icon="mdi-star-outline" /></template>
        <v-list-item-title>{{ t('me.favorites') }}</v-list-item-title>
        <template #append><v-icon icon="mdi-chevron-right" /></template>
      </v-list-item>

      <v-list-item @click="router.push({ name: 'moments' })">
        <template #prepend><v-icon color="primary" icon="mdi-camera-account" /></template>
        <v-list-item-title>{{ t('nav.moments') }}</v-list-item-title>
        <template #append><v-icon icon="mdi-chevron-right" /></template>
      </v-list-item>

    </v-list>

    <v-list bg-color="surface" class="mx-2 mb-2">
      <v-list-item>
        <template #prepend>
          <v-icon color="primary" :icon="theme.isDark ? 'mdi-weather-night' : 'mdi-white-balance-sunny'" />
        </template>
        <v-list-item-title>{{ t('appearance.quick') }}</v-list-item-title>
        <v-list-item-subtitle class="text-body-small">{{ t('login.mode.light') }} / {{ t('login.mode.dark') }}</v-list-item-subtitle>
        <template #append>
          <v-switch
            :model-value="theme.isDark"
            color="primary"
            density="compact"
            hide-details
            @update:model-value="(v: any) => theme.setMode(v ? 'dark' : 'light')"
          />
        </template>
      </v-list-item>

      <v-list-item @click="router.push({ name: 'settings' })">
        <template #prepend><v-icon color="primary" icon="mdi-cog-outline" /></template>
        <v-list-item-title>{{ t('settings.title') }}</v-list-item-title>
        <template #append><v-icon icon="mdi-chevron-right" /></template>
      </v-list-item>
    </v-list>

    <v-list v-if="isPageMode" bg-color="surface" class="mx-2 mb-4">
      <v-list-item @click="logoutDialog = true">
        <div class="text-body-large text-center text-error w-100">{{ t('settings.logout') }}</div>
      </v-list-item>
    </v-list>
    </div>

    <v-dialog v-model="qrDialog" max-width="340">
      <v-card class="text-center pa-5">
        <div class="text-title-large font-weight-medium mb-4">{{ t('me.qr.title') }}</div>

        <div class="d-flex flex-column align-center">
          <user-avatar class="mb-2" :nickname="auth.user?.nickname" :size="56" :src="auth.user?.avatar" />
          <div class="font-weight-medium mb-3">{{ auth.user?.nickname }}</div>

          <div class="wx-qr-box">
            <img v-if="myQr" :alt="t('me.qr.alt')" :src="myQr" height="200" width="200">
            <v-progress-circular v-else color="primary" indeterminate />
          </div>

          <div class="text-body-small text-medium-emphasis mt-3 wx-qr-hint">{{ t('me.qr.hint') }}</div>
        </div>

        <v-card-actions class="px-0 pb-0">
          <v-spacer />
          <v-btn color="primary" variant="text" @click="qrDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="logoutDialog" max-width="300">
      <v-card>
        <v-card-title class="text-body-large">{{ t('me.logout.confirm') }}</v-card-title>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="logoutDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="error" variant="flat" @click="logout">{{ t('me.logout.btn') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-sheet>
</template>

<script setup lang="ts">
  import QRCode from 'qrcode'
  import { ref, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import UserAvatar from '@/components/UserAvatar.vue'
  import { isPageMode } from '@/lib/device'
  import { t } from '@/lib/i18n'
  import { useAuthStore } from '@/stores/auth'
  import { useThemeStore } from '@/stores/theme'

  const router = useRouter()
  const auth = useAuthStore()
  const theme = useThemeStore()

  const qrDialog = ref(false)
  const logoutDialog = ref(false)
  const myQr = ref('')

  watch(qrDialog, v => {
    if (!v) return
    myQr.value = ''
    QRCode.toDataURL(`wxapp://user/${auth.user?.id}`, { width: 200, margin: 1 })
      .then(url => {
        myQr.value = url
      })
      .catch(() => {  })
  })

  async function logout () {
    logoutDialog.value = false

    try {
      (await import('@/lib/realtime')).stopRealtime()
    } catch {  }
    await auth.logout()
    router.replace({ name: 'login' })
  }
</script>

<style scoped>
.wx-qr-box {
  width: 220px;
  height: 220px;
  padding: 10px;
  box-sizing: border-box;
  display: flex;
  align-items: center;
  justify-content: center;
  background: #fff;
  border-radius: 10px;
}

.wx-qr-box img {
  display: block;
  width: 200px;
  height: 200px;
}

.wx-qr-hint {
  max-width: 240px;
  line-height: 1.5;
}
</style>
