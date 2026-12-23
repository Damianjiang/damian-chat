<template>
  <v-sheet class="bg-background d-flex flex-column h-100 overflow-hidden" flat>
    <v-sheet flat class="flex-shrink-0 border-b bg-surface d-flex align-center justify-space-between pa-2">
      <v-btn
        v-if="isMobile"
        class="mr-1"
        icon="mdi-arrow-left"
        variant="text"
        @click="goBack"
      />

      <span class="text-subtitle-1 font-weight-medium">{{ t('nav.moments') }}</span>

      <v-btn
        class="ml-auto"
        icon="mdi-pencil"
        size="small"
        variant="text"
        @click="postSheet = true"
      />
    </v-sheet>

    <div ref="feedRef" class="flex-grow-1 overflow-y-auto pa-3" @scroll.passive="onFeedScroll">
      <div >
        <v-card class="mb-3 pa-2" color="background" variant="tonal">
          <div class="d-flex align-center ga-2">
            <user-avatar :alt="t('moments.avatar.alt')" :nickname="auth.user?.nickname" :size="40" :src="auth.user?.avatar" />
            <span class="text-body-large">{{ t('moments.me') }}</span>
          </div>
        </v-card>

        <moment-card
          v-for="m in moments.items"
          :key="m.id"
          :me-id="meId"
          :moment="m"
          @comment="onComment"
          @delete="onDelete"
          @like="onLike"
          @preview="openPreview"
          @unlike="onUnlike"
        />
      </div>

      <div class="pa-4 text-center text-body-small text-medium-emphasis">
        {{ moments.loading ? t('common.loading') : (moments.hasMore ? '' : t('moments.none')) }}
      </div>

      <v-bottom-sheet v-model="commentSheet" max-width="480" scrollable>
        <v-card v-if="commenting" class="pa-4">
          <div class="text-title-small mb-2">{{ t('moments.comment.title', { who: commenting.author?.nickname ?? '' }) }}</div>
          <v-textarea
            v-model="commentText"
            autofocus
            auto-grow
            hide-details
            max-rows="4"
            rows="1"
            :placeholder="t('moments.comment.ph')"
            variant="plain"
            @keydown="onCommentKeydown"
          />

          <div class="d-flex justify-end ga-2">
            <v-btn variant="text" @click="commentSheet = false">{{ t('common.cancel') }}</v-btn>
            <v-btn color="primary" :disabled="!commentText.trim()" @click="submitComment">{{ t('input.send') }}</v-btn>
          </div>
        </v-card>
      </v-bottom-sheet>
    </div>

    <v-bottom-sheet v-model="postSheet" max-width="520" scrollable>
      <v-card class="pa-4">
        <v-textarea
          v-model="postText"
          hide-details
          :label="t('moments.think')"
          rows="4"
          variant="plain"
          @keydown="onPostKeydown"
        />

        <div class="d-flex align-center ga-2">
          <v-btn
            :disabled="uploading"
            icon="mdi-image-plus"
            size="small"
            variant="tonal"
            @click="pickImages"
          />

          <v-progress-circular v-if="uploading" indeterminate size="20" width="2" />

          <TransitionGroup name="img-pop" tag="div" class="d-flex flex-wrap ga-1 flex-grow-1">
            <div v-for="(img, i) in postImages" :key="img.id ?? i" class="position-relative">
              <v-img
                :alt="t('moments.img', { n: i + 1 })"
                class="rounded-lg"
                cover
                height="64"
                :src="img.url"
                width="64"
              />

              <v-btn
                class="position-absolute"
                color="error"
                icon="mdi-close-circle"
                size="x-small"
                style="top: 4px; right: 4px"
                @click="postImages.splice(i, 1)"
              />
            </div>
          </TransitionGroup>
          <upload-progress :percent="uploadPercent" :active="uploading" />
        </div>

        <v-select
          v-model="postScope"
          density="compact"
          hide-details
          :items="scopeItems"
          :label="t('moments.scope')"
          variant="outlined"
        />

        <div class="d-flex justify-end ga-2 mt-4">
          <v-btn variant="text" @click="closePost">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!canPost" :loading="posting" @click="submitPost">{{ t('moments.post') }}</v-btn>
        </div>

        <input
          ref="imgInput"
          accept="image/*"
          class="d-none"
          multiple
          type="file"
          @change="onFilePicked"
        >
      </v-card>
    </v-bottom-sheet>

    <media-previewer v-model="previewOpen" :url="previewUrl" />

    <v-snackbar v-model="noticeBar" location="top" :timeout="3000">{{ notice }}</v-snackbar>

    <v-dialog v-model="deleteConfirm" max-width="320">
      <v-card>
        <v-card-text class="pt-4">{{ t('moments.delete.text') }}</v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="deleteConfirm = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="error" :loading="deleting" @click="confirmDelete">{{ t('common.delete') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>
  </v-sheet>
</template>

<script setup lang="ts">
  import UploadProgress from '@/components/UploadProgress.vue'
  import type { Moment } from '@/types'
  import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
  import { useRouter } from 'vue-router'
  import MediaPreviewer from '@/components/MediaPreviewer.vue'
  import MomentCard from '@/components/MomentCard.vue'
  import UserAvatar from '@/components/UserAvatar.vue'
  import { isPageMode } from '@/lib/device'
  import { fileUrl } from '@/lib/files'
  import { compressImage } from '@/lib/imgCompress'
  import { t } from '@/lib/i18n'
  import { uploadSmart } from '@/lib/upload'
  import { capForKind, ensurePolicy, formatCap } from '@/lib/policy'
  import { useAuthStore } from '@/stores/auth'
  import { useMomentsStore } from '@/stores/moments'

  const router = useRouter()
  const auth = useAuthStore()
  const moments = useMomentsStore()

  const isMobile = isPageMode
  const meId = computed(() => auth.user?.id ?? 'me')
  const feedRef = ref<HTMLElement | null>(null)

  function goBack () {
    if (window.history.length > 1) router.back()
    else router.push({ name: 'discovery' })
  }

  const postSheet = ref(false)
  const commentSheet = ref(false)
  const previewOpen = ref(false)
  const previewUrl = ref('')
  const postText = ref('')
  const postImages = ref<{ url: string, id?: string }[]>([])
  const postScope = ref<'all' | 'friends' | 'private'>('all')
  const posting = ref(false)
  const commenting = ref<Moment | null>(null)
  const commentText = ref('')
  const imgInput = ref<HTMLInputElement | null>(null)
  const deleteConfirm = ref(false)
  const deleting = ref(false)
  const deletingId = ref('')
  const notice = ref('')
  const uploading = ref(false)
  const uploadPercent = ref(0)
  let noticeTimer: ReturnType<typeof setTimeout> | undefined

  const noticeBar = computed({
    get: () => notice.value.length > 0,
    set: (v: boolean) => {
      if (!v) notice.value = ''
    },
  })

  function showError (text: string) {
    notice.value = text
    clearTimeout(noticeTimer)
    noticeTimer = setTimeout(() => {
      notice.value = ''
    }, 3000)
  }

  const scopeItems = computed(() => [
    { title: t('moments.scope.all'), value: 'all' },
    { title: t('moments.scope.friends'), value: 'friends' },
    { title: t('moments.scope.private'), value: 'private' },
  ])

  const canPost = computed(() => postText.value.trim().length > 0 || postImages.value.length > 0)

  let feedScrollRaf = 0
  function onFeedScroll (e: Event) {
    if (feedScrollRaf) return
    feedScrollRaf = requestAnimationFrame(() => {
      feedScrollRaf = 0
      const el = e.target as HTMLElement
      if (el.scrollTop + el.clientHeight >= el.scrollHeight - 80) {
        moments.load(true).catch(() => {})
      }
    })
  }
  onBeforeUnmount(() => {
    if (feedScrollRaf) cancelAnimationFrame(feedScrollRaf)
  })

  function openPreview (url: string) {
    previewUrl.value = url
    previewOpen.value = true
  }

  async function onLike (m: Moment) {
    try {
      await moments.like(m.id, true)
    } catch {
      showError(t('moments.like.fail'))
    }
  }

  async function onUnlike (m: Moment) {
    try {
      await moments.like(m.id, false)
    } catch {
      showError(t('moments.op.fail'))
    }
  }

  function onDelete (m: Moment) {
    deletingId.value = m.id
    deleteConfirm.value = true
  }

  async function confirmDelete () {
    deleting.value = true
    try {
      await moments.remove(deletingId.value)
      deleteConfirm.value = false
    } catch {
      deleteConfirm.value = false
    } finally {
      deleting.value = false
    }
  }

  function onComment (m: Moment) {
    commenting.value = m
    commentText.value = ''
    commentSheet.value = true
  }

  async function submitComment () {
    if (!commenting.value || !commentText.value.trim()) return
    try {
      await moments.comment(commenting.value.id, commentText.value.trim())
      commentSheet.value = false
    } catch {
      showError(t('moments.comment.fail'))
    }
  }

  function onCommentKeydown (e: KeyboardEvent) {
    if (e.isComposing || (e as unknown as { keyCode?: number }).keyCode === 229) return
    if (e.key === 'Enter' && e.shiftKey) {
      e.preventDefault()
      submitComment()
    }
  }

  function onPostKeydown (e: KeyboardEvent) {
    if (e.isComposing || (e as unknown as { keyCode?: number }).keyCode === 229) return
    if (e.key === 'Enter' && e.shiftKey) {
      e.preventDefault()
      if (canPost.value && !posting.value) submitPost()
    }
  }

  function closePost () {
    postSheet.value = false
    postText.value = ''
    postImages.value = []
  }

  function pickImages () {
    imgInput.value?.click()
  }

  async function onFilePicked (e: Event) {
    const input = e.target as HTMLInputElement
    uploading.value = true
    uploadPercent.value = 0
    try {
      await ensurePolicy()
      const cap = capForKind('image')
      for (const file of Array.from(input.files ?? [])) {

        const img = await compressImage(file)
        if (img.size > cap) {
          showError(t('moments.img.overCap', { name: file.name, n: formatCap(cap) }))
          continue
        }
        const meta = await uploadSmart(img, {
          kind: 'image', scope: 'moment',
          onProgress: p => { uploadPercent.value = p.percent },
        })
        const signed = await fileUrl(meta.id)
        postImages.value.push({ url: signed || `/api/files/${meta.id}`, id: meta.id })
      }
    } catch (error: any) {
      showError(error?.response?.data?.error ?? error?.message ?? t('moments.img.uploadFail'))
    } finally {
      uploading.value = false
      uploadPercent.value = 0
      input.value = ''
    }
  }

  async function submitPost () {
    posting.value = true
    try {
      await moments.post(postText.value.trim(), postImages.value.map(i => i.id ?? ''), postScope.value)
      closePost()
    } catch {
      showError(t('moments.post.fail'))
    } finally {
      posting.value = false
    }
  }

  onMounted(() => {
    moments.load(false)
  })
</script>

<style scoped>
.img-pop-enter-active { transition: opacity 0.26s ease, transform 0.26s ease; }
.img-pop-leave-active { transition: opacity 0.2s ease, transform 0.2s ease; position: absolute; }
.img-pop-enter-from { opacity: 0; transform: scale(0.82) rotate(3deg); }
.img-pop-leave-to { opacity: 0; transform: scale(0.82); }
</style>
