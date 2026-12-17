<script setup lang="ts">

import { computed, onMounted, ref } from 'vue'

import { createNotice, deleteNotice, getNotices, recallNotice, updateNotice, type SystemNoticeItem } from '../api'
import { formatTime } from '../format'
import { showToast, toastError } from '../toast'
import { t } from '../i18n'

import PageHeader from '../components/PageHeader.vue'
import EmptyState from '../components/EmptyState.vue'

const loading = ref(false)
const publishing = ref(false)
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

onMounted(() => { void load() })
</script>

<template>
  <div class="page">
    <PageHeader :title="t('notices.title')">
      <template #actions>
        <v-btn variant="text" :loading="loading" @click="load">
          {{ t('common.refresh') }}
        </v-btn>
      </template>
    </PageHeader>

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">{{ t('notices.composeTitle') }}</h2>
      </div>
      <div class="card-body">
        <v-textarea
          v-model="content"
          :label="t('notices.composeLabel')"
          :placeholder="t('notices.composePlaceholder')"
          variant="outlined"
          rows="4"
          auto-grow
          maxlength="2000"
          counter="2000"
          hide-details="auto"
          class="mb-3"
        />
        <div class="notices-publish-row">
          <v-btn
            color="primary"
            variant="flat"
            :disabled="!canPublish"
            :loading="publishing"
            @click="publish"
          >
            {{ publishing ? t('notices.publishing') : t('notices.publish') }}
          </v-btn>
        </div>
      </div>
    </v-card>

    <v-card class="surface-card">
      <div class="card-head">
        <h2 class="card-head__title">
          {{ t('notices.listTitle') }}
          <span class="count-badge">{{ items.length }}</span>
        </h2>
      </div>
      <div class="card-body">
        <div v-if="loading && items.length === 0" class="boot-block">
          <v-progress-circular indeterminate color="primary" size="34" width="3" />
          <span>{{ t('common.loading') }}</span>
        </div>
        <EmptyState v-else-if="items.length === 0" icon="mdi-bullhorn" :title="t('notices.empty')" :hint="t('notices.emptyHint')" />
        <div v-else class="table-wrap">
          <table class="admin-table admin-table--wide">
            <thead>
              <tr>
                <th>{{ t('notices.col.time') }}</th>
                <th>{{ t('notices.col.publisher') }}</th>
                <th>{{ t('notices.col.content') }}</th>
                <th>{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="n in items" :key="n.id" :class="{ 'notice-row--recalled': n.recalled }">
                <td class="cell-nowrap mono" :data-label="t('notices.col.time')">{{ formatTime(n.ts) }}</td>
                <td class="cell-nowrap" :data-label="t('notices.col.publisher')">{{ n.publisher || t('common.dash') }}</td>
                <td class="cell-wrap notice-body" :data-label="t('notices.col.content')">
                  <span v-if="n.recalled" class="notice-recalled-badge">{{ t('notices.recalledBadge') }}</span>
                  <span :class="{ 'notice-recalled-text': n.recalled }">{{ n.content }}</span>
                </td>
                <td class="cell-actions" :data-label="t('common.actions')">
                  <v-btn
                    size="small"
                    variant="text"
                    color="primary"
                    :disabled="!!n.recalled"
                    @click="openEdit(n)"
                  >
                    {{ t('notices.edit') }}
                  </v-btn>
                  <v-btn
                    size="small"
                    variant="text"
                    color="warning"
                    :disabled="!!n.recalled"
                    @click="askRecall(n)"
                  >
                    {{ t('notices.recall') }}
                  </v-btn>
                  <v-btn size="small" variant="text" color="error" @click="askDelete(n)">
                    {{ t('common.delete') }}
                  </v-btn>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
      </div>
    </v-card>

    <v-dialog v-model="editOpen" max-width="560px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('notices.editTitle') }}</v-card-title>
        <v-card-text>
          <v-textarea
            v-model="editContent"
            :label="t('notices.composeLabel')"
            :placeholder="t('notices.composePlaceholder')"
            variant="outlined"
            rows="5"
            auto-grow
            maxlength="2000"
            counter="2000"
            hide-details="auto"
          />
        </v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="updating" @click="editOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn color="primary" :disabled="!canSaveEdit" :loading="updating" @click="submitEdit">
            {{ updating ? t('notices.editing') : t('notices.saveEdit') }}
          </v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="recallOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('notices.recallConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('notices.recallConfirm') }}</v-card-text>
        <v-card-actions>
          <v-btn variant="text" :disabled="recalling" @click="recallOpen = false">
            {{ t('common.cancel') }}
          </v-btn>
          <v-btn color="warning" :loading="recalling" @click="submitRecall">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="confirmOpen" max-width="440px" class="admin-dialog">
      <v-card>
        <v-card-title>{{ t('notices.deleteConfirmTitle') }}</v-card-title>
        <v-card-text>{{ t('notices.deleteConfirm') }}</v-card-text>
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
.notice-body {
  white-space: pre-wrap;
  line-height: 1.55;
}

.notice-recalled-badge {
  display: inline-block;
  margin-right: 6px;
  padding: 1px 6px;
  border-radius: 4px;
  font-size: 12px;
  font-weight: 500;
  color: rgb(var(--v-theme-error));
  background: rgba(var(--v-theme-error), 0.1);
  vertical-align: middle;
}

.notice-recalled-text {
  color: rgba(var(--v-theme-on-surface), 0.55);
  text-decoration: line-through;
  text-decoration-thickness: 1px;
}

.notice-row--recalled {
  opacity: 0.82;
}

.notices-publish-row {
  display: flex;
  justify-content: flex-end;
}

@media (max-width: 600px) {
  .notices-publish-row .v-btn {
    width: 100%;
  }
}
</style>
