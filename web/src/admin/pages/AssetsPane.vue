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

import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'
import SaveBar from '../components/SaveBar.vue'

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
  <div class="page">
    <PageHeader :title="t('assets.title')" />

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">
          {{ t('assets.slider.title') }}
          <span class="count-badge">{{ sliderTotal }}</span>
        </h2>
        <div class="card-head__actions">
          <v-btn variant="text" :loading="sliderLoading" @click="loadSlider">
            {{ t('common.refresh') }}
          </v-btn>
          <v-btn color="primary" :loading="sliderUploading" @click="onPickSliderFile">
            {{ t('assets.slider.upload') }}
          </v-btn>
          <input ref="sliderInput" type="file" accept="image/png" class="d-none" @change="onSliderFileChange" />
        </div>
      </div>
      <div class="card-body">
        <div v-if="sliderPages > 1" class="pager">
          <v-btn size="small" variant="text" :disabled="sliderPage <= 1" @click="prevPage">
            {{ t('assets.slider.prev') }}
          </v-btn>
          <span class="text-muted pager-info">{{ t('assets.slider.pageInfo', { page: sliderPage, pages: sliderPages }) }}</span>
          <v-btn size="small" variant="text" :disabled="sliderPage >= sliderPages" @click="nextPage">
            {{ t('assets.slider.next') }}
          </v-btn>
        </div>

        <div v-if="sliderLoading && sliderItems.length === 0" class="boot-block">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span>{{ t('common.loading') }}</span>
        </div>
        <EmptyState v-else-if="sliderItems.length === 0" icon="mdi-image-outline" :title="t('assets.slider.empty')" :hint="t('assets.slider.emptyHint')" />
        <div v-else class="asset-grid">
          <div v-for="item in sliderItems" :key="item.name" class="asset-card">
            <div class="asset-preview">
              <img v-if="previews[item.name]" :src="previews[item.name]" :alt="item.name" />
              <span v-else class="text-muted preview-placeholder">{{ t('assets.slider.previewLoading') }}</span>
            </div>
            <div class="asset-meta">
              <div class="asset-name" :title="item.name">{{ item.name }}</div>
              <div class="text-muted asset-sub">
                <span>{{ item.sizeKb }} {{ t('common.unitKb') }}</span>
                <span>·</span>
                <span>{{ formatTime(item.modifiedAt) }}</span>
              </div>
            </div>
            <div class="asset-actions">
              <v-btn size="small" variant="text" color="error" @click="askDeleteSlider(item)">
                {{ t('common.delete') }}
              </v-btn>
            </div>
          </div>
        </div>
      </div>
    </v-card>

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">{{ t('assets.login.title') }}</h2>
        <div class="card-head__actions">
          <v-btn variant="text" :loading="loginLoading" @click="loadLogin">
            {{ t('common.refresh') }}
          </v-btn>
        </div>
      </div>
      <div class="card-body">
        <div class="field-grid">
          <v-select v-model="loginForm.mode" :label="t('assets.login.mode')" :items="modeItems" item-title="title" item-value="value" />
          <v-text-field v-model="loginForm.rippleColor" :label="t('assets.login.rippleColor')" />
          <v-text-field v-model="loginForm.color" :label="t('assets.login.color')" />
          <v-select
            v-model="loginForm.image"
            :label="t('assets.login.image')"
            :placeholder="t('assets.login.imagePlaceholder')"
            :items="loginImages.map(i => i.name)"
            clearable
          />
        </div>

        <hr class="card-divider" />

        <h3 class="section-title">
          {{ t('assets.login.imageLibrary') }}
          <span class="count-badge">{{ loginImages.length }}</span>
        </h3>
        <div class="library-bar">
          <v-btn
            variant="outlined"
            size="small"
            :loading="loginUploading"
            @click="onPickLoginFile"
          >
            {{ t('assets.login.uploadImage') }}
          </v-btn>
          <input ref="loginInput" type="file" accept="image/png,image/jpeg,image/webp" class="d-none" @change="onLoginFileChange" />
        </div>

        <div class="table-wrap">
          <table class="admin-table">
            <thead>
              <tr>
                <th>{{ t('common.name') }}</th>
                <th>{{ t('common.size') }}</th>
                <th>{{ t('common.modifiedAt') }}</th>
                <th>{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="loginImages.length === 0" class="table-empty">
                <td colspan="4">
                  <EmptyState icon="mdi-image-multiple-outline" :title="t('assets.login.empty')" />
                </td>
              </tr>
              <tr v-for="item in loginImages" :key="item.name">
                <td class="cell-path mono" :data-label="t('common.name')">{{ item.name }}</td>
                <td class="cell-nowrap" :data-label="t('common.size')">{{ item.sizeKb }} {{ t('common.unitKb') }}</td>
                <td class="cell-nowrap mono" :data-label="t('common.modifiedAt')">{{ formatTime(item.modifiedAt) }}</td>
                <td class="cell-actions" :data-label="t('common.actions')">
                  <v-btn size="small" variant="text" color="error" @click="askDeleteLoginImage(item)">
                    {{ t('common.delete') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-dialog v-model="sliderDeleteOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('assets.slider.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('assets.slider.deleteConfirm', { name: sliderDeleteTarget?.name ?? '' }) }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="sliderUploading" @click="sliderDeleteOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn color="error" @click="submitDeleteSlider">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="loginDeleteOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('assets.login.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('assets.login.deleteConfirm', { name: loginDeleteTarget?.name ?? '' }) }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="loginUploading" @click="loginDeleteOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn color="error" @click="submitDeleteLoginImage">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <SaveBar
      :dirty="loginDirty"
      :saving="loginSaving"
      :disabled="!loginBooted || loginLoading"
      @save="saveLogin"
      @discard="discardLogin"
    />
  </div>
</template>

<style scoped>
.pager {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  margin-bottom: 12px;
}

.pager-info {
  font-size: 0.82rem;
}

.asset-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
  gap: 14px;
}

.asset-card {
  border: 1px solid rgba(var(--v-theme-border), 0.8);
  border-radius: 6px;
  overflow: hidden;
  background: rgb(var(--v-theme-surface));
}

.asset-preview {
  height: 96px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: rgb(var(--v-theme-surface-variant));
  overflow: hidden;
}

.asset-preview img {
  max-width: 100%;
  max-height: 100%;
  object-fit: contain;
}

.preview-placeholder {
  font-size: 0.78rem;
}

.asset-meta {
  padding: 10px 12px 2px;
}

.asset-name {
  font-size: 0.84rem;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.asset-sub {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
  margin-top: 3px;
  font-size: 0.76rem;
}

.asset-actions {
  display: flex;
  justify-content: flex-end;
  padding: 2px 8px 8px;
}

.library-bar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  justify-content: flex-end;
  margin-bottom: 12px;
}

@media (max-width: 600px) {
  .asset-grid {
    grid-template-columns: repeat(auto-fill, minmax(138px, 1fr));
    gap: 10px;
  }

  .asset-preview {
    height: 84px;
  }

  .asset-meta {
    padding: 8px 10px 2px;
  }

  .library-bar .v-btn {
    width: 100%;
  }
}
</style>
