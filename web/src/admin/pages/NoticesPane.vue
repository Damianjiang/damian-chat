<script setup lang="ts">

import { computed, onMounted, ref } from 'vue'

import { createNotice, deleteNotice, getNotices, getWelcomeNotice, recallNotice, saveWelcomeNotice, updateNotice, type SystemNoticeItem } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'


const loading = ref(false)
const publishing = ref(false)
const welcomeEnabled = ref(false)
const welcomeContent = ref('')
const welcomeLoading = ref(false)
const welcomeSaving = ref(false)
const canSaveWelcome = computed(() => !welcomeEnabled.value || welcomeContent.value.trim().length > 0)
const deleting = ref(false)
const updating = ref(false)
const recalling = ref(false)
const items = ref<SystemNoticeItem[]>([])
const content = ref('')

const canPublish = computed(() => content.value.trim().length > 0 && content.value.trim().length <= 2000)

const confirmOpen = ref(false)
const confirmTarget = ref<SystemNoticeItem | null>(null)

const editOpen = ref(false)
const editTarget = ref<SystemNoticeItem | null>(null)
const editContent = ref('')
const canSaveEdit = computed(() => editContent.value.trim().length > 0 && editContent.value.trim().length <= 2000)

const recallOpen = ref(false)
const recallTarget = ref<SystemNoticeItem | null>(null)

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getNotices(200)
    items.value = res.items
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function loadWelcome (): Promise<void> {
  welcomeLoading.value = true
  try {
    const res = await getWelcomeNotice()
    welcomeEnabled.value = !!res.enabled
    welcomeContent.value = res.content || ''
  } catch (err) {
    toastError(err)
  } finally {
    welcomeLoading.value = false
  }
}

async function saveWelcome (): Promise<void> {
  if (welcomeSaving.value) return
  const text = welcomeContent.value.trim()
  if (welcomeEnabled.value && !text) {
    showToast(t('notices.welcomeRequired'), 'warning')
    return
  }
  welcomeSaving.value = true
  try {
    const res = await saveWelcomeNotice(welcomeEnabled.value, text)
    if (res.ok) {
      welcomeEnabled.value = !!res.enabled
      welcomeContent.value = res.content || ''
      showToast(t('notices.welcomeSaved'), 'success')
    } else {
      showToast(res.error || t('notices.welcomeSaved'), 'error')
    }
  } catch (err) {
    toastError(err)
  } finally {
    welcomeSaving.value = false
  }
}

async function publish (): Promise<void> {
  if (publishing.value) return
  const text = content.value.trim()
  if (!text) {
    showToast(t('notices.contentRequired'), 'warning')
    return
  }
  if (text.length > 2000) {
    showToast(t('notices.contentTooLong'), 'warning')
    return
  }
  publishing.value = true
  try {
    const res = await createNotice(text)
    if (res.ok) {
      showToast(t('notices.published'), 'success')
      content.value = ''
      await load()
    }
  } catch (err) {
    toastError(err)
  } finally {
    publishing.value = false
  }
}

function openEdit (item: SystemNoticeItem): void {
  editTarget.value = item
  editContent.value = item.content
  editOpen.value = true
}

async function submitEdit (): Promise<void> {
  if (!editTarget.value || updating.value) return
  const text = editContent.value.trim()
  if (!text) {
    showToast(t('notices.contentRequired'), 'warning')
    return
  }
  if (text.length > 2000) {
    showToast(t('notices.contentTooLong'), 'warning')
    return
  }
  updating.value = true
  try {
    const res = await updateNotice(editTarget.value.id, text)
    if (res.ok) {
      showToast(t('notices.updated'), 'success')
      editOpen.value = false
      await load()
    } else {
      showToast(res.error || t('notices.updateFailed'), 'error')
    }
  } catch (err) {
    toastError(err)
  } finally {
    updating.value = false
  }
}

function askRecall (item: SystemNoticeItem): void {
  recallTarget.value = item
  recallOpen.value = true
}

async function submitRecall (): Promise<void> {
  if (!recallTarget.value || recalling.value) return
  recalling.value = true
  try {
    const res = await recallNotice(recallTarget.value.id)
    if (res.ok) {
      showToast(t('notices.recalled'), 'success')
      recallOpen.value = false
      await load()
    } else {
      showToast(res.error || t('notices.recallFailed'), 'error')
    }
  } catch (err) {
    toastError(err)
  } finally {
    recalling.value = false
  }
}

function askDelete (item: SystemNoticeItem): void {
  confirmTarget.value = item
  confirmOpen.value = true
}

async function submitDelete (): Promise<void> {
  if (!confirmTarget.value) return
  deleting.value = true
  try {
    const res = await deleteNotice(confirmTarget.value.id)
    if (res.ok) {
      showToast(t('notices.deleted'), 'success')
      confirmOpen.value = false
      await load()
    } else {
      showToast(res.error || t('notices.deleteFailed'), 'error')
    }
  } catch (err) {
    toastError(err)
  } finally {
    deleting.value = false
  }
}

onMounted(() => { void load(); void loadWelcome() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('notices.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('notices.welcomeTitle') }}</v-card-title>
      <v-card-text>
        <div class="text-body-2 text-medium-emphasis mb-3">{{ t('notices.welcomeHint') }}</div>
        <v-switch
          v-model="welcomeEnabled"
          color="primary"
          density="compact"
          hide-details
          :label="t('notices.welcomeEnable')"
          class="mb-3"
          :disabled="welcomeLoading"
        />
        <v-textarea
          v-model="welcomeContent"
          :label="t('notices.welcomeLabel')"
          :placeholder="t('notices.welcomePlaceholder')"
          rows="3"
          auto-grow
          maxlength="2000"
          counter="2000"
          hide-details="auto"
          class="mb-3"
          :disabled="welcomeLoading"
        />
        <v-btn color="primary" variant="flat" :disabled="!canSaveWelcome" :loading="welcomeSaving" @click="saveWelcome">
          {{ welcomeSaving ? t('notices.welcomeSaving') : t('notices.welcomeSave') }}
        </v-btn>
      </v-card-text>
    </v-card>

    <v-card variant="flat" class="mb-4">
      <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('notices.composeTitle') }}</v-card-title>
      <v-card-text>
        <v-textarea
          v-model="content"
          :label="t('notices.composeLabel')"
          :placeholder="t('notices.composePlaceholder')"
          rows="4"
          auto-grow
          maxlength="2000"
          counter="2000"
          hide-details="auto"
          class="mb-3"
        />
        <v-btn color="primary" variant="flat" :disabled="!canPublish" :loading="publishing" @click="publish">
          {{ publishing ? t('notices.publishing') : t('notices.publish') }}
        </v-btn>
      </v-card-text>
    </v-card>

    <v-card variant="flat">
      <v-card-title class="d-flex align-center ga-2 text-subtitle-1 font-weight-medium">
        {{ t('notices.listTitle') }}
        <v-chip size="x-small" variant="tonal" color="primary">{{ items.length }}</v-chip>
      </v-card-title>
      <v-card-text>
        <div v-if="loading && items.length === 0" class="d-flex flex-column align-center justify-center ga-3 py-12">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
        </div>
        <v-empty-state
          v-else-if="items.length === 0"
          class="py-8"
          icon="mdi-bullhorn"
          :title="t('notices.empty')"
          :text="t('notices.emptyHint')"
        />
        <v-table v-else hover density="comfortable" class="text-body-2">
          <thead>
            <tr>
              <th>{{ t('notices.col.time') }}</th>
              <th>{{ t('notices.col.publisher') }}</th>
              <th>{{ t('notices.col.content') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="n in items" :key="n.id">
              <td class="text-no-wrap">{{ formatTime(n.ts) }}</td>
              <td class="text-no-wrap">{{ n.publisher || t('common.dash') }}</td>
              <td style="white-space: pre-wrap">
                <v-chip v-if="n.recalled" size="small" color="warning" variant="tonal" class="mr-2">{{ t('notices.recalledBadge') }}</v-chip>
                <span :class="{ 'text-medium-emphasis text-decoration-line-through': n.recalled }">{{ n.content }}</span>
              </td>
              <td class="text-no-wrap">
                <v-btn size="small" variant="text" color="primary" :disabled="!!n.recalled" @click="openEdit(n)">{{ t('notices.edit') }}</v-btn>
                <v-btn size="small" variant="text" color="warning" :disabled="!!n.recalled" @click="askRecall(n)">{{ t('notices.recall') }}</v-btn>
                <v-btn size="small" variant="text" color="error" @click="askDelete(n)">{{ t('common.delete') }}</v-btn>
              </td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
    </v-card>

    <v-dialog v-model="editOpen" max-width="560">
      <v-card>
        <v-card-title class="text-h6">{{ t('notices.editTitle') }}</v-card-title>
        <v-card-text>
          <v-textarea
            v-model="editContent"
            :label="t('notices.composeLabel')"
            :placeholder="t('notices.composePlaceholder')"
            rows="5"
            auto-grow
            maxlength="2000"
            counter="2000"
            hide-details="auto"
          />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="updating" @click="editOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="primary" variant="flat" :disabled="!canSaveEdit" :loading="updating" @click="submitEdit">
            {{ updating ? t('notices.editing') : t('notices.saveEdit') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="recallOpen" max-width="440">
      <v-card>
        <v-card-title class="text-h6">{{ t('notices.recallConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('notices.recallConfirm') }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="recalling" @click="recallOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="warning" variant="flat" :loading="recalling" @click="submitRecall">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="confirmOpen" max-width="440">
      <v-card>
        <v-card-title class="text-h6">{{ t('notices.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('notices.deleteConfirm') }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="deleting" @click="confirmOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="error" variant="flat" :loading="deleting" @click="submitDelete">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>