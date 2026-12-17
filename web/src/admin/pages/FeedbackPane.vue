<script setup lang="ts">

import { onMounted, ref } from 'vue'

import { deleteFeedback, getFeedback, type FeedbackItem } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'

import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'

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
  <div class="page">
    <PageHeader :title="t('feedback.title')">
      <template #actions>
        <v-btn variant="text" :loading="loading" @click="load">
          {{ t('common.refresh') }}
        </v-btn>
      </template>
    </PageHeader>

    <v-card class="surface-card">
      <div class="card-body">
        <div v-if="loading && items.length === 0" class="boot-block">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span>{{ t('common.loading') }}</span>
        </div>
        <EmptyState v-else-if="items.length === 0" icon="mdi-comment-question-outline" :title="t('feedback.empty')" :hint="t('feedback.emptyHint')" />
        <div v-else class="table-wrap">
          <table class="admin-table admin-table--wide">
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
                <td class="cell-nowrap mono" :data-label="t('common.time')">{{ formatTime(f.ts) }}</td>
                <td class="cell-nowrap mono" :data-label="t('common.name')">{{ f.user || t('common.dash') }}</td>
                <td :data-label="t('feedback.col.nickname')">{{ f.nickname || t('common.dash') }}</td>
                <td class="cell-wrap feedback-body" :data-label="t('feedback.col.body')">{{ f.body }}</td>
                <td class="cell-nowrap text-muted feedback-client" :data-label="t('feedback.col.client')">{{ f.client || t('common.dash') }}</td>
                <td class="cell-actions" :data-label="t('common.actions')">
                  <v-btn size="small" variant="text" color="error" @click="askDelete(f)">
                    {{ t('common.delete') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-dialog v-model="confirmOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('feedback.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('feedback.deleteConfirm') }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="deleting" @click="confirmOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn color="error" :loading="deleting" @click="submitDelete">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </div>
</template>

<style scoped>
.feedback-body {
  white-space: pre-wrap;
  line-height: 1.55;
}

.feedback-client {
  font-size: 0.78rem;
}
</style>
