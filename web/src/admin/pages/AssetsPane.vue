<script setup lang="ts">

import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'

import {
  deleteLoginBgImage,
  deleteSliderBackground,
  fetchSliderPreview,
  getLoginBg,
  getLoginBgImages,
  getSliderBackgrounds,
  putLoginBg,
  uploadLoginBgImage,
  uploadSliderBackground,
  type AssetItem,
  type LoginBg,
} from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'


const sliderLoading = ref(false)
const sliderUploading = ref(false)
const sliderPage = ref(1)
const sliderPageSize = 10
const sliderTotal = ref(0)
const sliderPages = ref(1)
const sliderItems = ref<AssetItem[]>([])
const sliderInput = ref<HTMLInputElement | null>(null)
const previews = reactive<Record<string, string>>({})
const previewRevokes: Record<string, () => void> = {}

function revokePreviews (): void {
  for (const revoke of Object.values(previewRevokes)) revoke()
  Object.keys(previewRevokes).forEach(k => delete previewRevokes[k])
  for (const url of Object.values(previews)) URL.revokeObjectURL(url)
  Object.keys(previews).forEach(k => delete previews[k])
}

async function loadSlider (): Promise<void> {
  sliderLoading.value = true
  try {
    const res = await getSliderBackgrounds(sliderPage.value, sliderPageSize)
    sliderItems.value = res.items
    sliderTotal.value = res.total
    sliderPages.value = res.pages
    sliderPage.value = res.page
    revokePreviews()
    for (const item of res.items) {
      void ensurePreview(item.name)
    }
  } catch (err) {
    toastError(err)
  } finally {
    sliderLoading.value = false
  }
}

async function ensurePreview (name: string): Promise<void> {
  if (previews[name]) return
  try {
    const { url, revoke } = await fetchSliderPreview(name)
    previews[name] = url
    previewRevokes[name] = revoke
  } catch {

  }
}

function onPickSliderFile (): void {
  sliderInput.value?.click()
}

async function onSliderFileChange (e: Event): Promise<void> {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  sliderUploading.value = true
  try {
    await uploadSliderBackground(file)
    showToast(t('assets.slider.uploadDone'), 'success')
    await loadSlider()
  } catch (err) {
    toastError(err)
  } finally {
    sliderUploading.value = false
  }
}

function prevPage (): void {
  if (sliderPage.value > 1) {
    sliderPage.value--
    void loadSlider()
  }
}

function nextPage (): void {
  if (sliderPage.value < sliderPages.value) {
    sliderPage.value++
    void loadSlider()
  }
}

const sliderDeleteOpen = ref(false)
const sliderDeleteTarget = ref<AssetItem | null>(null)

function askDeleteSlider (item: AssetItem): void {
  sliderDeleteTarget.value = item
  sliderDeleteOpen.value = true
}

async function submitDeleteSlider (): Promise<void> {
  if (!sliderDeleteTarget.value) return
  try {
    await deleteSliderBackground(sliderDeleteTarget.value.name)
    showToast(t('assets.deleteDone'), 'success')
    sliderDeleteOpen.value = false
    await loadSlider()
  } catch (err) {
    toastError(err)
  }
}

const loginLoading = ref(false)
const loginSaving = ref(false)
const loginUploading = ref(false)
const loginImages = ref<AssetItem[]>([])
const loginInput = ref<HTMLInputElement | null>(null)
const loginForm = reactive<LoginBg>({ mode: 'ripple', rippleColor: '#2f6fed', color: '#2f6fed', image: '' })
const loginBooted = ref(false)
const loginSaved = ref<LoginBg | null>(null)
const loginSnapshot = ref('')

function serializeLogin (): string {
  return JSON.stringify({
    mode: loginForm.mode,
    rippleColor: loginForm.rippleColor,
    color: loginForm.color,
    image: loginForm.image,
  })
}

const loginDirty = computed(() => loginBooted.value && serializeLogin() !== loginSnapshot.value)

function discardLogin (): void {
  if (loginSaved.value) Object.assign(loginForm, loginSaved.value)
}

const modeItems = computed(() => [
  { value: 'ripple', title: t('assets.login.mode.ripple') },
  { value: 'color', title: t('assets.login.mode.color') },
  { value: 'image', title: t('assets.login.mode.image') },
])

async function loadLogin (): Promise<void> {
  loginLoading.value = true
  try {
    const [cfg, imgs] = await Promise.all([getLoginBg(), getLoginBgImages()])
    loginSaved.value = cfg
    Object.assign(loginForm, cfg)
    loginImages.value = imgs.items
    loginBooted.value = true
    loginSnapshot.value = serializeLogin()
  } catch (err) {
    toastError(err)
  } finally {
    loginLoading.value = false
  }
}

async function saveLogin (): Promise<void> {
  loginSaving.value = true
  try {
    const updated = await putLoginBg({
      mode: loginForm.mode,
      rippleColor: loginForm.rippleColor,
      color: loginForm.color,
      image: loginForm.image,
    })
    loginSaved.value = updated
    Object.assign(loginForm, updated)
    showToast(t('assets.login.saveDone'), 'success')
  } catch (err) {
    toastError(err)
  } finally {
    loginSaving.value = false
  }
}

function onPickLoginFile (): void {
  loginInput.value?.click()
}

async function onLoginFileChange (e: Event): Promise<void> {
  const file = (e.target as HTMLInputElement).files?.[0]
  ;(e.target as HTMLInputElement).value = ''
  if (!file) return
  loginUploading.value = true
  try {
    await uploadLoginBgImage(file)
    showToast(t('assets.login.uploadDone'), 'success')
    await loadLogin()
  } catch (err) {
    toastError(err)
  } finally {
    loginUploading.value = false
  }
}

const loginDeleteOpen = ref(false)
const loginDeleteTarget = ref<AssetItem | null>(null)

function askDeleteLoginImage (item: AssetItem): void {
  loginDeleteTarget.value = item
  loginDeleteOpen.value = true
}

async function submitDeleteLoginImage (): Promise<void> {
  if (!loginDeleteTarget.value) return
  try {
    await deleteLoginBgImage(loginDeleteTarget.value.name)
    showToast(t('assets.deleteDone'), 'success')
    loginDeleteOpen.value = false
    await loadLogin()
  } catch (err) {
    toastError(err)
  }
}

onMounted(() => {
  void loadSlider()
  void loadLogin()
})

onBeforeUnmount(revokePreviews)
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('assets.title') }}</h1>
    </div>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="d-flex flex-wrap align-center ga-2">
        <span class="text-subtitle-1 font-weight-medium">{{ t('assets.slider.title') }}</span>
        <v-chip size="x-small" variant="tonal" color="primary">{{ sliderTotal }}</v-chip>
        <v-spacer />
        <div class="d-flex flex-wrap ga-2">
          <v-btn variant="text" :loading="sliderLoading" @click="loadSlider">{{ t('common.refresh') }}</v-btn>
          <v-btn color="primary" variant="flat" :loading="sliderUploading" @click="onPickSliderFile">{{ t('assets.slider.upload') }}</v-btn>
          <input ref="sliderInput" type="file" accept="image/png" class="d-none" @change="onSliderFileChange" />
        </div>
      </v-card-title>
      <v-card-text>
        <div v-if="sliderPages > 1" class="d-flex align-center justify-center ga-2 mb-4">
          <v-btn size="small" variant="text" :disabled="sliderPage <= 1" @click="prevPage">{{ t('assets.slider.prev') }}</v-btn>
          <span class="text-body-2 text-medium-emphasis">{{ t('assets.slider.pageInfo', { page: sliderPage, pages: sliderPages }) }}</span>
          <v-btn size="small" variant="text" :disabled="sliderPage >= sliderPages" @click="nextPage">{{ t('assets.slider.next') }}</v-btn>
        </div>

        <div v-if="sliderLoading && sliderItems.length === 0" class="d-flex flex-column align-center justify-center ga-3 py-12">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
        </div>
        <v-empty-state
          v-else-if="sliderItems.length === 0"
          class="py-8"
          icon="mdi-image-outline"
          :title="t('assets.slider.empty')"
          :text="t('assets.slider.emptyHint')"
        />
        <v-row v-else dense>
          <v-col v-for="item in sliderItems" :key="item.name" cols="12" sm="6" md="4" lg="3">
            <v-card variant="flat" rounded="lg">
              <v-img v-if="previews[item.name]" :src="previews[item.name]" :alt="item.name" height="140" cover />
              <v-sheet v-else color="surface-variant" height="140" class="d-flex align-center justify-center">
                <span class="text-caption text-medium-emphasis">{{ t('assets.slider.previewLoading') }}</span>
              </v-sheet>
              <v-card-text class="pb-1">
                <div class="text-body-2 text-truncate" :title="item.name">{{ item.name }}</div>
                <div class="text-caption text-medium-emphasis">{{ item.sizeKb }} {{ t('common.unitKb') }} · {{ formatTime(item.modifiedAt) }}</div>
              </v-card-text>
              <v-card-actions>
                <v-spacer />
                <v-btn size="small" variant="text" color="error" @click="askDeleteSlider(item)">{{ t('common.delete') }}</v-btn>
              </v-card-actions>
            </v-card>
          </v-col>
        </v-row>
      </v-card-text>
    </v-card>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="d-flex flex-wrap align-center ga-2">
        <span class="text-subtitle-1 font-weight-medium">{{ t('assets.login.title') }}</span>
        <v-spacer />
        <v-btn variant="text" :loading="loginLoading" @click="loadLogin">{{ t('common.refresh') }}</v-btn>
      </v-card-title>
      <v-card-text>
        <v-row dense>
          <v-col cols="12" md="6"><v-select v-model="loginForm.mode" :label="t('assets.login.mode')" :items="modeItems" item-title="title" item-value="value" /></v-col>
          <v-col cols="12" md="6"><v-text-field v-model="loginForm.rippleColor" :label="t('assets.login.rippleColor')" /></v-col>
          <v-col cols="12" md="6"><v-text-field v-model="loginForm.color" :label="t('assets.login.color')" /></v-col>
          <v-col cols="12" md="6"><v-select v-model="loginForm.image" :label="t('assets.login.image')" :placeholder="t('assets.login.imagePlaceholder')" :items="loginImages.map(i => i.name)" clearable /></v-col>
        </v-row>

        <v-divider class="my-4" />

        <div class="d-flex flex-wrap align-center ga-2 mb-3">
          <span class="text-subtitle-1 font-weight-medium">{{ t('assets.login.imageLibrary') }}</span>
          <v-chip size="x-small" variant="tonal" color="primary">{{ loginImages.length }}</v-chip>
          <v-spacer />
          <v-btn variant="tonal" size="small" :loading="loginUploading" @click="onPickLoginFile">{{ t('assets.login.uploadImage') }}</v-btn>
          <input ref="loginInput" type="file" accept="image/png,image/jpeg,image/webp" class="d-none" @change="onLoginFileChange" />
        </div>

        <v-empty-state v-if="loginImages.length === 0" class="py-8" icon="mdi-image-multiple-outline" :title="t('assets.login.empty')" />
        <v-table v-else hover density="comfortable" class="text-body-2">
          <thead>
            <tr>
              <th>{{ t('common.name') }}</th>
              <th>{{ t('common.size') }}</th>
              <th>{{ t('common.modifiedAt') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in loginImages" :key="item.name">
              <td>{{ item.name }}</td>
              <td class="text-no-wrap">{{ item.sizeKb }} {{ t('common.unitKb') }}</td>
              <td class="text-no-wrap">{{ formatTime(item.modifiedAt) }}</td>
              <td class="text-no-wrap">
                <v-btn size="small" variant="text" color="error" @click="askDeleteLoginImage(item)">{{ t('common.delete') }}</v-btn>
              </td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
    </v-card>

    <v-dialog v-model="sliderDeleteOpen" max-width="440">
      <v-card>
        <v-card-title class="text-h6">{{ t('assets.slider.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('assets.slider.deleteConfirm', { name: sliderDeleteTarget?.name ?? '' }) }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="sliderUploading" @click="sliderDeleteOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="error" variant="flat" @click="submitDeleteSlider">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="loginDeleteOpen" max-width="440">
      <v-card>
        <v-card-title class="text-h6">{{ t('assets.login.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('assets.login.deleteConfirm', { name: loginDeleteTarget?.name ?? '' }) }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="loginUploading" @click="loginDeleteOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="error" variant="flat" @click="submitDeleteLoginImage">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-sheet color="surface-variant" rounded="lg" class="d-flex flex-wrap align-center ga-3 pa-3">
      <v-chip :color="loginDirty ? 'warning' : undefined" :variant="loginDirty ? 'tonal' : 'text'" size="small">
        {{ loginDirty ? t('common.saveBar.dirty') : t('common.saveBar.clean') }}
      </v-chip>
      <v-spacer />
      <v-btn v-if="loginDirty" variant="text" :disabled="loginSaving" @click="discardLogin">{{ t('common.saveBar.discard') }}</v-btn>
      <v-btn color="primary" variant="flat" :loading="loginSaving" :disabled="!loginBooted || loginLoading || (!loginDirty && !loginSaving)" @click="saveLogin">
        {{ loginSaving ? t('common.saveBar.saving') : t('common.saveBar.save') }}
      </v-btn>
    </v-sheet>
  </div>
</template>