<template>
  <v-card variant="outlined" class="pa-4 mb-3">
    <div class="d-flex ga-3">
      <user-avatar
        :alt="m.author?.nickname"
        :nickname="m.author?.nickname"
        :size="display.lgAndUp.value ? 44 : 40"
        :src="m.author?.avatar"
      />
      <div class="flex-grow-1 d-flex flex-column ga-2" style="min-width: 0">
        <div class="d-flex justify-space-between align-center">
          <span class="text-body-1 font-weight-medium text-truncate">{{ m.author?.nickname }}</span>
          <span class="text-caption text-medium-emphasis flex-shrink-0 ml-2">{{ timeLabel(m.createdAt) }}</span>
        </div>
        <p v-if="m.text" class="ma-0 text-body-1" style="white-space: pre-wrap">{{ m.text }}</p>
        <div v-if="resolvedImages.length > 0" class="d-flex flex-wrap ga-1">
          <v-img
            v-for="(img, i) in resolvedImages"
            :key="i"
            :alt="t('moments.img', { n: i + 1 })"
            height="96"
            width="96"
            cover
            rounded="md"
            :src="img"
            @click="emit('preview', img)"
          />
        </div>
        <v-chip v-if="likeNames" color="primary" variant="tonal" size="small" prepend-icon="mdi-heart">{{ likeNames }}</v-chip>
        <v-sheet v-if="m.comments.length > 0" color="surface-variant" rounded="lg" class="pa-2 d-flex flex-column ga-1">
          <div v-for="c in m.comments" :key="c.id" class="text-body-2">
            <strong>{{ c.nickname }}</strong>
            <span class="text-medium-emphasis ml-1">{{ c.text }}</span>
          </div>
        </v-sheet>
        <div class="d-flex flex-wrap">
          <v-btn
            :prepend-icon="likedByMe ? 'mdi-heart' : 'mdi-heart-outline'"
            color="primary"
            density="comfortable"
            size="small"
            variant="text"
            @click="toggleLike"
          >{{ t('moments.like') }}</v-btn>
          <v-btn prepend-icon="mdi-comment-outline" density="comfortable" size="small" variant="text" @click="emit('comment', m)">{{ t('moments.comment') }}</v-btn>
          <v-btn v-if="m.author?.id === meId" color="error" density="comfortable" prepend-icon="mdi-delete-outline" size="small" variant="text" @click="emit('delete', m)">{{ t('moments.delete') }}</v-btn>
        </div>
      </div>
    </div>
  </v-card>
</template>

<script setup lang="ts">
  import type { Moment } from '@/types'
  import { computed, onMounted, ref, watch } from 'vue'
  import { useDisplay } from 'vuetify'
  import UserAvatar from '@/components/UserAvatar.vue'
  import { fileUrl } from '@/lib/files'
  import { t } from '@/lib/i18n'
  import { timeLabel } from '@/lib/utils'

  const props = defineProps<{
    moment: Moment
    meId: string
  }>()

  const emit = defineEmits<{
    preview: [url: string]
    comment: [m: Moment]
    like: [m: Moment]
    unlike: [m: Moment]
    delete: [m: Moment]
  }>()

  const display = useDisplay()

  const m = computed(() => props.moment)

  const resolvedImages = ref<string[]>([])

  async function resolveImages () {
    const ids = props.moment.images ?? []
    resolvedImages.value = await Promise.all(ids.map(id => {
      const s = (id ?? '').trim()
      // 已是可渲染地址则直接用（兼容历史数据）
      if (/^(https?:|data:|blob:|\/)/i.test(s)) return s
      return fileUrl(s).catch(() => '')
    }))
    resolvedImages.value = resolvedImages.value.filter(u => u.length > 0)
  }

watch(
  () => (props.moment.images ?? []).join('\u0000'),
  () => { void resolveImages() },
)
  onMounted(resolveImages)

  const cols = computed(() => {
    if (display.lgAndUp.value) return 5
    if (display.mdAndUp.value) return 4
    return 3
  })

  const likeNames = computed(() =>
    props.moment.likes.map(l => l.nickname).join('、'),
  )

  const likedByMe = computed(() =>
    props.moment.likes.some(l => l.userId === props.meId),
  )

  function toggleLike () {
    if (likedByMe.value) emit('unlike', props.moment)
    else emit('like', props.moment)
  }
</script>
