<script setup lang="ts">

import { onMounted, ref } from 'vue'

import { deleteFeedback, getFeedback, type FeedbackItem } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'


const loading = ref(false)
const deleting = ref(false)
const items = ref<FeedbackItem[]>([])

const confirmOpen = ref(false)
const confirmTarget = ref<FeedbackItem | null>(null)

async function load (): Promise<void> {
  loading.value = true
  try {
    const res = await getFeedback(200)
    items.value = res.items
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

function askDelete (item: FeedbackItem): void {
  confirmTarget.value = item
  confirmOpen.value = true
}

async function submitDelete (): Promise<void> {
  if (!confirmTarget.value) return
  deleting.value = true
  try {
    const res = await deleteFeedback(confirmTarget.value.id)
    if (res.ok) {
      showToast(t('feedback.deleteDone'), 'success')
      confirmOpen.value = false
      await load()
    } else {
      showToast(res.error || t('feedback.deleteFailed'), 'error')
    }
  } catch (err) {
    toastError(err)
  } finally {
    deleting.value = false
  }
}

onMounted(() => { void load() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('feedback.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

    <v-card variant="flat">
      <v-card-text>
        <div v-if="loading && items.length === 0" class="d-flex flex-column align-center justify-center ga-3 py-12">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
        </div>
        <v-empty-state
          v-else-if="items.length === 0"
          class="py-8"
          icon="mdi-comment-question-outline"
          :title="t('feedback.empty')"
          :text="t('feedback.emptyHint')"
        />
        <v-table v-else hover density="comfortable" class="text-body-2">
          <thead>
            <tr>
              <th>{{ t('common.time') }}</th>
              <th>{{ t('common.name') }}</th>
              <th>{{ t('feedback.col.nickname') }}</th>
              <th>{{ t('feedback.col.body') }}</th>
              <th>{{ t('feedback.col.client') }}</th>
              <th>{{ t('common.actions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="f in items" :key="f.id">
              <td class="text-no-wrap">{{ formatTime(f.ts) }}</td>
              <td class="text-no-wrap">{{ f.user || t('common.dash') }}</td>
              <td>{{ f.nickname || t('common.dash') }}</td>
              <td style="white-space: pre-wrap; line-height: 1.55">{{ f.body }}</td>
              <td class="text-no-wrap text-medium-emphasis text-caption">{{ f.client || t('common.dash') }}</td>
              <td class="text-no-wrap">
                <v-btn size="small" variant="text" color="error" @click="askDelete(f)">{{ t('common.delete') }}</v-btn>
              </td>
            </tr>
          </tbody>
        </v-table>
      </v-card-text>
    </v-card>

    <v-dialog v-model="confirmOpen" max-width="440">
      <v-card>
        <v-card-title class="text-h6">{{ t('feedback.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('feedback.deleteConfirm') }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="deleting" @click="confirmOpen = false">{{ t('common.cancel') }}</v-btn>
          <v-spacer />
          <v-btn color="error" variant="flat" :loading="deleting" @click="submitDelete">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>