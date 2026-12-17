<template>
  <div
    class="user-avatar"
    :class="{ 'user-avatar--circle': circle, 'user-avatar--gradient': variant === 'gradient' }"
    :style="{ width: size + 'px', height: size + 'px', background: bgStyle, borderRadius: radius }"
  >
    <img v-if="resolvedSrc" :alt="alt || nickname || ''" :src="resolvedSrc" loading="lazy" decoding="async">
    <span v-else :style="{ fontSize: Math.round(size * 0.42) + 'px' }">{{ initial }}</span>
  </div>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from 'vue'
  import { fileUrl } from '@/lib/files'
  import { avatarColor, avatarGradient, avatarInitial } from '@/lib/utils'

  const props = withDefaults(defineProps<{
    nickname?: string | null
    src?: string | null | undefined
    size?: number
    alt?: string

    circle?: boolean

    variant?: 'solid' | 'gradient'
  }>(), { nickname: '', src: '', size: 40, alt: '', circle: true, variant: 'solid' })

  const size = computed(() => Number(props.size) || 40)
  const initial = computed(() => avatarInitial(props.nickname))

  const bgStyle = computed(() =>
    (props.variant === 'gradient' ? avatarGradient : avatarColor)(props.nickname ?? ''))

  const radius = computed(() => '50%')

  const resolvedSrc = ref('')

  async function resolve (raw: string | null) {
    const s = (raw ?? '').trim()
    if (!s) {
      resolvedSrc.value = ''
      return
    }
    // 已是可直接渲染的地址：原样用（兼容历史数据里存 URL 的情况）
    if (/^(https?:|data:|blob:|\/)/i.test(s)) {
      resolvedSrc.value = s
      return
    }

    resolvedSrc.value = await fileUrl(s).catch(() => '')
  }

  watch(() => props.src, v => {
    void resolve(v ?? '')
  }, { immediate: true })
</script>

<style scoped>
.user-avatar {
  flex: 0 0 auto;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  border-radius: 50%;
  color: #fff;
  font-weight: 500;
  user-select: none;
  box-shadow: inset 0 0 0 1px rgba(0, 0, 0, 0.05);
}

.user-avatar img {
  width: 100%;
  height: 100%;
  object-fit: cover;
  border-radius: 50%;
}
</style>
