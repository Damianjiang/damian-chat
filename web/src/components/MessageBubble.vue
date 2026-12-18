<template>

  <div v-if="message.type === 'system'" class="wx-system-row">
    <span class="wx-system-text">{{ localizeSystemMessage(unescape(message.content)) }}</span>
  </div>

  <div v-else-if="message.type === 'pat'" class="wx-system-row">
    <span class="wx-system-text">{{ patText }}</span>
  </div>

  <div
    v-else
    :class="[
      'wx-bubble-row',
      isMe ? 'wx-bubble-row--me' : 'wx-bubble-row--other',
      { 'wx-bubble-row--selected': props.selected, 'wx-bubble-row--selecting': props.selectMode },
    ]"
    @contextmenu.prevent="onContextMenu"
    @pointerdown="onDown"
    @pointercancel="onUp"
    @pointerleave="onUp"
    @pointermove="onMove"
    @pointerup="onUp"
    @click.capture="onRowCapture"
  >

    <div
      v-if="!isMe"
      class="wx-avatar-zone"
      @click="onAvatarClick"
    >
      <v-avatar v-if="isSystemSender" class="wx-bubble-avatar wx-sys-bubble-avatar" :size="display.lgAndUp.value ? 44 : 40">
        <v-icon color="white" icon="mdi-bullhorn" :size="display.lgAndUp.value ? 23 : 21" />
      </v-avatar>
      <v-avatar v-else class="wx-bubble-avatar" :color="avatarColor(message.senderId)" :size="display.lgAndUp.value ? 44 : 40">
        <img v-if="avatarSrc" :alt="senderName" :src="avatarSrc">
        <span v-else>{{ (senderName || '?').slice(0, 1) }}</span>
      </v-avatar>
    </div>
    <v-avatar v-else class="wx-bubble-avatar" :color="avatarColor(message.senderId)" :size="display.lgAndUp.value ? 44 : 40">
      <img v-if="avatarSrc" :alt="senderName" :src="avatarSrc">
      <span v-else>{{ (senderName || '?').slice(0, 1) }}</span>
    </v-avatar>

    <div class="wx-bubble-col">
      <div v-if="isGroup && !isMe" class="wx-sender-name">{{ senderName }}</div>

      <div v-if="message.recalled" class="wx-recalled">{{ recallText }}</div>

      <div v-else-if="message.type === 'text'" :class="bubbleClass">
        <div v-if="quote" class="wx-quote">
          <strong>{{ unescape(quote.senderName) }}：{{ unescape(quote.text) }}</strong>
        </div>

        <span class="wx-text">
          <template v-if="isGroup">
            <template v-for="(seg, i) in mentionSegments" :key="i">
              <span v-if="seg.isMention" class="wx-mention">{{ seg.text }}</span>
              <span v-else>{{ seg.text }}</span>
            </template>
          </template>
          <template v-else>{{ unescape(message.content) }}</template>
        </span>
      </div>

      <button v-else-if="message.type === 'forward'" class="wx-forward-card" type="button" @click="$emit('openForward', message)">
        <div class="d-flex align-center gap-1">
          <v-icon icon="mdi-chat-outline" size="16" />
          <span class="text-body-medium font-weight-medium">{{ t('chat.forward.title') }}</span>
        </div>
        <div class="text-body-small text-medium-emphasis text-truncate mt-1">
          {{ forwardParticipants }}
        </div>
        <div class="text-body-small text-medium-emphasis text-truncate">
          {{ forwardFirstLine }}
        </div>
        <div class="text-caption text-medium-emphasis mt-1">{{ t('chat.forward.viewCard') }}</div>
      </button>

      <div v-else-if="message.type === 'image'" class="wx-media">
        <div v-if="expired" class="wx-file-expired wx-file-expired--media">{{ t('msg.file.expired') }}</div>
        <img
          v-else-if="src"
          :alt="message.content"
          :class="{ 'is-loaded': imgLoaded }"
          class="rounded-lg wx-img wx-img-fade"
          decoding="async"
          loading="lazy"
          :src="src"
          :title="t('viewer.preview')"
          @click="$emit('preview', message)"
          @error="imgLoaded = true"
          @load="imgLoaded = true"
        >
      </div>

      <div v-else-if="message.type === 'voice'" :class="bubbleClass">
        <span v-if="expired" class="wx-file-expired">{{ t('msg.file.expired') }}</span>
        <div v-else class="d-flex align-center gap-2">
          <v-btn
            :color="isMe ? 'white' : 'primary'"
            :icon="playing ? 'mdi-pause' : 'mdi-play'"
            size="small"
            variant="text"
            @click="togglePlay"
          />

          <span class="wx-voice-wave">{{ playing ? '▮▮▮' : '●●●' }}</span>
          <span class="text-body-small">{{ message.voiceSeconds ?? 0 }}″</span>
        </div>
      </div>

      <div
        v-else-if="message.type === 'file'"
        class="wx-file-card"
        :class="[isMe ? '' : 'wx-file-card--other', mediaFile ? 'is-clickable' : '', dlProgress ? 'is-downloading' : '', expired ? 'is-expired' : '']"
        @click="onFileClick"
      >
        <v-icon class="wx-file-icon" :color="expired ? 'error' : 'primary'" :icon="mediaIcon" size="32" />

        <div class="wx-file-info">
          <span class="wx-file-name text-body-medium">{{ message.fileName }}</span>
          <span v-if="expired" class="text-body-small wx-file-expired">{{ t('msg.file.expired') }}</span>
          <span v-else class="wx-file-meta text-body-small text-medium-emphasis">
            {{ dlProgress ? (dlProgress.done && dlProgress.speed == null ? t('msg.dl.cached') : `${dlSpeedText} · ${dlPercentText}`) : fmt(message.fileSize) }}
          </span>
        </div>

        <div v-if="!expired" class="wx-file-actions">
          <v-btn
            v-if="mediaFile"
            :icon="previewIcon"
            size="small"
            variant="text"
            :title="t('viewer.preview')"
            @click.stop="$emit('preview', message)"
          />
          <v-btn icon="mdi-download" size="small" variant="text" :disabled="!!dlProgress" :title="t('msg.menu.download')" @click.stop="download" />
        </div>

        <v-progress-linear
          v-if="dlProgress && !expired"
          class="wx-dl-progress"
          :model-value="dlProgress.percent ?? 0"
          :indeterminate="dlProgress.percent == null"
          color="primary"
          density="compact"
          height="6"
          :buffer-value="100"
        />
      </div>

      <div v-else-if="message.type === 'sticker'" class="wx-media">
        <span class="wx-sticker">{{ message.stickerEmoji }}</span>
      </div>

      <div v-else-if="message.type === 'poll'" class="wx-media">
        <poll-card :conversation-id="message.conversationId" :poll-id="message.content" />
      </div>

      <div v-else-if="message.type === 'solitaire'" class="wx-media">
        <solitaire-card :conversation-id="message.conversationId" :solitaire-id="message.content" />
      </div>

      <div v-else :class="bubbleClass">{{ unescape(message.content) }}</div>

      <div v-if="showTime" class="wx-bubble-time">{{ timeLabel(message.createdAt) }}</div>
    </div>

    <div v-if="message.pending || message.failed" class="wx-send-state">
      <span v-if="message.pending" class="wx-send-spin" :title="t('msg.send.pending')" />

      <span
        v-else
        class="wx-send-fail"
        :title="t('msg.send.failed')"
        @click.stop="$emit('retry', message)"
      >
        <v-icon color="error" icon="mdi-alert-circle" size="18" />
      </span>
    </div>

    <span v-if="props.selectMode" class="wx-sel-check" :class="{ on: props.selected }" aria-hidden="true">
      <v-icon v-if="props.selected" icon="mdi-check" size="16" />
    </span>

    <ContextMenu v-model="menuOpen" :x="lastPoint.x" :y="lastPoint.y" :width="180">
      <v-card width="180">
        <v-list density="compact">
          <v-list-item v-if="!isMe && message.senderId !== 'system'" @click="$emit('pat', message)">
            <v-list-item-title>{{ t('msg.menu.pat') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-hand-clap" /></template>
          </v-list-item>

          <v-list-item v-if="canQuote" @click="$emit('quote', message)">
            <v-list-item-title>{{ t('msg.menu.reply') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-reply" /></template>
          </v-list-item>

          <v-list-item v-if="isMe && canRecall && !message.pending" @click="$emit('recall', message)">
            <v-list-item-title>{{ t('msg.menu.recall') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-undo" /></template>
          </v-list-item>

          <v-list-item v-if="message.type === 'text'" @click="copy">
            <v-list-item-title>{{ t('msg.menu.copy') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-content-copy" /></template>
          </v-list-item>

          <v-list-item v-if="message.type === 'text'" @click="favorite">
            <v-list-item-title>{{ t('msg.menu.fav') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-star-outline" /></template>
          </v-list-item>

          <v-list-item @click="$emit('forward', message)">
            <v-list-item-title>{{ t('msg.menu.forward') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-forward" /></template>
          </v-list-item>

          <v-list-item v-if="message.senderId !== 'system'" @click="toggleSelect">
            <v-list-item-title>{{ props.selected ? t('msg.menu.multi.off') : t('msg.menu.multi') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-checkbox-marked-circle-outline" /></template>
          </v-list-item>

          <v-divider class="my-1" />

          <v-list-item v-if="message.imageId" :title="t('msg.menu.download')" @click="downloadFile" />

          <v-list-item v-if="isMe && (!message.pending || message.failed)" class="text-error" @click="$emit('delete', message)">
            <v-list-item-title>{{ t('msg.menu.delete') }}</v-list-item-title>
            <template #append><v-icon icon="mdi-delete-outline" /></template>
          </v-list-item>
        </v-list>
      </v-card>
    </ContextMenu>
  </div>
</template>

<script setup lang="ts">
  import { SYSTEM_CONV_ID, type Message } from '@/types'
  import { computed, onBeforeUnmount, ref, watch, watchEffect } from 'vue'
  import { useDisplay } from 'vuetify'
  import { api } from '@/lib/api'
  import { copyText } from '@/lib/clipboard'
  import { downloadFile as downloadFileById, fileUrl, isFileExpired, type DownloadProgress } from '@/lib/files'
  import { t } from '@/lib/i18n'
  import { avatarColor, formatFileSize, timeLabel, unescapeEntities as unescape } from '@/lib/utils'
  import { localizeSystemMessage } from '@/lib/systemMsg'
  import { previewKindOf } from '@/lib/media'
  import ContextMenu from '@/components/ContextMenu.vue'
  import PollCard from '@/components/PollCard.vue'
  import SolitaireCard from '@/components/SolitaireCard.vue'

  const props = defineProps<{
    message: Message
    senderName: string
    avatar?: string
    meId: string
    isGroup: boolean
    selected?: boolean

    selectMode?: boolean

    showTime?: boolean

    patTargetName?: string
  }>()

  const emit = defineEmits<{
    preview: [m: Message]
    recall: [m: Message]
    quote: [m: Message]
    forward: [m: Message]

    openForward: [m: Message]
    favorite: [m: Message, result: 'added' | 'removed' | 'failed', errorText?: string]
    delete: [m: Message]
    select: [m: Message]
    copied: [text: string]
    retry: [m: Message]

    avatarTap: [m: Message]

    pat: [m: Message]
  }>()

  const display = useDisplay()
  const menuOpen = ref(false)
  let pressTimer: ReturnType<typeof setTimeout> | null = null

  const isMe = computed(() => props.message.senderId === props.meId)
  const isSystemSender = computed(() => props.message.senderId === 'system' || props.message.conversationId === SYSTEM_CONV_ID)

  const canQuote = computed(() =>
    !props.message.recalled
    && !props.message.pending
    && !props.message.failed
    && props.message.type !== 'system'
    && props.message.type !== 'pat'
    && props.message.senderId !== 'system',
  )

  const expired = ref(false)

  const bubbleClass = computed(() => [
    'wx-bubble',
    isMe.value ? 'wx-bubble--me' : 'wx-bubble--other',
    { 'wx-bubble--pending': !!props.message.pending },
  ])

  const mentionSegments = computed<{ text: string, isMention: boolean }[]>(() => {
    // 先解码历史实体：否则 "@张三 &amp; 你好" 里会带出 &amp; 字面量
    const text = unescape(props.message.content)
    if (!text) return []

    const re = /@([^\s@]+)/g
    const segs: { text: string, isMention: boolean }[] = []
    let last = 0
    let m: RegExpExecArray | null
    while ((m = re.exec(text))) {
      if (m.index > last) segs.push({ text: text.slice(last, m.index), isMention: false })
      segs.push({ text: m[0], isMention: true })
      last = m.index + m[0].length
    }
    if (last < text.length) segs.push({ text: text.slice(last), isMention: false })
    return segs
  })

  const quote = computed(() => {
    if (!props.message.quoteJson) return null
    try {
      return JSON.parse(props.message.quoteJson)
    } catch {
      return null
    }
  })

  const forwardBundle = computed(() => {
    if (props.message.type !== 'forward' || !props.message.forwardJson) return null
    try {
      const b = JSON.parse(props.message.forwardJson) as { msgs: Array<{ s?: string, k?: string, c?: string, f?: string, e?: string }> }
      return Array.isArray(b?.msgs) && b.msgs.length > 0 ? b : null
    } catch {
      return null
    }
  })
  const forwardParticipants = computed(() => {
    const b = forwardBundle.value
    if (!b) return t('chat.forward.title')
    const names = [...new Set(b.msgs.map(m => m.s || '?'))].slice(0, 3)
    return t('chat.forward.participants', { names: names.join('、'), n: b.msgs.length })
  })
  const forwardFirstLine = computed(() => {
    const b = forwardBundle.value
    if (!b) return ''
    const first = b.msgs.find(m => (m.c ?? '').length > 0 || m.k === 'image' || m.k === 'file')
    if (!first) return ''
    if (first.k === 'image') return `[${t('chat.preview.image')}]`
    if (first.k === 'file') return `[${first.f || t('chat.preview.file', { name: '' })}]`
    if (first.k === 'sticker') return `[${first.e || '🙂'}]`
    return (first.c ?? '').slice(0, 60)
  })

  const extName = computed(() => {
    const n = (props.message.fileName ?? '').toLowerCase()
    const i = n.lastIndexOf('.')
    return i > 0 ? n.slice(i + 1) : ''
  })

  const mediaFile = computed(() => {
    if (props.message.type !== 'file') return false
    return previewKindOf(props.message.fileName) !== 'unsupported'
  })
  const previewIcon = computed(() => {
    const kind = previewKindOf(props.message.fileName)
    return kind === 'video' || kind === 'audio' ? 'mdi-play-circle' : 'mdi-eye-outline'
  })
  const mediaIcon = computed(() => {
    if (props.message.type !== 'file') return 'mdi-file-document-outline'
    const kind = previewKindOf(props.message.fileName)
    switch (kind) {
      case 'video': return 'mdi-video'
      case 'audio': return 'mdi-music'
      case 'image': return 'mdi-image-outline'
      case 'pdf': return 'mdi-file-pdf-box'
      case 'text': return 'mdi-file-document-outline'
      default: return 'mdi-file-document-outline'
    }
  })

  const src = ref('')

  const avatarSrc = ref('')

  watch(
    () => props.avatar,
    async v => {
      avatarSrc.value = ''
      if (!v) return
      // 已是可渲染地址则直接用（兼容历史 URL），否则按 fileId 解析
      if (/^(https?:|data:|blob:|\/)/i.test(v)) {
        avatarSrc.value = v
        return
      }
      avatarSrc.value = await fileUrl(v).catch(() => '')
    },
    { immediate: true },
  )

  const imgLoaded = ref(false)
  let imgFallback: ReturnType<typeof setTimeout> | null = null

  watchEffect((onCleanup) => {
    if (props.message.type !== 'image') return
    const id = props.message.imageId
    if (!id) {
      src.value = ''
      return
    }
    let alive = true
    onCleanup(() => { alive = false })
    expired.value = false
    imgLoaded.value = false
    fileUrl(id).then(async u => {
      if (!alive) return
      src.value = u

      if (!u && await isFileExpired(id) && alive) {
        expired.value = true
      }
    })
  })

  watchEffect((onCleanup) => {
    if (props.message.type !== 'file') return
    const id = props.message.imageId
    if (!id) return
    let alive = true
    onCleanup(() => { alive = false })
    expired.value = false
    isFileExpired(id).then(v => {
      if (alive && v) expired.value = true
    })
  })

  // 兜底：极端情况下 load 事件没来（代理返回异常体等）也不能让图片永久隐形
  watch(src, () => {
    imgLoaded.value = false
    if (imgFallback) clearTimeout(imgFallback)
    imgFallback = setTimeout(() => {
      imgLoaded.value = true
    }, 1500)
  })

  const canRecall = computed(() =>
    isMe.value
    && !props.message.recalled
    && Date.now() - new Date(props.message.createdAt).getTime() < 2 * 60 * 1000,
  )

  const recallText = computed(() => {
    if (isMe.value) return t('msg.recall.self')
    return props.isGroup ? t('msg.recall.group', { who: props.senderName }) : t('msg.recall.other')
  })

  const patText = computed(() => {
    const who = isMe.value ? t('msg.pat.me') : props.senderName
    const target = props.patTargetName || (props.isGroup ? t('msg.pat.group') : t('msg.pat.other'))
    return t('msg.pat', { who, target })
  })

  let avatarClickTimer: ReturnType<typeof setTimeout> | null = null
  let lastAvatarClick = 0

  function onAvatarClick () {

    if (props.message.senderId === 'system') return
    const now = Date.now()
    const isDouble = now - lastAvatarClick < 300
    lastAvatarClick = now
    if (isDouble) {
      if (avatarClickTimer) { clearTimeout(avatarClickTimer); avatarClickTimer = null }
      if (!isMe.value) {
        emit('pat', props.message)
      }
      return
    }

    if (avatarClickTimer) clearTimeout(avatarClickTimer)
    avatarClickTimer = setTimeout(() => {
      avatarClickTimer = null
      if (!isMe.value) emit('avatarTap', props.message)
    }, 300)
  }

  onBeforeUnmount(() => {
    if (avatarClickTimer) { clearTimeout(avatarClickTimer); avatarClickTimer = null }
  })

  function onContextMenu (e: MouseEvent) {
    if (pressTimer) {
      clearTimeout(pressTimer)
      pressTimer = null
    }
    // 菜单已打开时不重复触发
    if (menuOpen.value) return
    lastPoint.value = { x: e.clientX, y: e.clientY }
    menuOpen.value = true
  }

  function onDown (e: PointerEvent) {
    // 复位可能残留的菜单状态，确保下一次长按能重新打开
    if (menuOpen.value) menuOpen.value = false
    if (pressTimer) {
      clearTimeout(pressTimer)
      pressTimer = null
    }
    // 桌面鼠标左键不触发长按菜单：长按菜单只用于触屏/触控笔，
    // 否则慢一点的点击会先弹出菜单并拦截图片预览等点击操作（桌面右键已有 contextmenu）。
    if (e.pointerType === 'mouse') return
    startPoint.value = { x: e.clientX, y: e.clientY }
    lastPoint.value = { x: e.clientX, y: e.clientY }
    pressTimer = setTimeout(() => {
      pressTimer = null
      menuOpen.value = true
    }, 500)
  }

  function onUp () {
    if (pressTimer) {
      clearTimeout(pressTimer)
      pressTimer = null
    }
  }

  const lastPoint = ref({ x: 0, y: 0 })
  const startPoint = ref({ x: 0, y: 0 })

  function onMove (e: PointerEvent) {
    if (!pressTimer) return
    const dx = Math.abs(e.clientX - startPoint.value.x)
    const dy = Math.abs(e.clientY - startPoint.value.y)
    if (dx > 14 || dy > 14) onUp()
  }

  onBeforeUnmount(() => {
    if (pressTimer) clearTimeout(pressTimer)
    if (imgFallback) clearTimeout(imgFallback)
    if (audio) {
      audio.pause()
      audio = null
    }
  })

  function toggleSelect () {
    emit('select', props.message)
    menuOpen.value = false
  }

  function onRowCapture (e: MouseEvent) {
    if (!props.selectMode) return
    e.stopPropagation()
    e.preventDefault()
    emit('select', props.message)
  }

  async function downloadFile () {
    const id = props.message.imageId
    if (!id) {
      menuOpen.value = false
      return
    }
    try {
      await downloadFileById(id, props.message.fileName)
    } catch {
      if (await isFileExpired(id)) expired.value = true
    }
    menuOpen.value = false
  }

  async function favorite () {
    menuOpen.value = false
    try {
      const res = await api.post('/favorites', {
        targetType: 'message',
        targetId: props.message.id,
        title: props.senderName,
        preview: unescape(props.message.content).slice(0, 60),
      })
      emit('favorite', props.message, res.data?.toggled ? 'added' : 'removed')
    } catch (error: any) {
      emit('favorite', props.message, 'failed', error?.response?.data?.error ?? t('msg.fav.fail'))
    }
  }

  async function copy () {
    try {
      // 复制给用户的是「看到的文字」：历史实体先解码，否则粘贴出来是 &amp;
      const text = unescape(props.message.content)
      const ok = await copyText(text)
      if (ok) emit('copied', text)
      menuOpen.value = false
    } catch {
      menuOpen.value = false
    }
  }

  function fmt (bytes?: number | null) {
    return formatFileSize(bytes)
  }

  const dlProgress = ref<DownloadProgress | null>(null)
  const dlSpeedText = computed(() => {
    const s = dlProgress.value?.speed
    if (s == null) return '…'
    return s >= 1048576 ? `${(s / 1048576).toFixed(1)} MB/s` : `${Math.max(1, Math.round(s / 1024))} KB/s`
  })
  const dlPercentText = computed(() => {
    const p = dlProgress.value?.percent
    return p == null ? '—' : `${Math.floor(p)}%`
  })

  function onFileClick () {
    if (expired.value) return
    if (mediaFile.value) {
      emit('preview', props.message)
      return
    }
    void download()
  }

  async function download () {
    const id = props.message.imageId
    if (!id || expired.value) return
    dlProgress.value = { loaded: 0, total: null, percent: null, speed: null, done: false }
    let failed = false
    try {
      await downloadFileById(id, props.message.fileName, p => {
        dlProgress.value = p
      })
    } catch {
      failed = true
    }
    if (failed) {
      dlProgress.value = null
      if (await isFileExpired(id)) expired.value = true
      return
    }

    setTimeout(() => { dlProgress.value = null }, 1500)
  }

  const voiceUrl = ref('')

  watchEffect((onCleanup) => {
    if (props.message.type !== 'voice') return
    const id = props.message.imageId
    if (id) {
      let alive = true
      onCleanup(() => { alive = false })
      expired.value = false
      voiceUrl.value = ''
      fileUrl(id).then(async u => {
        if (!alive) return
        voiceUrl.value = u
        if (!u && await isFileExpired(id) && alive) {
          expired.value = true
        }
      })
    } else {
      const c = props.message.content ?? ''

      voiceUrl.value = c.startsWith('/api/files/') || c.startsWith('/files/') ? c : ''
    }
  })

  const playing = ref(false)
  let audio: HTMLAudioElement | null = null

  function togglePlay () {
    if (!voiceUrl.value) return
    if (playing.value && audio) {
      audio.pause()
      playing.value = false
      return
    }
    audio ??= Object.assign(new Audio(), {
      onended: () => {
        playing.value = false
      },
    })
    audio.src = voiceUrl.value
    audio.play().then(() => {
      playing.value = true
    }).catch(() => {
      playing.value = false
    })
  }

  onBeforeUnmount(() => {
    audio?.pause()
    audio = null
  })
</script>

<style scoped>
.wx-system-row {
  padding: 4px 12px;
  text-align: center;
}

.wx-system-text {
  font-size: 12px;
  color: rgb(var(--v-theme-wechat-text-secondary));
  background: rgba(128, 128, 128, 0.08);
  border-radius: 4px;
  padding: 2px 8px;
  display: inline-block;
}

.wx-bubble-row {
  display: flex;
  gap: 8px;
  padding: 3px 18px;
  position: relative;
  align-items: flex-start;

  user-select: none;
  -webkit-user-select: none;
  -webkit-touch-callout: none;
}

.wx-bubble-row--me {
  flex-direction: row-reverse;
}

.wx-bubble-row--selected {
  background: rgba(7, 193, 96, 0.10);
  border-radius: 6px;
}
.wx-bubble-row--selected .wx-bubble {
  box-shadow: 0 0 0 2px rgba(7, 193, 96, 0.35);
}

.wx-bubble-row--selecting {
  padding-right: 44px;
  cursor: pointer;
}
.wx-sel-check {
  position: absolute;
  right: 10px;
  top: 50%;
  transform: translateY(-50%);
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: 2px solid rgb(var(--v-theme-wechat-text-secondary, #9aa0a6));
  display: inline-flex;
  align-items: center;
  justify-content: center;
  pointer-events: none;
  transition: background 0.15s ease, border-color 0.15s ease;
}
.wx-sel-check.on {
  background: rgb(var(--v-theme-primary, #07c160));
  border-color: rgb(var(--v-theme-primary, #07c160));
  color: #fff;
}

.wx-bubble-col {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
  max-width: min(72%, 560px);
}

.wx-bubble-row--me .wx-bubble-col {
  align-items: flex-end;
}

.wx-bubble-avatar {
  flex: 0 0 auto;
  border-radius: 4px;
}

.wx-sys-bubble-avatar {
  background: linear-gradient(135deg, #ff9d3c, #f25c05) !important;
}

.wx-avatar-zone {
  flex: 0 0 auto;
  cursor: pointer;
  touch-action: manipulation;
}

.wx-bubble-avatar :deep(img) {
  width: 100%;
  height: 100%;
  object-fit: cover;
  display: block;
}
.wx-bubble-avatar :deep(span) {
  font-size: 20px;
  font-weight: 500;
  line-height: 1;
}

.wx-bubble {
  position: relative;

  text-indent: 0;
  padding: 7px 11px;
  border-radius: 5px;
  font-size: 14px;
  line-height: 1.55;
  word-break: break-word;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  max-width: 100%;
  box-shadow: 0 1px 1px rgba(0, 0, 0, 0.04);
}

.wx-bubble--other {
  background: rgb(var(--v-theme-wechat-bubble-other));
  color: rgb(var(--v-theme-wechat-text-primary));
}

.wx-bubble--other::before {
  content: '';
  position: absolute;
  top: 12px;
  left: -5px;
  width: 0;
  height: 0;
  border-top: 5px solid transparent;
  border-bottom: 5px solid transparent;

  border-right: 5px solid rgb(var(--v-theme-wechat-bubble-other));
}

.wx-bubble--me {
  background: rgb(var(--v-theme-wechat-bubble-me));
  color: rgb(var(--v-theme-wechat-text-primary));
}

.wx-bubble--me::before {
  content: '';
  position: absolute;
  top: 12px;
  right: -5px;
  width: 0;
  height: 0;
  border-top: 5px solid transparent;
  border-bottom: 5px solid transparent;
  border-left: 5px solid rgb(var(--v-theme-wechat-bubble-me));
}

.wx-bubble-time {
  font-size: 11px;
  line-height: 1;
  color: rgb(var(--v-theme-wechat-text-secondary));
  padding: 0 2px;
  opacity: 0.75;
}

.wx-send-state {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  align-self: center;
  min-width: 18px;
}

.wx-send-fail {
  display: flex;
  cursor: pointer;
  line-height: 1;
}

.wx-send-spin {
  width: 14px;
  height: 14px;
  border: 2px solid rgb(var(--v-theme-on-surface), 0.18);
  border-top-color: rgb(var(--v-theme-primary));
  border-radius: 50%;
  animation: wx-spin 0.7s linear infinite;
}

@keyframes wx-spin {
  to { transform: rotate(360deg); }
}

@media (prefers-reduced-motion: reduce) {
  .wx-send-spin {
    animation: none;
  }
}

.wx-bubble--pending {
  opacity: 0.62;
}

.wx-sender-name {
  font-size: 12px;
  color: rgb(var(--v-theme-wechat-text-secondary));
}

.wx-text {
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}

.wx-mention {
  color: rgb(var(--v-theme-primary));
  font-weight: 600;
}

.wx-media {
  position: relative;
  max-width: 100%;
}

.wx-img-btn {
  padding: 2px;
}

.wx-img {
  display: block;

  width: auto;
  height: auto;
  max-width: min(240px, 100%);
  max-height: 240px;
  object-fit: contain;
  background: rgba(128, 128, 128, 0.08);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
  cursor: zoom-in;
}

.wx-img.wx-img-fade:not(.is-loaded) {
  min-width: min(120px, 100%);
  min-height: min(120px, 100%);
}

.wx-img-fade {
  opacity: 0;
  transform: scale(0.98);
  transition:
    opacity var(--wx-dur-md) var(--wx-ease-out),
    transform var(--wx-dur-md) var(--wx-ease-out);
}

.wx-img-fade.is-loaded {
  opacity: 1;
  transform: scale(1);
}

@media (prefers-reduced-motion: reduce) {
  .wx-img-fade {
    transition: none;
  }
}

.wx-voice-wave {
  font-size: 13px;
}

.wx-sticker {
  font-size: 40px;
}

.wx-quote {
  border-left: 3px solid rgb(var(--v-theme-wechat-divider));
  padding: 4px 8px;
  margin-bottom: 4px;
  font-size: 13px;
  color: rgb(var(--v-theme-wechat-text-secondary));
  background: rgba(128, 128, 128, 0.08);
  border-radius: 4px;
}

.wx-file-card {
  width: 260px;
  min-width: 0;
  max-width: 100%;
  height: 64px;
  padding: 10px 8px 10px 12px;
  gap: 8px;
  overflow: hidden;
  position: relative;
  box-sizing: border-box;
  align-items: center;
}

.wx-file-icon {
  flex: 0 0 auto;
}

.wx-file-info {
  display: flex;
  flex: 1 1 0;
  flex-direction: column;
  justify-content: center;
  gap: 2px;
  min-width: 0;
  overflow: hidden;
  text-align: left;
}

.wx-file-name,
.wx-file-meta {
  display: block;
  width: 100%;
  max-width: 100%;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.wx-file-name {
  line-height: 1.35;
}

.wx-file-actions {
  display: flex;
  flex: 0 0 auto;
  align-items: center;
  gap: 0;
  height: 100%;
}

.wx-file-actions :deep(.v-btn) {
  flex: 0 0 auto;
  width: 32px;
  height: 32px;
  min-width: 32px;
  margin: 0;
}

.wx-file-card .wx-dl-progress {
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  border-radius: 0 0 8px 8px;
  opacity: 0.9;
}

.wx-file-card.is-downloading {
  outline: 1px solid rgb(var(--v-theme-primary));
  outline-offset: -1px;
}

.wx-file-card.is-expired {
  cursor: default;
}

.wx-file-expired {
  color: #d93025;
  font-size: 13px;
  font-weight: 600;
  line-height: 1.4;
  word-break: break-word;
}

.wx-file-expired--media {
  display: inline-block;
  padding: 10px 14px;
  border-radius: 8px;
  background: rgba(217, 48, 37, 0.08);
  border: 1px solid rgba(217, 48, 37, 0.28);
}

.wx-bubble .wx-file-expired,
.wx-file-card .wx-file-expired {
  display: inline-block;
  padding: 1px 6px;
  border-radius: 4px;
  background: rgba(255, 255, 255, 0.82);
}
</style>
