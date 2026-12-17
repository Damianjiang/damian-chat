<script setup lang="ts">

import { computed, onMounted, reactive, ref } from 'vue'

import { localizedOptions, t } from '../i18n'
import { getSecurity, putSecurity, type SecurityConfig } from '../api'
import { showToast, toastError } from '../toast'
import PageHeader from '../components/PageHeader.vue'
import SaveBar from '../components/SaveBar.vue'

const loading = ref(false)
const saving = ref(false)
const booted = ref(false)
const clearPass = ref(false)

interface SecurityForm extends SecurityConfig {
  smtpPass: string
}

const form = reactive<SecurityForm>({
  hasRegisterKey: false,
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
  wxIdChangeCooldownDays: 30,
  smtpHost: '',
  smtpPort: 465,
  smtpUser: '',
  smtpFrom: '',
  smtpSsl: true,
  hasPass: false,
  file: '',
  smtpPass: '',
})

const registerKey = ref('')
const clearRegisterKey = ref(false)

const fwBytesMb = ref(1)

const registerModeItems = localizedOptions('security.registerMode', ['direct', 'email'])

const snapshot = ref('')

function serialize (): string {
  return JSON.stringify({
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
    wxIdChangeCooldownDays: Number(form.wxIdChangeCooldownDays),
    smtpHost: form.smtpHost.trim(),
    smtpPort: Number(form.smtpPort),
    smtpUser: form.smtpUser.trim(),
    smtpFrom: form.smtpFrom.trim(),
    smtpSsl: form.smtpSsl,
    smtpPass: form.smtpPass,
    clearPass: clearPass.value,
  })
}

const dirty = computed(() => booted.value && serialize() !== snapshot.value)

function syncForm (cfg: SecurityConfig): void {
  Object.assign(form, cfg)

  form.enableCaptcha = true
  form.enableSlider = true
  fwBytesMb.value = Math.max(1, Math.round(cfg.fwBytesPerMinute / 1048576))
  clearPass.value = false
  form.smtpPass = ''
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
    syncForm(cfg)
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
      wxIdChangeCooldownDays: Number(form.wxIdChangeCooldownDays),
      smtpHost: form.smtpHost.trim(),
      smtpPort: Number(form.smtpPort),
      smtpUser: form.smtpUser.trim(),
      smtpFrom: form.smtpFrom.trim(),
      smtpSsl: form.smtpSsl,
    }
    if (clearRegisterKey.value) {
      payload.clearRegisterKey = true
    } else if (registerKey.value.trim()) {
      payload.registerKey = registerKey.value.trim()
    }
    if (clearPass.value) {
      payload.smtpPass = ''
    } else if (form.smtpPass) {
      payload.smtpPass = form.smtpPass
    }
    const updated = await putSecurity(payload)
    saved.value = updated
    syncForm(updated)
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
  <div class="page">
    <PageHeader :title="t('security.title')">
      <template #actions>
        <v-btn
          variant="text"
          :loading="loading"
          @click="load"
        >
          {{ t('common.refresh') }}
        </v-btn>
        </template>
    </PageHeader>

    <div v-if="!booted" class="boot-block">
      <v-progress-circular indeterminate color="primary" size="32" width="3" />
      <span>{{ t('common.loading') }}</span>
    </div>

    <template v-else>

      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">{{ t('security.group.register') }}</h3>
        </div>
        <div class="card-body">
          <div class="field-grid">
            <template v-if="form.registerMode !== 'email'">
              <v-text-field
                v-model="registerKey"
                :label="form.hasRegisterKey ? t('security.registerKeySaved') : t('security.registerKey')"
                :hint="t('security.registerKeyHint')"
                persistent-hint
                type="password"
                autocomplete="new-password"
              />
              <v-checkbox
                v-if="form.hasRegisterKey"
                v-model="clearRegisterKey"
                :label="t('security.clearRegisterKey')"
              />
            </template>
            <v-select
              v-model="form.registerMode"
              :label="t('security.registerModeLabel')"
              :items="registerModeItems"
              item-title="title"
              item-value="value"
            />
            <div v-if="form.registerMode === 'email'" class="form-hint">
              {{ t('security.registerMode.emailHint') }}
            </div>
            <div class="switch-tile switch-tile--locked">
              <v-icon icon="mdi-check-circle-outline" size="20" color="primary" />
              <div class="switch-tile__text">
                <div class="switch-tile__title">{{ t('security.enableCaptcha') }}</div>
                <div class="form-hint">{{ t('security.forceOnHint') }}</div>
              </div>
            </div>
            <div class="switch-tile switch-tile--locked">
              <v-icon icon="mdi-check-circle-outline" size="20" color="primary" />
              <div class="switch-tile__text">
                <div class="switch-tile__title">{{ t('security.enableSlider') }}</div>
                <div class="form-hint">{{ t('security.forceOnHint') }}</div>
              </div>
            </div>
            <v-text-field
              v-model.number="form.wxIdChangeCooldownDays"
              :label="t('security.cooldownLabel')"
              :hint="t('security.cooldownHint')"
              persistent-hint
              type="number"
              min="0"
              max="3650"
            />
          </div>
        </div>
      </v-card>

      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">{{ t('security.group.login') }}</h3>
        </div>
        <div class="card-body">
          <div class="field-grid field-grid--tight">
            <v-text-field
              v-model.number="form.maxLoginAttempts"
              :label="t('security.maxLoginAttempts')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.lockoutMinutes"
              :label="t('security.lockoutMinutes')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.authPerMinute"
              :label="t('security.authPerMinute')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.apiPerMinute"
              :label="t('security.apiPerMinute')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.floodMessagesPerMinute"
              :label="t('security.floodMessagesPerMinute')"
              type="number"
              min="0"
            />
          </div>
        </div>
      </v-card>

      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">{{ t('security.group.firewall') }}</h3>
        </div>
        <div class="card-body">
          <div class="field-grid field-grid--tight">
            <v-text-field
              v-model.number="form.fwRequestsPerMinute"
              :label="t('security.fwRequestsPerMinute')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.fwMaxConcurrent"
              :label="t('security.fwMaxConcurrent')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="fwBytesMb"
              :label="t('security.fwBytesMb')"
              type="number"
              min="1"
            />
            <v-text-field
              v-model.number="form.fwBanThreshold"
              :label="t('security.fwBanThreshold')"
              type="number"
              min="0"
            />
            <v-text-field
              v-model.number="form.fwBanMinutes"
              :label="t('security.fwBanMinutes')"
              type="number"
              min="0"
            />
          </div>
        </div>
      </v-card>

      <v-card class="surface-card">
        <div class="card-head">
          <h3 class="card-head__title">{{ t('security.group.smtp') }}</h3>
        </div>
        <div class="card-body">
          <div class="field-grid">
            <v-text-field
              v-model="form.smtpHost"
              :label="t('security.smtpHost')"
              autocomplete="off"
            />
            <v-text-field
              v-model.number="form.smtpPort"
              :label="t('security.smtpPort')"
              type="number"
              min="1"
            />
            <div class="switch-tile">
              <v-switch v-model="form.smtpSsl" :label="t('security.smtpSsl')" />
            </div>
            <v-text-field
              v-model="form.smtpUser"
              :label="t('security.smtpUser')"
              autocomplete="off"
            />
            <v-text-field
              v-model="form.smtpFrom"
              :label="t('security.smtpFrom')"
              autocomplete="off"
            />
            <v-text-field
              v-model="form.smtpPass"
              :label="form.hasPass ? t('security.smtpPassSaved') : t('security.smtpPass')"
              type="password"
              autocomplete="new-password"
            />
            <v-checkbox v-model="clearPass" :label="t('security.clearPass')" />
          </div>
          <div class="form-hint mt-3">
            {{ t('security.configFile') }}: <span class="mono">{{ form.file || t('common.dash') }}</span>
          </div>
        </div>
      </v-card>

      <SaveBar
        :dirty="dirty"
        :saving="saving"
        :disabled="!booted || loading"
        @save="save"
        @discard="discard"
      />
    </template>
  </div>
</template>
