<script setup lang="ts">

import { computed, onMounted, reactive, ref } from 'vue'

import { localizedOptions, t } from '../i18n'
import { getSecurity, putSecurity, sendTestEmail, type SecurityConfig, type SmtpProvider } from '../api'
import { showToast, toastError } from '../toast'

const loading = ref(false)
const saving = ref(false)
const booted = ref(false)
const clearPass = ref(false)

interface SecurityForm extends Omit<SecurityConfig, 'smtpProviders'> {
  smtpPass: string
  cfApiToken: string
}

const form = reactive<SecurityForm>({
  hasRegisterKey: false,
  challengeMode: 'both',
  enableCaptcha: true,
  enableSlider: true,
  maxLoginAttempts: 5,
  lockoutMinutes: 10,
  authPerMinute: 10,
  apiPerMinute: 60,
  fwRequestsPerMinute: 600,
  fwMaxConcurrent: 50,
  fwBytesPerMinute: 1048576,
  fwBanThreshold: 5,
  fwBanMinutes: 30,
  floodMessagesPerMinute: 20,
  registerMode: 'direct',
  blockTempEmail: true,
  wxIdChangeCooldownDays: 30,
  smtpHost: '',
  smtpPort: 465,
  smtpUser: '',
  smtpFrom: '',
  smtpSsl: true,
  hasPass: false,
  siteName: '大面聊天',
  emailIpDailyLimit: 5,
  enableRegistration: true,
  enableMoments: true,
  enableFileTransfer: true,
  enableVoice: true,
  enableGroups: true,
  enableFriendAdd: true,
  enableFavorites: true,
  enableProfileEdit: true,
  maxDevicesPerUser: 5,
  autoCleanupEnabled: true,
  envCheckEnabled: true,
  envCheckStrict: false,
  messageRetentionDays: 7,
  maxMessagesPerConversation: 0,
  hasCfToken: false,
  cfZoneId: '',
  cfConfigured: false,
  statusPublic: true,
  statusShowCPU: true,
  statusShowMemory: true,
  statusShowStorage: true,
  statusShowNetwork: true,
  statusShowRuntime: true,
  statusShowCF: false,
  file: '',
  smtpPass: '',
  cfApiToken: '',
})

const registerKey = ref('')
const clearRegisterKey = ref(false)
const clearCfToken = ref(false)
const testingMail = ref(false)
const testTo = ref('')

async function sendTest (): Promise<void> {
  if (!canTestMail.value || testingMail.value) return
  testingMail.value = true
  try {
    const res = await sendTestEmail(testTo.value.trim())
    showToast(t('security.testEmailSent').replace('{to}', res.to))
  } catch (err) {
    toastError(err)
  } finally {
    testingMail.value = false
  }
}

const fwBytesMb = ref(1)

const featureSwitches = [
  { key: 'enableRegistration', label: 'security.feature.enableRegistration', hint: 'security.feature.enableRegistrationHint' },
  { key: 'enableMoments', label: 'security.feature.enableMoments', hint: 'security.feature.enableMomentsHint' },
  { key: 'enableFileTransfer', label: 'security.feature.enableFileTransfer', hint: 'security.feature.enableFileTransferHint' },
  { key: 'enableVoice', label: 'security.feature.enableVoice', hint: 'security.feature.enableVoiceHint' },
  { key: 'enableGroups', label: 'security.feature.enableGroups', hint: 'security.feature.enableGroupsHint' },
  { key: 'enableFriendAdd', label: 'security.feature.enableFriendAdd', hint: 'security.feature.enableFriendAddHint' },
  { key: 'enableFavorites', label: 'security.feature.enableFavorites', hint: 'security.feature.enableFavoritesHint' },
  { key: 'enableProfileEdit', label: 'security.feature.enableProfileEdit', hint: 'security.feature.enableProfileEditHint' },
] as const

const registerModeItems = localizedOptions('security.registerMode', ['direct', 'email'])
const challengeModeItems = localizedOptions('security.challengeMode', ['both', 'slider', 'captcha', 'off'])

const providers = ref<SmtpProvider[]>([])
const providerId = ref('auto')
const providerItems = computed(() => [
  { id: 'auto', label: t('security.provider.auto') },
  ...providers.value.map(p => ({ id: p.id, label: t(`security.provider.${p.id}`) })),
  { id: 'custom', label: t('security.provider.custom') },
])

function applyProvider (id: string): void {
  providerId.value = id
  if (id === 'auto') {
    form.smtpHost = ''
    form.smtpFrom = ''
    return
  }
  if (id === 'custom') return
  const p = providers.value.find(x => x.id === id)
  if (!p) return
  form.smtpHost = p.host
  form.smtpPort = p.port
  form.smtpSsl = p.ssl
  if (p.forceFrom) form.smtpFrom = form.smtpUser.trim()
}

function detectProvider (cfg: SecurityConfig): void {
  const host = (cfg.smtpHost || '').trim().toLowerCase()
  if (!host) {
    providerId.value = 'auto'
    return
  }
  const hit = providers.value.find(p => p.host.toLowerCase() === host)
  providerId.value = hit ? hit.id : 'custom'
}

const snapshot = ref('')

function serialize (): string {
  return JSON.stringify({
    challengeMode: form.challengeMode,
    registerKey: registerKey.value.trim(),
    clearRegisterKey: clearRegisterKey.value,
    maxLoginAttempts: Number(form.maxLoginAttempts),
    lockoutMinutes: Number(form.lockoutMinutes),
    authPerMinute: Number(form.authPerMinute),
    apiPerMinute: Number(form.apiPerMinute),
    fwRequestsPerMinute: Number(form.fwRequestsPerMinute),
    fwMaxConcurrent: Number(form.fwMaxConcurrent),
    fwBytesMb: Number(fwBytesMb.value),
    fwBanThreshold: Number(form.fwBanThreshold),
    fwBanMinutes: Number(form.fwBanMinutes),
    floodMessagesPerMinute: Number(form.floodMessagesPerMinute),
    registerMode: form.registerMode,
    blockTempEmail: form.blockTempEmail,
    wxIdChangeCooldownDays: Number(form.wxIdChangeCooldownDays),
    smtpHost: form.smtpHost.trim(),
    smtpPort: Number(form.smtpPort),
    smtpUser: form.smtpUser.trim(),
    smtpFrom: form.smtpFrom.trim(),
    smtpSsl: form.smtpSsl,
    smtpPass: form.smtpPass,
    clearPass: clearPass.value,
    siteName: form.siteName.trim(),
    emailIpDailyLimit: Number(form.emailIpDailyLimit),
    cfApiToken: form.cfApiToken.trim(),
    clearCfApiToken: clearCfToken.value,
    cfZoneId: form.cfZoneId.trim(),
    statusPublic: form.statusPublic,
    statusShowCPU: form.statusShowCPU,
    statusShowMemory: form.statusShowMemory,
    statusShowStorage: form.statusShowStorage,
    statusShowNetwork: form.statusShowNetwork,
    statusShowRuntime: form.statusShowRuntime,
    statusShowCF: form.statusShowCF,
    enableRegistration: form.enableRegistration,
    enableMoments: form.enableMoments,
    enableFileTransfer: form.enableFileTransfer,
    enableVoice: form.enableVoice,
    enableGroups: form.enableGroups,
    enableFriendAdd: form.enableFriendAdd,
    enableFavorites: form.enableFavorites,
    enableProfileEdit: form.enableProfileEdit,
    maxDevicesPerUser: Number(form.maxDevicesPerUser),
    autoCleanupEnabled: form.autoCleanupEnabled,
    envCheckEnabled: form.envCheckEnabled,
    envCheckStrict: form.envCheckStrict,
    messageRetentionDays: Number(form.messageRetentionDays),
    maxMessagesPerConversation: Number(form.maxMessagesPerConversation),
  })
}

const dirty = computed(() => booted.value && serialize() !== snapshot.value)
const canTestMail = computed(() => !saving.value && !dirty.value && !!form.hasPass && !!form.smtpUser)
const testMailHint = computed(() => {
  if (dirty.value) return t('security.testEmailNeedSave')
  if (!form.hasPass || !form.smtpUser) return t('security.testEmailNeedConfig')
  return t('security.testEmailHint')
})

function syncForm (cfg: SecurityConfig): void {
  const { smtpProviders: _providers, ...fields } = cfg
  Object.assign(form, fields)

  if (!challengeModeItems.some(i => i.value === form.challengeMode)) form.challengeMode = 'both'
  fwBytesMb.value = Math.max(1, Math.round(cfg.fwBytesPerMinute / 1048576))
  clearPass.value = false
  form.smtpPass = ''
  form.cfApiToken = ''
  clearCfToken.value = false
  registerKey.value = ''
  clearRegisterKey.value = false
  snapshot.value = serialize()
}

function discard (): void {
  if (saved.value) syncForm(saved.value)
}

const saved = ref<SecurityConfig | null>(null)

async function load (): Promise<void> {
  loading.value = true
  try {
    const cfg = await getSecurity()
    saved.value = cfg
    providers.value = cfg.smtpProviders ?? []
    syncForm(cfg)
    detectProvider(cfg)
    booted.value = true
  } catch (err) {
    toastError(err)
  } finally {
    loading.value = false
  }
}

async function save (): Promise<boolean> {
  saving.value = true
  try {
    const payload: Record<string, unknown> = {
      challengeMode: form.challengeMode,
      maxLoginAttempts: Number(form.maxLoginAttempts),
      lockoutMinutes: Number(form.lockoutMinutes),
      authPerMinute: Number(form.authPerMinute),
      apiPerMinute: Number(form.apiPerMinute),
      fwRequestsPerMinute: Number(form.fwRequestsPerMinute),
      fwMaxConcurrent: Number(form.fwMaxConcurrent),
      fwBytesPerMinute: Math.round(Number(fwBytesMb.value) * 1048576),
      fwBanThreshold: Number(form.fwBanThreshold),
      fwBanMinutes: Number(form.fwBanMinutes),
      floodMessagesPerMinute: Number(form.floodMessagesPerMinute),
      registerMode: form.registerMode,
      blockTempEmail: form.blockTempEmail,
      wxIdChangeCooldownDays: Number(form.wxIdChangeCooldownDays),
      smtpHost: form.smtpHost.trim(),
      smtpPort: Number(form.smtpPort),
      smtpUser: form.smtpUser.trim(),
      smtpFrom: form.smtpFrom.trim(),
      smtpSsl: form.smtpSsl,
      siteName: form.siteName.trim(),
      emailIpDailyLimit: Number(form.emailIpDailyLimit),
      cfZoneId: form.cfZoneId.trim(),
      statusPublic: form.statusPublic,
      statusShowCPU: form.statusShowCPU,
      statusShowMemory: form.statusShowMemory,
      statusShowStorage: form.statusShowStorage,
      statusShowNetwork: form.statusShowNetwork,
      statusShowRuntime: form.statusShowRuntime,
      statusShowCF: form.statusShowCF,
      enableRegistration: form.enableRegistration,
      enableMoments: form.enableMoments,
      enableFileTransfer: form.enableFileTransfer,
      enableVoice: form.enableVoice,
      enableGroups: form.enableGroups,
      enableFriendAdd: form.enableFriendAdd,
      enableFavorites: form.enableFavorites,
      enableProfileEdit: form.enableProfileEdit,
      maxDevicesPerUser: Number(form.maxDevicesPerUser),
      autoCleanupEnabled: form.autoCleanupEnabled,
      envCheckEnabled: form.envCheckEnabled,
      envCheckStrict: form.envCheckStrict,
      messageRetentionDays: Number(form.messageRetentionDays),
      maxMessagesPerConversation: Number(form.maxMessagesPerConversation),
    }
    if (clearCfToken.value) {
      payload.clearCfApiToken = true
    } else if (form.cfApiToken.trim()) {
      payload.cfApiToken = form.cfApiToken.trim()
    }
    if (clearRegisterKey.value) {
      payload.clearRegisterKey = true
    } else if (registerKey.value.trim()) {
      payload.registerKey = registerKey.value.trim()
    }
    if (clearPass.value) {
      payload.smtpPass = ''
      payload.clearPass = true
    } else if (form.smtpPass) {
      payload.smtpPass = form.smtpPass
    }
    const updated = await putSecurity(payload)
    saved.value = updated
    providers.value = updated.smtpProviders ?? providers.value
    syncForm(updated)
    detectProvider(updated)
    showToast(t('security.toast.saved'))
    return true
  } catch (err) {
    toastError(err)
    return false
  } finally {
    saving.value = false
  }
}

onMounted(() => { void load() })
</script>

<template>
  <div>
    <div class="d-flex flex-wrap align-center justify-space-between ga-3 mb-4">
      <h1 class="text-h5 font-weight-medium">{{ t('security.title') }}</h1>
      <v-btn variant="text" :loading="loading" @click="load">{{ t('common.refresh') }}</v-btn>
    </div>

    <v-sheet v-if="!booted" color="transparent" class="d-flex flex-column align-center justify-center ga-3 py-12">
      <v-progress-circular indeterminate color="primary" size="32" width="3" />
      <span class="text-medium-emphasis">{{ t('common.loading') }}</span>
    </v-sheet>

    <template v-else>
      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.site') }}</v-card-title>
        <v-card-text>
          <v-text-field
            v-model="form.siteName"
            :label="t('security.siteName')"
            :hint="t('security.siteNameHint')"
            persistent-hint
            maxlength="40"
            counter="40"
          />
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.register') }}</v-card-title>
        <v-card-text>
          <v-row dense>
            <v-col cols="12" md="6">
              <v-text-field
                v-model.number="form.emailIpDailyLimit"
                :label="t('security.emailIpDailyLimit')"
                :hint="t('security.emailIpDailyLimitHint')"
                persistent-hint
                type="number"
                min="1"
                max="1000"
              />
            </v-col>
            <v-col v-if="form.registerMode !== 'email'" cols="12" md="6">
              <v-text-field
                v-model="registerKey"
                :label="form.hasRegisterKey ? t('security.registerKeySaved') : t('security.registerKey')"
                :hint="t('security.registerKeyHint')"
                persistent-hint
                type="password"
                autocomplete="new-password"
              />
              <v-checkbox v-if="form.hasRegisterKey" v-model="clearRegisterKey" :label="t('security.clearRegisterKey')" hide-details />
            </v-col>
            <v-col cols="12" md="6">
              <v-select
                v-model="form.registerMode"
                :label="t('security.registerModeLabel')"
                :items="registerModeItems"
                item-title="title"
                item-value="value"
                :hint="form.registerMode === 'email' ? t('security.registerMode.emailHint') : undefined"
                persistent-hint
              />
            </v-col>
            <v-col cols="12" md="6">
              <v-checkbox
                v-model="form.blockTempEmail"
                :label="t('security.blockTempEmail')"
                :messages="t('security.blockTempEmailHint')"
                hide-details="auto"
              />
            </v-col>
            <v-col cols="12" md="6">
              <v-select
                v-model="form.challengeMode"
                :label="t('security.challengeModeLabel')"
                :items="challengeModeItems"
                item-title="title"
                item-value="value"
                :hint="t('security.challengeModeHint')"
                persistent-hint
              />
            </v-col>
            <v-col v-if="form.challengeMode === 'off'" cols="12">
              <v-alert density="compact" type="warning" variant="tonal" :text="t('security.challengeMode.offHint')" />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field
                v-model.number="form.wxIdChangeCooldownDays"
                :label="t('security.cooldownLabel')"
                :hint="t('security.cooldownHint')"
                persistent-hint
                type="number"
                min="0"
                max="3650"
              />
            </v-col>
          </v-row>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.login') }}</v-card-title>
        <v-card-text>
          <v-row dense>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.maxLoginAttempts" :label="t('security.maxLoginAttempts')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.lockoutMinutes" :label="t('security.lockoutMinutes')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.authPerMinute" :label="t('security.authPerMinute')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.apiPerMinute" :label="t('security.apiPerMinute')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.floodMessagesPerMinute" :label="t('security.floodMessagesPerMinute')" type="number" min="0" /></v-col>
          </v-row>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.firewall') }}</v-card-title>
        <v-card-text>
          <v-row dense>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.fwRequestsPerMinute" :label="t('security.fwRequestsPerMinute')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.fwMaxConcurrent" :label="t('security.fwMaxConcurrent')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="fwBytesMb" :label="t('security.fwBytesMb')" type="number" min="1" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.fwBanThreshold" :label="t('security.fwBanThreshold')" type="number" min="0" /></v-col>
            <v-col cols="12" md="4"><v-text-field v-model.number="form.fwBanMinutes" :label="t('security.fwBanMinutes')" type="number" min="0" /></v-col>
          </v-row>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="d-flex flex-wrap align-center ga-2 text-subtitle-1 font-weight-medium">
          <span>{{ t('security.group.cf') }}</span>
          <v-chip size="small" :color="form.cfConfigured ? 'success' : 'default'" variant="tonal">
            {{ form.cfConfigured ? t('security.cfConfigured') : t('security.cfNotConfigured') }}
          </v-chip>
        </v-card-title>
        <v-card-text>
          <div class="text-body-2 text-medium-emphasis mb-3">{{ t('security.cfHint') }}</div>
          <v-row dense>
            <v-col cols="12" md="6">
              <v-text-field
                v-model="form.cfApiToken"
                :label="form.hasCfToken ? t('security.cfTokenSaved') : t('security.cfToken')"
                :hint="t('security.cfTokenHint')"
                persistent-hint
                type="password"
                autocomplete="new-password"
              />
              <v-checkbox v-if="form.hasCfToken" v-model="clearCfToken" :label="t('security.clearCfToken')" hide-details />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field
                v-model="form.cfZoneId"
                :label="t('security.cfZoneId')"
                :hint="t('security.cfZoneIdHint')"
                persistent-hint
                maxlength="32"
                autocomplete="off"
                placeholder="32 位十六进制 Zone ID"
              />
            </v-col>
          </v-row>
          <v-alert v-if="form.statusShowCF && !form.cfConfigured && !form.cfApiToken" class="mt-3" density="compact" type="info" variant="tonal">
            {{ t('security.cfNeedConfig') }}
          </v-alert>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.status') }}</v-card-title>
        <v-card-text>
          <div class="text-body-2 text-medium-emphasis mb-3">{{ t('security.statusHint') }}</div>
          <v-row dense>
            <v-col cols="12" md="6">
              <v-switch
                v-model="form.statusPublic"
                color="primary"
                :label="t('security.statusPublic')"
                :messages="t('security.statusPublicHint')"
                hide-details="auto"
              />
            </v-col>
            <v-col cols="12" md="6">
              <v-switch
                v-model="form.statusShowCF"
                color="primary"
                :disabled="!form.statusPublic"
                :label="t('security.statusShowCF')"
                :messages="t('security.statusShowCFHint')"
                hide-details="auto"
              />
            </v-col>
          </v-row>
          <v-divider class="my-3" />
          <v-row dense>
            <v-col cols="12" sm="6" md="4">
              <v-switch v-model="form.statusShowCPU" color="primary" :disabled="!form.statusPublic" :label="t('security.statusShowCPU')" hide-details />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-switch v-model="form.statusShowMemory" color="primary" :disabled="!form.statusPublic" :label="t('security.statusShowMemory')" hide-details />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-switch v-model="form.statusShowStorage" color="primary" :disabled="!form.statusPublic" :label="t('security.statusShowStorage')" hide-details />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-switch v-model="form.statusShowNetwork" color="primary" :disabled="!form.statusPublic" :label="t('security.statusShowNetwork')" hide-details />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-switch v-model="form.statusShowRuntime" color="primary" :disabled="!form.statusPublic" :label="t('security.statusShowRuntime')" hide-details />
            </v-col>
          </v-row>
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.features') }}</v-card-title>
        <v-card-text>
          <div class="text-body-2 text-medium-emphasis mb-3">{{ t('security.featuresHint') }}</div>
          <v-row dense>
            <v-col v-for="item in featureSwitches" :key="item.key" cols="12" sm="6" md="4">
              <v-switch
                v-model="form[item.key]"
                color="primary"
                :label="t(item.label)"
                :messages="t(item.hint)"
                hide-details="auto"
              />
            </v-col>
          </v-row>
          <v-alert v-if="!form.enableFileTransfer && form.enableVoice" class="mt-3" density="compact" type="warning" variant="tonal">
            {{ t('security.features.voiceNeedsFiles') }}
          </v-alert>
          <v-row dense class="mt-2">
            <v-col cols="12" md="4">
              <v-text-field
                v-model.number="form.maxDevicesPerUser"
                type="number"
                :label="t('security.maxDevicesPerUser')"
                :hint="t('security.maxDevicesPerUserHint')"
                persistent-hint
                min="1"
                max="50"
              />
            </v-col>
          </v-row>
          <v-divider class="my-4" />
          <div class="text-subtitle-2 mb-2">{{ t('security.env.section') }}</div>
          <v-row dense>
            <v-col cols="12" sm="6">
              <v-switch v-model="form.envCheckEnabled" color="primary" density="compact" hide-details :label="t('security.env.enable')" />
            </v-col>
            <v-col cols="12" sm="6">
              <v-switch v-model="form.envCheckStrict" color="warning" density="compact" hide-details :disabled="!form.envCheckEnabled" :label="t('security.env.strict')" />
            </v-col>
          </v-row>
          <v-alert class="mt-2" density="compact" type="info" variant="tonal" :text="t('security.env.hint')" />
          <v-divider class="my-4" />
          <div class="text-subtitle-2 mb-2">{{ t('security.cleanup.section') }}</div>
          <v-row dense>
            <v-col cols="12" sm="6">
              <v-switch v-model="form.autoCleanupEnabled" color="primary" density="compact" hide-details :label="t('security.cleanup.auto')" />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-text-field
                v-model.number="form.messageRetentionDays"
                type="number"
                :label="t('security.cleanup.days')"
                :hint="t('security.cleanup.daysHint')"
                persistent-hint
                min="0"
                max="3650"
                :disabled="!form.autoCleanupEnabled"
              />
            </v-col>
            <v-col cols="12" sm="6" md="4">
              <v-text-field
                v-model.number="form.maxMessagesPerConversation"
                type="number"
                :label="t('security.cleanup.maxPerConv')"
                :hint="t('security.cleanup.maxPerConvHint')"
                persistent-hint
                min="0"
                max="100000"
                :disabled="!form.autoCleanupEnabled"
              />
            </v-col>
          </v-row>
          <v-alert class="mt-2" density="compact" type="info" variant="tonal" :text="t('security.cleanup.note')" />
        </v-card-text>
      </v-card>

      <v-card variant="flat" class="mb-4">
        <v-card-title class="text-subtitle-1 font-weight-medium">{{ t('security.group.smtp') }}</v-card-title>
        <v-card-text>
          <div class="text-body-2 text-medium-emphasis mb-3">{{ t('security.mailHint') }}</div>
          <v-alert
            v-if="booted && form.smtpUser && !form.hasPass && !dirty"
            class="mb-3"
            density="compact"
            type="warning"
            variant="tonal"
          >
            {{ t('security.smtpPassMissing') }}
          </v-alert>
          <v-row dense>
            <v-col cols="12" md="6">
              <v-text-field
                v-model="form.smtpUser"
                :label="t('security.smtpUser')"
                placeholder="name@example.com"
                autocomplete="off"
                type="email"
              />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field
                v-model="form.smtpPass"
                :label="form.hasPass ? t('security.smtpPassSaved') : t('security.smtpPass')"
                type="password"
                autocomplete="new-password"
              />
              <v-checkbox v-model="clearPass" :label="t('security.clearPass')" hide-details />
            </v-col>
          </v-row>
          <v-row dense class="mt-1">
            <v-col cols="12" md="6">
              <v-select
                v-model="providerId"
                :items="providerItems"
                item-title="label"
                item-value="id"
                :label="t('security.providerLabel')"
                :hint="providerId === 'auto' ? t('security.providerAutoHint') : t('security.providerHint')"
                persistent-hint
                @update:model-value="applyProvider"
              />
            </v-col>
          </v-row>
          <v-row dense class="mt-2">
            <v-col cols="12" md="6">
              <v-text-field
                v-model="form.smtpHost"
                :label="t('security.smtpHost')"
                :hint="t('security.smtpHostHint')"
                placeholder="smtp.example.com"
                autocomplete="off"
              />
            </v-col>
            <v-col cols="6" md="3">
              <v-text-field
                v-model.number="form.smtpPort"
                type="number"
                :label="t('security.smtpPort')"
                min="1"
                max="65535"
              />
            </v-col>
            <v-col cols="6" md="3">
              <v-switch v-model="form.smtpSsl" color="primary" :label="t('security.smtpSsl')" hide-details />
            </v-col>
            <v-col cols="12" md="6">
              <v-text-field
                v-model="form.smtpFrom"
                :label="t('security.smtpFrom')"
                :hint="t('security.smtpFromHint')"
                autocomplete="off"
                type="email"
              />
            </v-col>
          </v-row>
          <v-row dense class="mt-1" align="center">
            <v-col cols="12" md="8">
              <v-text-field
                v-model="testTo"
                :label="t('security.testEmailTo')"
                placeholder="name@example.com"
                type="email"
                autocomplete="off"
                hide-details
                :disabled="testingMail"
              />
            </v-col>
            <v-col cols="12" md="4">
              <v-btn
                block
                color="primary"
                variant="tonal"
                :loading="testingMail"
                :disabled="!canTestMail || testingMail"
                @click="sendTest"
              >
                {{ testingMail ? t('security.testEmailSending') : t('security.testEmailSend') }}
              </v-btn>
            </v-col>
          </v-row>
          <div class="text-caption mt-2" :class="dirty ? 'text-warning' : 'text-medium-emphasis'">{{ testMailHint }}</div>
          <div class="text-caption text-medium-emphasis mt-2">
            {{ t('security.configFile') }}: {{ form.file || t('common.dash') }}
          </div>
        </v-card-text>
      </v-card>

      <v-sheet color="surface-variant" rounded="lg" class="d-flex flex-wrap align-center ga-3 pa-3">
        <v-chip :color="dirty ? 'warning' : undefined" :variant="dirty ? 'tonal' : 'text'" size="small">
          {{ dirty ? t('common.saveBar.dirty') : t('common.saveBar.clean') }}
        </v-chip>
        <v-spacer />
        <v-btn v-if="dirty" variant="text" :disabled="saving" @click="discard">{{ t('common.saveBar.discard') }}</v-btn>
        <v-btn color="primary" variant="flat" :loading="saving" :disabled="!booted || loading || (!dirty && !saving)" @click="save">
          {{ saving ? t('common.saveBar.saving') : t('common.saveBar.save') }}
        </v-btn>
      </v-sheet>
    </template>
  </div>
</template>