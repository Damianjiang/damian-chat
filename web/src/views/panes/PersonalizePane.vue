<template>
  <v-sheet class="bg-background d-flex flex-column h-100 overflow-hidden" flat>
    <v-toolbar density="compact" flat border="b">
      <v-btn v-if="isMobile" icon="mdi-arrow-left" variant="text" @click="goBack" />
      <v-toolbar-title class="text-subtitle-1 font-weight-medium">{{ t('settings.personalize') }}</v-toolbar-title>
    </v-toolbar>

    <div class="flex-grow-1 overflow-y-auto pa-3">
      <v-list bg-color="surface" class="rounded-lg">
        <v-list-subheader>{{ t('personalize.appearance') }}</v-list-subheader>
        <v-list-item>
          <v-list-item-title>{{ t('login.personalize.theme') }}</v-list-item-title>
          <v-list-item-subtitle class="text-body-2">{{ t('personalize.theme.desc') }}</v-list-item-subtitle>
          <template #append>
            <div class="d-flex flex-wrap ga-2">
              <v-btn
                v-for="p in theme.presets"
                :key="p.id"
                icon
                size="small"
                :variant="p.id === theme.themeId ? 'flat' : 'outlined'"
                :style="{ background: p.primary }"
                :title="t('theme.' + p.id)"
                @click="theme.setTheme(p.id)"
              />
            </div>
          </template>
        </v-list-item>
        <v-list-item>
          <v-list-item-title>{{ t('login.personalize.dark') }}</v-list-item-title>
          <template #append>
            <v-btn-toggle
              :model-value="theme.mode"
              density="compact"
              mandatory
              @update:model-value="(v: any) => theme.setMode(v)"
            >
              <v-btn value="light">{{ t('login.mode.light') }}</v-btn>
              <v-btn value="dark">{{ t('login.mode.dark') }}</v-btn>
              <v-btn value="system">{{ t('login.mode.system') }}</v-btn>
            </v-btn-toggle>
          </template>
        </v-list-item>
        <v-list-item @click="openFontDialog">
          <v-list-item-title>{{ t('login.personalize.font') }}</v-list-item-title>
          <template #append>
            <div class="d-flex align-center ga-1" @click.stop>
              <span class="text-caption text-medium-emphasis">{{ fontLabels[fontLevel] }}</span>
              <v-btn icon="mdi-eye-outline" size="x-small" :title="t('personalize.fontPreview')" variant="text" @click="openFontDialog" />
            </div>
          </template>
        </v-list-item>
      </v-list>

      <v-card variant="outlined" rounded="lg" class="mt-3">
        <v-card-title class="text-subtitle-2 font-weight-medium">{{ t('personalize.glass') }}</v-card-title>
        <v-card-text>
          <v-switch
            v-model="glass.enabled"
            color="primary"
            density="compact"
            hide-details
            :label="t('personalize.glass.enable')"
          />
          <div class="text-caption text-medium-emphasis mb-3">{{ t('personalize.glass.enableDesc') }}</div>

          <div class="d-flex align-center justify-space-between">
            <span class="text-body-2">{{ t('personalize.glass.opacity') }}</span>
            <span class="text-caption text-medium-emphasis">{{ glass.alpha }}%</span>
          </div>
          <v-slider
            v-model="glass.alpha"
            color="primary"
            :disabled="!glass.enabled"
            hide-details
            :max="100"
            :min="30"
            :step="1"
            class="mb-1"
          />
          <div class="text-caption text-medium-emphasis mb-3">{{ t('personalize.glass.opacityDesc') }}</div>

          <div class="d-flex align-center justify-space-between">
            <span class="text-body-2">{{ t('personalize.glass.blur') }}</span>
            <span class="text-caption text-medium-emphasis">{{ glass.blur }}px</span>
          </div>
          <v-slider
            v-model="glass.blur"
            color="primary"
            :disabled="!glass.enabled"
            hide-details
            :max="30"
            :min="0"
            :step="1"
            class="mb-1"
          />
          <div class="text-caption text-medium-emphasis">{{ t('personalize.glass.blurDesc') }}</div>
        </v-card-text>
      </v-card>

      <v-card variant="outlined" rounded="lg" class="mt-3">
        <v-card-title class="text-subtitle-2 font-weight-medium">{{ t('personalize.bg.title') }}</v-card-title>
        <v-card-text>
          <div class="text-caption text-medium-emphasis mb-3">{{ t('personalize.bg.desc') }}</div>

          <v-img
            v-if="bgPreview"
            :alt="t('personalize.bg.title')"
            class="rounded-lg border mb-3"
            cover
            height="150"
            :src="bgPreview"
          />
          <div v-else class="d-flex align-center justify-center rounded-lg border text-caption text-medium-emphasis mb-3" style="height: 96px">
            {{ t('personalize.bg.none') }}
          </div>

          <div class="d-flex flex-wrap ga-2">
            <v-btn
              color="primary"
              :loading="bgWorking"
              prepend-icon="mdi-image-outline"
              variant="tonal"
              @click="pickBg"
            >{{ bgHas ? t('personalize.bg.change') : t('personalize.bg.upload') }}</v-btn>
            <v-btn
              v-if="bgHas"
              color="error"
              :disabled="bgWorking"
              prepend-icon="mdi-delete-outline"
              variant="text"
              @click="clearBg"
            >{{ t('personalize.bg.remove') }}</v-btn>
          </div>
          <div class="text-caption text-medium-emphasis mt-2">{{ t('personalize.bg.localOnly') }}</div>
        </v-card-text>
      </v-card>

      <div class="text-center text-caption text-medium-emphasis py-6">{{ t('personalize.localOnly') }}</div>
    </div>

    <input ref="bgInput" accept="image/*" class="d-none" type="file" @change="onBgPicked">

    <v-snackbar v-model="snack" :color="snackColor" :timeout="2200">{{ snackMsg }}</v-snackbar>

    <v-dialog v-model="fontDialog" max-width="460">
      <v-card>
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('login.personalize.font') }}</v-card-title>
        <v-card-text>
          <div class="d-flex flex-wrap ga-2 mb-4">
            <v-btn
              v-for="(f, i) in fontLabels"
              :key="i"
              size="small"
              :variant="i === fontDraft ? 'flat' : 'outlined'"
              :color="i === fontDraft ? 'primary' : undefined"
              @click="previewFont(i)"
            >{{ f }}</v-btn>
          </div>
          <v-sheet color="surface-variant" rounded="lg" class="pa-3">
            <div class="text-caption text-medium-emphasis mb-1">{{ t('personalize.font.preview', { n: fontLabels[fontDraft]! }) }}</div>
            <div :style="{ fontSize: fontPreviewPx + 'px', lineHeight: 1.5 }">
              <p class="font-weight-medium mb-1">{{ t('personalize.font.sampleTitle') }}</p>
              <p>{{ t('personalize.font.sampleBody') }}</p>
              <p class="text-medium-emphasis">{{ t('personalize.font.sampleSecondary') }}</p>
            </div>
          </v-sheet>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="fontDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" variant="flat" @click="applyFontDraft">{{ t('personalize.apply') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-sheet>
</template>

<script setup lang="ts">
  import { computed, onMounted, ref, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import { isPageMode } from '@/lib/device'
  import { t } from '@/lib/i18n'
  import {
    FONT_LABELS,
    FONT_SCALES,
    ensureUserBgUrl,
    getFontLevel,
    getGlassSettings,
    hasUserBg,
    removeUserBg,
    saveFontLevel,
    saveGlassSettings,
    setUserBg,
  } from '@/lib/personalize'
  import { useThemeStore } from '@/stores/theme'

  const router = useRouter()
  const theme = useThemeStore()
  const isMobile = isPageMode

  const snack = ref(false)
  const snackMsg = ref('')
  const snackColor = ref<'success' | 'error'>('success')
  function toast (m: string, err = false) { snackMsg.value = m; snackColor.value = err ? 'error' : 'success'; snack.value = true }

  function goBack () {
    const state = window.history.state as { back?: unknown } | null
    if (state && typeof state.back === 'string' && state.back) {
      router.back()
      return
    }
    router.push({ name: 'settings' })
  }

  const fontLabels = computed(() => FONT_LABELS.map(k => t(k)))
  const fontScales = FONT_SCALES
  const fontLevel = ref(getFontLevel())

  const fontDialog = ref(false)
  const fontDraft = ref(0)
  const fontPreviewPx = computed(() => (16 * (fontScales[fontDraft.value] ?? 1)).toFixed(1))

  function openFontDialog () {
    fontDraft.value = fontLevel.value
    fontDialog.value = true
  }

  function previewFont (level: number) {
    fontDraft.value = level
  }

  function applyFontDraft () {
    fontLevel.value = fontDraft.value
    saveFontLevel(fontDraft.value)
    fontDialog.value = false
    toast(t('personalize.font.saved', { n: fontLabels.value[fontDraft.value]! }))
  }

  const glass = ref(getGlassSettings())

  watch(glass, v => {
    saveGlassSettings(v)
  }, { deep: true })

  const bgInput = ref<HTMLInputElement | null>(null)
  const bgPreview = ref('')
  const bgHas = ref(false)
  const bgWorking = ref(false)

  function pickBg () {
    if (bgWorking.value) return
    bgInput.value?.click()
  }

  async function onBgPicked (e: Event) {
    const input = e.target as HTMLInputElement
    const file = input.files?.[0]
    if (!file) return
    bgWorking.value = true
    try {
      const res = await setUserBg(file)
      if (res.ok) {
        bgHas.value = true
        bgPreview.value = await ensureUserBgUrl()
        toast(t('personalize.bg.saved'))
      } else {
        toast(res.error || t('personalize.bg.processFail'), true)
      }
    } finally {
      bgWorking.value = false
      input.value = ''
    }
  }

  async function clearBg () {
    if (bgWorking.value) return
    bgWorking.value = true
    try {
      await removeUserBg()
      bgPreview.value = ''
      bgHas.value = false
      toast(t('personalize.bg.removed'))
    } finally {
      bgWorking.value = false
    }
  }

  onMounted(async () => {
    fontLevel.value = getFontLevel()
    glass.value = getGlassSettings()
    try {
      bgHas.value = await hasUserBg()
      if (bgHas.value) bgPreview.value = await ensureUserBgUrl()
    } catch {  }
  })
</script>
