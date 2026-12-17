<template>
  <v-sheet class="wx-chat-surface wx-panes" flat>
    <div class="wx-pane-bar wx-chat-bar">
      <v-btn v-if="isMobile" icon="mdi-arrow-left" variant="text" @click="smartBack({ name: 'me' })" />
      <v-toolbar-title class="text-body-large font-weight-medium">{{ t('settings.profile') }}</v-toolbar-title>
    </div>

    <div class="wx-profile-bg flex-grow-1 overflow-y-auto wx-scroll">

      <div class="wx-profile-head">
        <button class="wx-avatar-upload" :title="t('profile.avatar.upload.tip')" type="button" @click="openAvatarDialog">
          <user-avatar :nickname="auth.user?.nickname" :size="72" :src="auth.user?.avatar" />

          <span class="wx-avatar-mask">
            <v-icon icon="mdi-link-variant" size="20" />
          </span>
        </button>

        <div class="flex-grow-1" style="min-width: 0">
          <div class="text-headline-small font-weight-medium text-truncate">{{ auth.user?.nickname }}</div>
          <div class="text-body-small text-medium-emphasis">{{ t('me.wxid') }}：{{ auth.user?.wxId || '-' }}</div>

          <div v-if="auth.user?.signature" class="text-body-small text-medium-emphasis text-truncate">
            {{ auth.user.signature }}
          </div>
        </div>

        <v-btn
          icon="mdi-qrcode"
          size="small"
          :title="t('profile.myQr')"
          variant="text"
          @click="qrDialog = true"
        />
      </div>

      <v-list bg-color="surface" class="wx-profile-list">
        <v-list-item @click="nameDialog = true">
          <v-list-item-title>{{ t('profile.name') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ auth.user?.nickname }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="genderDialog = true">
          <v-list-item-title>{{ t('me.gender') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ genderText }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="regionDialog = true">
          <v-list-item-title>{{ t('me.region') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ auth.user?.region || t('profile.unset') }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item>
          <v-list-item-title>{{ t('me.phone') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ maskedPhone }}</span>
          </template>
        </v-list-item>

        <v-list-item v-if="auth.user?.email">
          <v-list-item-title>{{ t('account.email') }}</v-list-item-title>
          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1 text-truncate" style="max-width: 60vw">{{ auth.user.email }}</span>
          </template>
        </v-list-item>

        <v-list-item @click="qrDialog = true">
          <v-list-item-title>{{ t('profile.myQr') }}</v-list-item-title>

          <template #append>
            <v-icon icon="mdi-qrcode" size="small" />
            <v-icon class="ml-1" icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="signatureDialog = true">
          <v-list-item-title>{{ t('profile.signature') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1 text-truncate" style="max-width: 220px">
              {{ auth.user?.signature || t('profile.unset') }}
            </span>

            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

      </v-list>

      <div class="pa-4" />
    </div>

    <v-dialog v-model="nameDialog" max-width="340">
      <v-card>
        <v-card-title class="text-body-large">{{ t('profile.name.edit') }}</v-card-title>

        <v-card-text>
          <v-text-field
            v-model="nameDraft"
            autofocus
            counter="20"
            hide-details="auto"
            maxlength="20"
            :placeholder="t('profile.name.hint')"
            variant="plain"
          />

          <div class="text-body-small text-medium-emphasis">{{ t('profile.name.hint') }}</div>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" :disabled="!nameValid" variant="text" @click="saveName">{{ t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="genderDialog" max-width="320">
      <v-card>
        <v-card-title class="text-body-large">{{ t('profile.gender.set') }}</v-card-title>

        <v-list density="compact">
          <v-list-item v-for="g in genderOptions" :key="g.value" @click="pickGender(g.value)">
            <v-list-item-title>{{ g.title }}</v-list-item-title>

            <template #append>
              <v-icon v-if="auth.user?.gender === g.value" color="primary" icon="mdi-check" />
            </template>
          </v-list-item>
        </v-list>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="genderDialog = false">{{ t('profile.done') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="regionDialog" max-width="340">
      <v-card>
        <v-card-title class="text-body-large">{{ t('profile.region.set') }}</v-card-title>

        <v-card-text>
          <v-select
            v-model="regionDraft"
            :items="regions"
            :label="t('profile.region.label')"
            variant="plain"
          />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="saveRegion">{{ t('profile.done') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="signatureDialog" max-width="340">
      <v-card>
        <v-card-title class="text-body-large">{{ t('me.signature') }}</v-card-title>

        <v-card-text>
          <v-textarea
            v-model="signatureDraft"
            autofocus
            counter="30"
            hide-details="auto"
            maxlength="30"
            :placeholder="t('profile.signature')"
            rows="2"
            variant="plain"
          />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="saveSignature">{{ t('profile.done') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="qrDialog" max-width="340">
      <v-card class="text-center pa-4">
        <div class="text-title-large mb-3">{{ t('profile.myQr') }}</div>

        <user-avatar :nickname="auth.user?.nickname" :size="64" :src="auth.user?.avatar" />

        <div class="font-weight-medium mb-3">{{ auth.user?.nickname }}</div>

        <div class="d-inline-block pa-3 rounded-lg" style="background: #fff">
          <img v-if="myQr" :alt="t('profile.myQr')" :src="myQr" style="width: 200px; height: 200px">
          <v-progress-circular v-else color="primary" indeterminate />
        </div>

        <div class="text-body-small text-medium-emphasis mt-3">
          {{ t('profile.qr.hint') }}
        </div>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="qrDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="avatarDialog" max-width="400">
      <v-card>
        <v-card-title class="text-body-large">{{ t('profile.avatar.edit') }}</v-card-title>

        <v-card-text>
          <div class="text-body-small text-medium-emphasis mb-3">
            {{ t('profile.avatar.hint') }}
          </div>

          <div class="d-flex align-center gap-4">
            <user-avatar
              v-if="avatarPreview"
              :nickname="auth.user?.nickname"
              :size="72"
              :src="avatarPreview"
            />

            <div v-else class="text-body-small text-medium-emphasis">
              {{ avatarBusy ? t('profile.avatar.uploading') : t('profile.avatar.pick') }}
            </div>
          </div>

          <v-btn
            block
            class="mt-4"
            color="primary"
            :loading="avatarBusy"
            prepend-icon="mdi-camera"
            variant="flat"
            @click="pickAvatarFile"
          >
            {{ t('profile.avatar.choose') }}
          </v-btn>

          <input
            ref="avatarInput"
            accept="image/*"
            class="d-none"
            type="file"
            @change="onAvatarFile"
          >
        </v-card-text>

        <v-card-actions>
          <v-btn v-if="!!auth.user?.avatar" variant="text" @click="clearAvatar">{{ t('profile.avatar.clear') }}</v-btn>
          <v-spacer />
          <v-btn variant="text" @click="avatarDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!avatarUploaded || avatarBusy" @click="saveAvatar">{{ t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-snackbar v-model="snack" :timeout="1800">{{ snackMsg }}</v-snackbar>

    <slider-captcha ref="sliderRef" @success="onSliderPass" @close="onSliderClose" />
  </v-sheet>
</template>

<script setup lang="ts">
  import QRCode from 'qrcode'
  import { computed, onBeforeUnmount, ref, watch } from 'vue'
  import { useRouter } from 'vue-router'
  import type { User } from '@/types'
  import UserAvatar from '@/components/UserAvatar.vue'
  import SliderCaptcha from '@/components/SliderCaptcha.vue'
  import { api } from '@/lib/api'
  import { t } from '@/lib/i18n'
  import { uploadSmart } from '@/lib/upload'
  import { isPageMode } from '@/lib/device'
  import { useSmartBack } from '@/lib/nav'
  import { fileUrl } from '@/lib/files'
  import { compressImage } from '@/lib/imgCompress'
  import { avatarColor } from '@/lib/utils'
  import { useAuthStore } from '@/stores/auth'

  const router = useRouter()
  const smartBack = useSmartBack()
  const auth = useAuthStore()

  const sliderRef = ref<{ open: () => void } | null>(null)

  let pendingProfileWrite: { payload: Record<string, unknown>, msg: string } | null = null

  const isMobile = isPageMode
  const meId = computed(() => auth.user?.id ?? 'me')

  const genderText = computed(() => {
    const g = auth.user?.gender
    return g === 'male' ? t('profile.gender.male') : (g === 'female' ? t('profile.gender.female') : t('profile.unset'))
  })

  const maskedPhone = computed(() => {
    const p = auth.user?.phone ?? ''
    return p.length >= 11 ? `${p.slice(0, 3)}****${p.slice(7)}` : p
  })

  const snack = ref(false)
  const snackMsg = ref('')
  function toast (msg: string) {
    snackMsg.value = msg
    snack.value = true
  }

  function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

  const nameDialog = ref(false)
  const genderDialog = ref(false)
  const regionDialog = ref(false)
  const signatureDialog = ref(false)
  const qrDialog = ref(false)

  const nameDraft = ref('')
  const regionDraft = ref('')
  const signatureDraft = ref('')

  const nameValid = computed(() => nameDraft.value.trim().length > 0 && nameDraft.value.trim() !== auth.user?.nickname)

  const genderOptions = computed(() => [
    { title: t('profile.gender.male'), value: 'male' as const },
    { title: t('profile.gender.female'), value: 'female' as const },
  ])

  const regions = computed(() => [
    t('profile.region.cn'), t('profile.region.hk'), t('profile.region.mo'), t('profile.region.tw'),
    t('profile.region.sg'), t('profile.region.us'), t('profile.region.jp'),
  ])

  watch(nameDialog, v => {
    if (v) nameDraft.value = auth.user?.nickname ?? ''
  })
  watch(regionDialog, v => {
    if (v) regionDraft.value = auth.user?.region || t('profile.region.cn')
  })
  watch(signatureDialog, v => {
    if (v) signatureDraft.value = auth.user?.signature ?? ''
  })

  const avatarDialog = ref(false)
  const avatarPreview = ref('')
  const avatarBusy = ref(false)
  const avatarInput = ref<HTMLInputElement | null>(null)

  const avatarUploaded = ref('')
  let avatarObjectUrl = ''

  function pickAvatarFile () {
    avatarInput.value?.click()
  }

  async function onAvatarFile (e: Event) {
    const input = e.target as HTMLInputElement
    const file = input.files?.[0]
    input.value = ''
    if (!file) return

    // 本地预判：类型 + 大小（与后端默认 10MB 上限一致，避免白传大文件；后端 files-config.json 的 MaxAvatarBytes 管理端可调，前端这里是上传前的快筛）
    if (!file.type.startsWith('image/')) {
      toast(t('profile.avatar.notImage'))
      return
    }
    if (file.size > 10 * 1024 * 1024) {
      toast(t('profile.avatar.tooBig'))
      return
    }

    const upload = await compressImage(file, 512, 0.85)
    if (avatarObjectUrl) {
      URL.revokeObjectURL(avatarObjectUrl); avatarObjectUrl = ''
    }
    avatarObjectUrl = URL.createObjectURL(upload)
    avatarPreview.value = avatarObjectUrl

    avatarBusy.value = true
    try {
      const meta = await uploadSmart(upload, { kind: 'avatar' })
      const id = meta.id
      if (!id) throw new Error(t('upload.noFileId'))

      avatarUploaded.value = id
      const blob = await fileUrl(id).catch(() => '')
      if (blob) {
        if (avatarObjectUrl) {
          URL.revokeObjectURL(avatarObjectUrl); avatarObjectUrl = ''
        }
        avatarPreview.value = blob
      }
    } catch (error: any) {
      avatarUploaded.value = ''
      toast(error?.response?.data?.error ?? t('profile.avatar.fail'))
    } finally {
      avatarBusy.value = false
    }
  }

  function openAvatarDialog () {
    avatarPreview.value = ''
    avatarUploaded.value = ''
    if (avatarObjectUrl) {
      URL.revokeObjectURL(avatarObjectUrl); avatarObjectUrl = ''
    }
    avatarDialog.value = true
  }

  async function saveAvatar () {
    if (!avatarUploaded.value || avatarBusy.value) return

    const ok = await patch({ avatar: avatarUploaded.value }, t('profile.avatar.updated'))
    if (ok) {
      avatarDialog.value = false
      resetAvatarPicker()
    }
  }

  async function clearAvatar () {
    const ok = await patch({ avatar: '' }, t('profile.avatar.cleared'))
    if (ok) {
      avatarDialog.value = false
      resetAvatarPicker()
    }
  }

  function resetAvatarPicker () {
    if (avatarObjectUrl) {
      URL.revokeObjectURL(avatarObjectUrl); avatarObjectUrl = ''
    }
    avatarUploaded.value = ''
    avatarPreview.value = ''
  }

  onBeforeUnmount(() => {
    if (avatarObjectUrl) URL.revokeObjectURL(avatarObjectUrl)
  })

  async function patch (payload: Record<string, unknown>, msg: string): Promise<boolean> {
    try {
      const res = await api.put('/users/me', payload)
      applyProfile(res.data as Partial<User>, msg)
      return true
    } catch (error: any) {
      // 服务端要求人机验证（改昵称/签名/头像等身份字段）：弹滑块，通过后带一次性 passToken 重试。安全由服务端强制 —— 这里只是把验证界面呈现出来，删掉这段 JS 也绕不过去。
      if (error?.response?.data?.needCaptcha) {
        pendingProfileWrite = { payload, msg }
        sliderRef.value?.open()
        return false
      }
      toast(error?.response?.data?.error ?? t('profile.save.fail'))
      return false
    }
  }

  function onSliderPass (passToken: string) {
    const job = pendingProfileWrite
    pendingProfileWrite = null
    if (!job) return
    void (async () => {
      await sleep(1500)
      try {
        const res = await api.put('/users/me', { ...job.payload, passToken })
        applyProfile(res.data as Partial<User>, job.msg)

        if (typeof job.payload.avatar === 'string') {
          avatarDialog.value = false
          resetAvatarPicker()
        }
      } catch (error: any) {
        if (error?.response?.data?.needCaptcha) {
          pendingProfileWrite = job
          sliderRef.value?.open()
          return
        }
        toast(error?.response?.data?.error ?? t('profile.save.fail'))
      }
    })()
  }

  function onSliderClose () {
    pendingProfileWrite = null
  }

  function applyProfile (data: Partial<User>, msg: string) {
    if (auth.user) {
      auth.user = {
        ...auth.user,
        ...data,
        id: (auth.user as User).id,
      } as User
    } else {
      auth.user = data as User
    }
    toast(msg)
  }

  function saveName () {
    const name = nameDraft.value.trim()
    if (!name) return
    nameDialog.value = false
    void patch({ nickname: name }, t('profile.name.updated'))
  }

  function pickGender (value: 'male' | 'female') {
    void patch({ gender: value }, t('profile.gender.updated'))
  }

  function saveRegion () {
    regionDialog.value = false
    void patch({ region: regionDraft.value }, t('profile.region.updated'))
  }

  function saveSignature () {
    signatureDialog.value = false
    void patch({ signature: signatureDraft.value.trim() }, t('profile.signature.updated'))
  }

  const myQr = ref('')
  watch(qrDialog, v => {
    if (!v) return
    myQr.value = ''
    QRCode.toDataURL(`wxapp://user/${auth.user?.id}`, { width: 200, margin: 1 })
      .then(url => {
        myQr.value = url
      })
      .catch(() => {  })
  })
</script>

<style scoped>
.wx-profile-bg {
  background: rgb(var(--v-theme-wechat-chat-bg));
}

.wx-profile-head {
  display: flex;
  align-items: center;
  gap: 16px;
  margin: 12px;
  padding: 18px 16px;
  background: rgb(var(--v-theme-surface));
  border-radius: 10px;
  min-width: 0;
}

.wx-avatar-upload {
  position: relative;
  border: none;
  background: transparent;
  padding: 0;
  cursor: pointer;
  border-radius: 8px;
}

.wx-avatar-mask {
  position: absolute;
  inset: 0;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 8px;
  background: rgba(0, 0, 0, 0.42);
  color: #fff;
  opacity: 0;
  transition: opacity 0.15s;
}

.wx-avatar-upload:hover .wx-avatar-mask {
  opacity: 1;
}

.wx-upload-bar {
  margin: 0 12px 8px;
  padding: 8px 12px;
  background: rgb(var(--v-theme-surface));
  border-radius: 8px;
}

.wx-profile-list {
  margin: 0 12px;
  border-radius: 10px;
  overflow: hidden;
}
</style>
