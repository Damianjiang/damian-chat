<template>
  <div class="wx-input">
    <div v-if="showToolbarAbove" class="d-flex align-center wx-input-tools">
      <v-btn
        v-for="t in tools"
        :key="t.icon"
        :icon="t.icon"
        size="small"
        :title="t.label"
        variant="text"
        @click="t.event"
      />

      <input
        ref="fileRef"
        class="d-none"
        multiple
        type="file"
        @change="onFile"
      >

      <input
        ref="imageRef"
        accept="image/*"
        class="d-none"
        multiple
        type="file"
        @change="onFile"
      >
    </div>

    <div v-if="uploading || uploadError" class="wx-upload-bar">
      <template v-if="uploading">
        <span class="text-body-small">{{ t('input.uploading') }} {{ uploadPercent }}%</span>

        <v-progress-linear
          class="mt-1"
          color="primary"
          height="4"
          :model-value="uploadPercent"
          rounded
        />
      </template>

      <span v-else class="text-body-small" style="color: #fa5151">{{ uploadError }}</span>
    </div>

    <div v-if="recording" class="d-flex align-center justify-space-between wx-rec-bar">
      <div class="d-flex align-center">
        <span class="wx-rec-dot" />
        <span class="text-body-medium ml-2">{{ t('input.recording') }} {{ recLabel }}</span>
      </div>

      <div class="d-flex ga-1">
        <v-btn size="small" variant="text" @click="cancelRec">{{ t('input.cancel') }}</v-btn>
        <v-btn color="primary" :loading="recUploading" size="small" @click="finishRec">{{ t('input.send') }}</v-btn>
      </div>
    </div>

    <div v-else class="d-flex align-center gap-2 wx-input-main">
      <v-btn icon="mdi-emoticon-cool" size="small" variant="text" @click="emojiOpen = !emojiOpen" />

      <v-btn
        v-if="isGroup && members?.length"
        icon="mdi-at"
        size="small"
        title="@"
        variant="text"
        @click="mentionOpen = true"
      />

      <v-textarea
        ref="textareaRef"
        v-model="draft"
        auto-grow
        class="wx-textarea flex-grow-1"
        color="wechat-chat-bg"
        density="comfortable"
        :hide-details="true"
        max-rows="4"
        :maxlength="MAX_TEXT"
        :placeholder="placeholder"
        rows="1"
        variant="plain"
        @keydown="onKeydown"
      />

      <span v-if="draft.length > MAX_TEXT - 200" class="wx-char-count">{{ draft.length }}/{{ MAX_TEXT }}</span>

      <v-btn
        v-if="draft.trim()"
        class="wx-send-btn text-none"
        color="primary"
        elevation="0"
        rounded="sm"
        @click="submit"
      >{{ t('input.send') }}</v-btn>
    </div>

    <emoji-panel v-if="emojiOpen" @close="emojiOpen = false" @pick="pickEmoji" />

    <v-bottom-sheet v-model="mentionOpen" max-width="360" scrollable>
      <v-card class="pa-2">
        <div class="text-title-small pa-2">{{ t('input.members') }}</div>

        <v-list density="compact" max-height="320">

          <v-list-item
            @click="append(t('input.all') + ' '); mentionOpen = false"
          >
            <template #prepend>
              <v-avatar color="primary" :size="32">
                <v-icon icon="mdi-account-multiple" />
              </v-avatar>
            </template>

            <v-list-item-title>{{ t('input.all') }}</v-list-item-title>
            <v-chip color="primary" class="ml-auto" size="x-small">{{ t('input.all.chip') }}</v-chip>
          </v-list-item>

          <v-list-item
            v-for="m in (members ?? [])"
            :key="m.userId"
            @click="append(`@${m.nickname} `); mentionOpen = false"
          >
            <template #prepend>
              <v-avatar :color="avatarColor(m.userId)" :size="32">
                <span>{{ m.nickname.slice(0, 1) }}</span>
              </v-avatar>
            </template>

            <v-list-item-title>{{ m.nickname }}</v-list-item-title>
            <v-chip v-if="m.role === 'owner'" class="ml-auto" size="x-small">{{ t('input.role.owner') }}</v-chip>
            <v-chip v-else-if="m.role === 'admin'" class="ml-auto" size="x-small">{{ t('input.role.admin') }}</v-chip>
          </v-list-item>
        </v-list>
      </v-card>
    </v-bottom-sheet>
  </div>
</template>

<script setup lang="ts">
  import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
  import EmojiPanel from '@/components/EmojiPanel.vue'
  import { markEmojiUsed } from '@/lib/emoji'
  import { compressImage } from '@/lib/imgCompress'
  import { t } from '@/lib/i18n'
  import { MediaPermissionError, requestMicrophoneStream, translateMediaError } from '@/lib/permissions'
  import { uploadSmart } from '@/lib/upload'
  import { avatarColor } from '@/lib/utils'

  const props = defineProps<{
    placeholder?: string
    showToolbarAbove?: boolean
    isGroup?: boolean

    members?: { userId: string, nickname: string, role?: string }[]
  }>()

  const emit = defineEmits<{
    send: [payload: {
      type: string
      content?: string
      imageId?: string
      fileName?: string
      fileSize?: number
      stickerEmoji?: string
      quoteJson?: string
      voiceSeconds?: number
    }]

    typing: []

    poll: []

    solitaire: []
  }>()

  const draft = ref('')
  const emojiOpen = ref(false)
  const mentionOpen = ref(false)
  const fileRef = ref<HTMLInputElement | null>(null)
  const imageRef = ref<HTMLInputElement | null>(null)
  const textareaRef = ref<{ focus: () => void } | null>(null)

  let lastTypingAt = 0
  watch(draft, () => {
    if (!draft.value.trim()) return
    const now = Date.now()
    if (now - lastTypingAt >= 3000) {
      lastTypingAt = now
      emit('typing')
    }
  })

  function focus () {
    nextTick(() => {
      textareaRef.value?.focus()
    })
  }

  const MAX_TEXT = 2000

  const MAX_UPLOAD = 1024 * 1024 * 1024

  const tools = computed(() => [
    { icon: 'mdi-image-plus', label: t('input.img'), event: () => imageRef.value?.click() },
    { icon: 'mdi-folder-multiple-plus', label: t('input.file'), event: () => fileRef.value?.click() },
    { icon: 'mdi-microphone', label: t('input.voice'), event: startRecording },

    ...(props.isGroup ? [{ icon: 'mdi-poll', label: t('poll.create'), event: () => emit('poll') }] : []),

    ...(props.isGroup ? [{ icon: 'mdi-format-list-numbered', label: t('solitaire.create'), event: () => emit('solitaire') }] : []),
  ])

  const recording = ref(false)
  const recSeconds = ref(0)
  const recUploading = ref(false)
  const uploading = ref(false)
  const uploadPercent = ref(0)
  const uploadError = ref('')
  let recorder: MediaRecorder | null = null
  let recStream: MediaStream | null = null
  let recTimer: ReturnType<typeof setInterval> | null = null
  let recChunks: BlobPart[] = []
  let recStarting = false

  let recSession = 0

  const recLabel = computed(() => {
    const s = recSeconds.value
    return `${String(Math.floor(s / 60)).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
  })

  function showError (msg: string) {
    uploadError.value = msg
    setTimeout(() => {
      uploadError.value = ''
    }, 2500)
  }

  async function startRecording () {
    if (recording.value || recStarting) return

    if (typeof MediaRecorder === 'undefined') {
      showError(t('input.no.rec'))
      return
    }
    recStarting = true
    const seq = ++recSession
    try {

      const stream = await requestMicrophoneStream()
      if (seq !== recSession) {

        for (const track of stream.getTracks()) track.stop()
        return
      }
      recStream = stream
      const mime = MediaRecorder.isTypeSupported('audio/webm;codecs=opus')
        ? 'audio/webm;codecs=opus'
        : (MediaRecorder.isTypeSupported('audio/mp4') ? 'audio/mp4' : '')
      recorder = new MediaRecorder(recStream, mime ? { mimeType: mime } : undefined)
      recChunks = []
      recorder.ondataavailable = e => {
        if (e.data.size > 0) recChunks.push(e.data)
      }
      recorder.onstop = () => {}
      recorder.start()
      recSeconds.value = 0
      recording.value = true
      recTimer = setInterval(() => {
        recSeconds.value += 1
        if (recSeconds.value >= 60) finishRec()
      }, 1000)
    } catch (err) {
      if (seq !== recSession) return
      const code = err instanceof MediaPermissionError ? err.code : 'unknown'
      showError(translateMediaError(code, 'mic'))
    } finally {
      recStarting = false
    }
  }

  function cleanupRec () {
    recSession++
    if (recTimer) clearInterval(recTimer)
    recTimer = null
    if (recStream) {
      for (const t of recStream.getTracks()) t.stop()
    }
    recStream = null
    recorder = null
    recChunks = []
    recording.value = false
  }

  function cancelRec () {
    try {
      recorder?.stop()
    } catch {  }
    cleanupRec()
  }

  async function finishRec () {
    if (!recording.value || recUploading.value) return
    const seconds = Math.max(1, recSeconds.value)
    const rec = recorder
    const recMime = rec?.mimeType || 'audio/webm'
    const container = recMime.includes('mp4') ? 'm4a' : 'webm'
    // 最后一块（短录音甚至全部分片）还没进 recChunks 就被清掉 → <100 字节静默丢弃。改为等 onstop 再组 Blob，并带 1.5s 兜底（避免个别浏览器不触发 onstop 时永久挂起）。
    const type = recMime.split(';', 1)[0] || 'audio/webm'
    let settled = false
    const blob = await new Promise<Blob>(resolve => {
      const done = () => {
        if (settled) return
        settled = true
        resolve(new Blob(recChunks, { type }))
      }
      if (rec) {
        rec.onstop = done
        try { rec.stop() } catch { done() }
        setTimeout(done, 1500)
      } else {
        done()
      }
    })
    cleanupRec()

    if (blob.size < 100) return
    recUploading.value = true
    try {
      const voiceFile = new File([blob], `voice-${Date.now()}.${container}`, { type })
      uploading.value = true
      uploadPercent.value = 0
      const meta = await uploadSmart(voiceFile, {
        kind: 'voice',
        onProgress: p => { uploadPercent.value = p.percent },
      })
      emit('send', { type: 'voice', content: `/api/files/${meta.id}`, imageId: meta.id, voiceSeconds: seconds })
    } catch (error) {
      console.error(error)
    } finally {
      recUploading.value = false

      uploading.value = false
      uploadPercent.value = 0
    }
  }

  function onKeydown (e: KeyboardEvent) {
    // 中文/日文输入法组词中的回车是"确认候选词"，绝不能当发送（P0:输入法用户每次选词都会误发）
    if (e.isComposing || (e as unknown as { keyCode?: number }).keyCode === 229) return

    if (e.key === 'Enter' && e.shiftKey) {
      e.preventDefault()
      submit()
    }
  }

  function submit () {
    const text = draft.value.trim()
    if (!text) return
    emit('send', { type: 'text', content: text })
    draft.value = ''
    emojiOpen.value = false
  }

  function pickEmoji (emoji: string) {
    insertAtCursor(emoji)
    markEmojiUsed(emoji)
    emojiOpen.value = false
  }

  function insertAtCursor (text: string) {
    const el = (textareaRef.value as unknown as { $el?: HTMLElement } | null)?.$el
      ?.querySelector?.('textarea') as HTMLTextAreaElement | null
    if (el && typeof el.selectionStart === 'number' && !el.disabled) {
      const start = el.selectionStart
      const end = el.selectionEnd ?? el.selectionStart
      draft.value = draft.value.slice(0, start) + text + draft.value.slice(end)
      nextTick(() => {
        el.focus()
        el.selectionStart = el.selectionEnd = start + text.length
      })
    } else {
      draft.value += text
    }
  }

  function append (text: string) {
    insertAtCursor(text)
  }

  defineExpose({ append, focus, draft })

  // 组件卸载兜底：聊天中正在录音时直接返回/切换会话，会漏掉 cancelRec ——（麦克风被持续占用 + interval 继续走）。卸载时统一停止录音、释放轨道、清掉计时器。
  onBeforeUnmount(() => {
    cancelRec()
  })

  async function onFile (e: Event) {
    const input = e.target as HTMLInputElement
    const files = Array.from(input.files ?? [])

    input.value = ''
    if (files.length === 0) return
    const total = files.length
    uploading.value = true
    uploadPercent.value = 0
    uploadError.value = ''
    let done = 0
    let failed = 0
    try {
      for (const file of files) {
        const ok = await uploadOne(file, ratio => {

          uploadPercent.value = Math.min(99, Math.round(((done + ratio) / total) * 100))
        })
        if (ok) done++
        else failed++
      }
      if (failed > 0) {
        uploadError.value = t('input.upload.partial', { ok: done, fail: failed })
        setTimeout(() => { uploadError.value = '' }, 3500)
      }
    } finally {
      uploading.value = false
      uploadPercent.value = 0
    }
  }

  async function uploadOne (file: File, onProgress: (ratio: number) => void): Promise<boolean> {
    // 云盘模式：任何文件都能传（不拦截）。这里只决定它进「图片消息」还是「文件消息」：・安全的位图图片 → 图片消息（聊天里 <img> 内联预览）；
    const isSafeImage = SAFE_IMAGE_EXTS.includes(extOf(file.name))
    const kind = isSafeImage ? 'image' : 'file'

    let upload = file
    try {
      if (isSafeImage) upload = await compressImage(file)
    } catch {  }
    // 大小预检（与后端 1GB 上限对齐），超限直接提示，不上传白耗流量
    if (upload.size > MAX_UPLOAD) {
      const capLabel = MAX_UPLOAD >= 1024 * 1024 * 1024
        ? `${Math.floor(MAX_UPLOAD / 1024 / 1024 / 1024)}GB`
        : `${Math.floor(MAX_UPLOAD / 1024 / 1024)}MB`
      showError(t('input.file.tooBig', { n: capLabel }))
      return false
    }
    try {
      const meta = await uploadSmart(upload, {
        kind,
        onProgress: p => { onProgress(p.total > 0 ? p.loaded / p.total : 0) },
      })
      if (isSafeImage) {
        emit('send', { type: 'image', content: '', imageId: meta.id })
      } else {
        emit('send', { type: 'file', content: '', fileName: file.name, fileSize: file.size, imageId: meta.id })
      }
      return true
    } catch (error: any) {
      uploadError.value = error?.response?.data?.error ?? t('input.upload.fail')
      setTimeout(() => {
        uploadError.value = ''
      }, 2500)
      return false
    }
  }

  const SAFE_IMAGE_EXTS = ['.png', '.jpg', '.jpeg', '.gif', '.webp', '.bmp', '.heic', '.heif']

  function extOf (name: string): string {
    const i = name.lastIndexOf('.')
    return i > 0 ? name.slice(i).toLowerCase() : ''
  }
</script>

<style scoped>
.wx-upload-bar {
  padding: 6px 12px 4px;
  border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
  background: rgb(var(--v-theme-surface));
}
</style>

<style scoped>
.wx-input {
  position: relative;
  border-top: 1px solid rgb(var(--v-theme-wechat-divider));
  background: rgb(var(--v-theme-wechat-chat-bg));
  padding: 6px 8px calc(6px + env(safe-area-inset-bottom, 0px));
}

.wx-input-main {
  gap: 8px;
}

.wx-input-tools {
  padding-bottom: 4px;
}

.wx-textarea :deep(.v-field) {
  background: rgb(var(--v-theme-surface));
  border-radius: 6px;
  min-height: 36px;
}

.wx-textarea :deep(.v-field__input) {
  font-size: 15px;
}

.wx-send-btn {
  flex: 0 0 auto;
  min-width: 0;
  padding-inline: 14px;
  font-weight: 500;
}

.wx-char-count {
  align-self: flex-end;
  flex: 0 0 auto;
  font-size: 11px;
  line-height: 1;
  color: rgb(var(--v-theme-wechat-text-secondary));
  user-select: none;
}

.wx-rec-bar {
  padding: 4px 4px;
}

.wx-rec-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  background: #fa5151;
  animation: wx-blink 1s infinite;
}

@keyframes wx-blink {
  50% { opacity: 0.2; }
}
</style>
