<template>
  <v-sheet class="d-flex flex-column h-100 overflow-hidden" flat>
    <v-toolbar density="compact" flat border="b">
      <v-btn icon="mdi-arrow-left" variant="text" @click="goBack" />

      <v-toolbar-title class="text-body-large font-weight-medium" @click="onTitleClick">{{ t('settings.title') }}</v-toolbar-title>
    </v-toolbar>

    <div class="flex-grow-1 overflow-y-auto pa-2">

      <v-list bg-color="surface" >
        <v-list-item @click="router.push({ name: 'profile' })">
          <v-list-item-title>{{ t('settings.profile') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="openPwdDialog">
          <v-list-item-title>{{ t('settings.account') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="openWxidDialog">
          <v-list-item-title>{{ t('account.wxid') }}</v-list-item-title>
          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ auth.user?.wxId || '--' }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="openEmailDialog">
          <v-list-item-title>{{ t('account.email') }}</v-list-item-title>
          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ auth.user?.email || t('account.email.notBound') }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="openSessions">
          <v-list-item-title>{{ t('settings.sessions') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="privacyDialog = true">
          <v-list-item-title>{{ t('settings.privacy') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>
      </v-list>

      <v-list bg-color="surface" class="mt-2">
        <v-list-item @click="router.push({ name: 'blocked' })">
          <v-list-item-title>{{ t('settings.blocked') }}</v-list-item-title>

          <template #append>
            <span v-if="blockedCount > 0" class="text-body-medium text-medium-emphasis mr-1">{{ blockedCount }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item>
          <v-list-item-title>{{ t('settings.lang') }}</v-list-item-title>
          <template #append>
            <v-menu :close-on-content-click="false" location="end">
              <template #activator="{ props }">
                <v-btn v-bind="props"  density="comfortable" size="small" variant="tonal">
                  <span class="text-body-2">{{ langButtonLabel }}</span>
                </v-btn>
              </template>
              <v-card width="180">
                <v-list density="compact" lines="one" nav>
                  <v-list-item
                    v-for="opt in langOptions"
                    :key="opt.value"
                    :active="langValue === opt.value"
                    :active-color="'primary'"
                    @click="langStore.setLang(opt.value as 'auto' | 'zh' | 'zhHant' | 'en')"
                  >
                    <v-list-item-title>{{ opt.label }}</v-list-item-title>
                  </v-list-item>
                </v-list>
              </v-card>
            </v-menu>
          </template>
        </v-list-item>

        <v-list-item @click="openNotifyDialog">
          <v-list-item-title>{{ t('settings.notify') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="openPermDialog">
          <v-list-item-title>{{ t('settings.permissions') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-shield-key-outline" /><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="router.push({ name: 'personalize' })">
          <v-list-item-title>{{ t('settings.personalize') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-palette-swatch" /><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="openFeedback">
          <v-list-item-title>{{ t('settings.feedback') }}</v-list-item-title>
          <template #append><v-icon icon="mdi-message-text-outline" /><v-icon icon="mdi-chevron-right" /></template>
        </v-list-item>

        <v-list-item @click="cacheDialog = true">
          <v-list-item-title>{{ t('settings.cache') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ cacheSize }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="backupDialog = true">
          <v-list-item-title>{{ t('settings.backup') }}</v-list-item-title>
          <template #append>
            <v-icon icon="mdi-database-export-outline" />
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="onCheckUpdate">
          <v-list-item-title>{{ t('settings.update') }}</v-list-item-title>

          <template #append>
            <span v-if="checkingUpdate" class="text-body-small text-medium-emphasis mr-1">{{ t('settings.update.checking') }}</span>
            <v-icon v-if="updateAvailable" color="secondary" icon="mdi-update" size="20" />
            <v-icon v-else icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>
      </v-list>

      <v-list bg-color="surface" class="mt-2">
        <v-list-item v-if="statusEnabled" @click="router.push({ name: 'status' })">
          <v-list-item-title>{{ t('settings.status') }}</v-list-item-title>
          <template #append>
            <v-icon icon="mdi-heart-pulse" />
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>
        <v-list-item @click="openAbout" @pointerenter="prefetchAbout">
          <v-list-item-title>{{ t('settings.about') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ t('settings.version') }} {{ appVersion }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>
      </v-list>

      <template v-if="devUnlocked">
        <v-list bg-color="surface" class="mt-2">
          <v-list-item @click="openDevLogs">
            <v-list-item-title>{{ t('settings.devlogs') }}</v-list-item-title>
            <template #append>
              <span v-if="logCount > 0" class="text-body-medium text-medium-emphasis mr-1">{{ logCount }}</span>
              <v-icon icon="mdi-console" /><v-icon icon="mdi-chevron-right" size="small" />
            </template>
          </v-list-item>
        </v-list>
      </template>

      <v-list bg-color="surface" class="mt-2">
        <v-list-item @click="logoutDialog = true">
          <div class="text-body-large text-center text-error w-100">{{ t('settings.logout') }}</div>
        </v-list-item>
      </v-list>
    </div>

    <v-dialog v-model="pwdDialog" max-width="360">
      <v-card>
        <v-card-title>{{ t('settings.pwd.title') }}</v-card-title>

        <v-card-text>
          <v-text-field v-model="oldPwd" autocomplete="current-password" :label="t('settings.pwd.old')" type="password" />
          <v-text-field v-model="newPwd" autocomplete="new-password" :label="t('settings.pwd.new')" type="password" />
          <v-text-field v-model="newPwd2" autocomplete="new-password" :label="t('settings.pwd.confirm')" type="password" />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="pwdDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!pwdValid" :loading="pwdLoading" @click="changePassword">{{ t('settings.pwd.submit') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <verify-dialog ref="pwdVerifyRef" @success="onPwdSliderPass" @captcha="onPwdCaptcha" />

    <verify-dialog ref="wxidVerifyRef" @success="onWxidSliderPass" @captcha="onWxidCaptcha" />

    <verify-dialog ref="emailVerifyRef" @success="onEmailSliderPass" @captcha="onEmailCaptcha" />

    <v-dialog v-model="wxidDialog" max-width="360">
      <v-card>
        <v-card-title>{{ t('account.wxid.change') }}</v-card-title>

        <v-card-text>
          <v-text-field
            v-model="newWxId"
            autocomplete="off"
            counter="20"
            :error="newWxId.length > 0 && !wxidValid"
            :error-messages="newWxId.length > 0 && !wxidValid ? [t('account.wxid.invalid')] : []"
            :hint="t('account.wxid.hint')"
            :persistent-hint="true"
            :label="t('account.wxid')"
            :placeholder="t('account.wxid.ph')"
          />
          <div v-if="wxidError || wxidCooldownAt" class="text-body-small text-error mt-1">
            {{ wxidCooldownAt ? t('account.wxid.cooldown', { date: wxidCooldownAt }) : wxidError }}
          </div>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="wxidDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!wxidValid || newWxId === (auth.user?.wxId ?? '') || wxidReplaying" :loading="wxidLoading || wxidReplaying" @click="changeWxId()">{{ t('account.wxid.modify') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="emailDialog" max-width="380">
      <v-card>
        <v-card-title>{{ t('account.email.bind') }}</v-card-title>

        <v-card-text>
          <v-text-field
            v-model="bindEmail"
            autocomplete="email"
            :error="bindEmail.length > 0 && !emailValid"
            :error-messages="bindEmail.length > 0 && !emailValid ? [t('account.email.invalid')] : []"
            :label="t('account.email')"
            :placeholder="t('account.email.ph')"
            type="email"
          />

          <div class="d-flex align-center ga-2">
            <v-text-field
              :model-value="bindCode"
              autocomplete="one-time-code"
              class="flex-grow-1"
              inputmode="numeric"
              maxlength="8"
              :error="bindCode.length > 0 && bindCode.length < 8"
              :error-messages="bindCode.length > 0 && bindCode.length < 8 ? [t('account.email.code.invalid')] : []"
              :label="t('account.email.code')"
              :placeholder="t('account.email.code.ph')"
              @update:model-value="v => bindCode = sanitizeEmailCode(v)"
            />

            <v-btn

              :disabled="!emailValid || emailCodeLeft > 0"
              :loading="emailCodeSending"
              variant="tonal"
              @click="sendBindEmailCode"
            >{{ emailCodeLeft > 0 ? t('account.email.code.resend', { n: emailCodeLeft }) : t('account.email.code.send') }}</v-btn>
          </div>

          <v-text-field
            v-model="bindPassword"
            class="mt-2"
            autocomplete="current-password"
            hide-details
            :label="t('account.email.password')"
            :placeholder="t('account.email.password.ph')"
            type="password"
          />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="emailDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn
            color="primary"
            :disabled="!emailValid || bindCode.trim().length !== 8 || bindPassword.length === 0"
            :loading="emailLoading"
            @click="bindEmailSubmit"
          >{{ t('account.email.bindBtn') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="notifyDialog" max-width="360">
      <v-card>
        <v-card-title>{{ t('settings.notify') }}</v-card-title>

        <v-card-text>
          <v-switch
            v-model="notify.sound"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.notify.sound')"
          />

          <v-switch
            v-model="notify.desktop"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.notify.desktop')"
            @update:model-value="onDesktopToggle"
          />

          <v-switch
            v-model="notify.vibrate"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.notify.vibrate')"
          />

          <div class="text-caption text-medium-emphasis mt-2">
            {{ t('settings.notify.perm', { s: permStateLabel(permStates.notifications) }) }}
          </div>
        </v-card-text>

        <v-card-actions>
          <v-btn size="small" variant="text" @click="openPermDialog">{{ t('settings.perm.manage') }}</v-btn>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="saveNotify">{{ t('common.confirm') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="permDialog" max-width="440">
      <v-card>
        <v-card-title>{{ t('settings.permissions') }}</v-card-title>

        <v-card-text>
          <div class="text-body-small text-medium-emphasis mb-3">{{ t('settings.perm.hint') }}</div>

          <v-list class="pa-0" density="compact">
            <v-list-item v-for="row in permRows" :key="row.key" class="px-1">
              <template #prepend><v-icon :icon="row.icon" /></template>
              <v-list-item-title>{{ row.label }}</v-list-item-title>
              <v-list-item-subtitle>{{ row.desc }} · {{ permStateLabel(permStates[row.key]) }}</v-list-item-subtitle>
              <template #append>
                <v-btn
                  color="primary"
                  :disabled="!!permBusy || permStates[row.key] === 'granted' || permStates[row.key] === 'unsupported' || permStates[row.key] === 'insecure'"
                  :loading="permBusy === row.key"
                  size="small"
                  variant="tonal"
                  @click="requestPerm(row.key)"
                >{{ permStates[row.key] === 'denied' ? t('settings.perm.recheck') : t('settings.perm.request') }}</v-btn>
              </template>
            </v-list-item>
          </v-list>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="permDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="sessionsOpen" max-width="420">
      <v-card class="pa-2">
        <div class="d-flex align-center pa-2">
          <span class="text-body-large font-weight-medium">{{ t('settings.sessions') }}</span>
          <v-btn class="ml-auto" size="small" variant="text" color="error" @click="kickAll">
            {{ t('settings.sessions.kickAll') }}
          </v-btn>
        </div>

        <v-list v-if="sessions.length > 0" class="pa-0" lines="three">
          <v-list-item v-for="s in sessions" :key="s.id">
            <template #prepend>
              <v-icon :icon="s.current ? 'mdi-cellphone-check' : 'mdi-cellphone'" color="primary" />
            </template>
            <template #title>
              <span class="text-truncate">{{ sessionLabel(s.device) }}</span>
              <v-chip v-if="s.current" class="ml-2 flex-shrink-0" color="primary" size="x-small" variant="flat">{{ t('settings.sessions.current') }}</v-chip>
            </template>
            <template #subtitle>
              <div>{{ s.lastIp }} · {{ new Date(s.lastSeen).toLocaleString() }}</div>
              <div class="text-caption">{{ s.device }}</div>
            </template>
            <template #append>
              <v-btn
                v-if="!s.current"
                icon="mdi-logout-variant"
                size="small"
                variant="text"
                @click="kickSession(s.id)"
              />
            </template>
          </v-list-item>
        </v-list>
        <v-empty-state v-else class="pa-6" icon="mdi-cellphone-off" :title="t('settings.sessions.none')" />

        <div class="d-flex justify-end pa-2">
          <v-btn variant="text" @click="sessionsOpen = false">{{ t('common.close') }}</v-btn>
        </div>
      </v-card>
    </v-dialog>

<v-dialog v-model="privacyDialog" max-width="360">
      <v-card>
        <v-card-title>{{ t('settings.privacy') }}</v-card-title>

        <v-card-text>
          <div class="text-body-2 mb-2">{{ t('settings.privacy.showOnline') }}</div>
          <v-switch
            v-model="privacy.showOnline"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.privacy.showOnlineSwitch')"
          />
          <div class="text-caption text-medium-emphasis mb-3">{{ t('settings.privacy.showOnlineHint') }}</div>

          <v-switch
            v-model="privacy.searchable"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.privacy.searchable')"
          />

          <v-switch
            v-model="privacy.strangerMoments"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.privacy.strangerMoments')"
          />

          <v-switch
            v-model="privacy.signatureVisible"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.privacy.signatureVisible')"
          />

          <v-switch
            v-model="privacy.searchByPhone"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.privacy.searchByPhone')"
          />

          <v-switch
            v-model="privacy.searchByWxId"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.privacy.searchByWxId')"
          />
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" :loading="privacyLoading" variant="text" @click="savePrivacy">{{ t('common.save') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="cacheDialog" max-width="380">
      <v-card>
        <v-card-title>{{ t('settings.cache') }}</v-card-title>

        <v-card-text>
          <v-checkbox
            v-model="cacheOpts.chat"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.cache.chat')"
          />

          <v-checkbox
            v-model="cacheOpts.media"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.cache.media')"
          />

          <v-checkbox
            v-model="cacheOpts.local"
            color="primary"
            density="compact"
            hide-details
            :label="t('settings.cache.local')"
          />

          <div class="text-body-small text-medium-emphasis mt-2">{{ t('settings.cache.current', { n: cacheSize }) }}</div>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="cacheDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!anyCacheChecked" :loading="cacheClearing" @click="doClearCache">{{ t('settings.cache.clear') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="logoutDialog" max-width="300">
      <v-card>
        <v-card-title class="text-body-large">{{ t('settings.logout.confirm') }}</v-card-title>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="logoutDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="red" :loading="logoutLoading" @click="doLogout">{{ t('settings.logout') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="feedbackDialog" max-width="440">
      <v-card>
        <v-card-title>{{ t('settings.feedback') }}</v-card-title>
        <v-card-text>
          <div class="text-body-small text-medium-emphasis mb-2">
            {{ t('settings.feedback.hint') }}
          </div>
          <v-textarea
            v-model="feedbackText"
            :counter="2000"
            :rows="5"
            autocomplete="off"

            density="comfortable"
            :label="t('settings.feedback.label')"
            variant="outlined"
          />
          <div class="text-caption text-medium-emphasis">
            <span v-if="devUnlocked">{{ t('settings.feedback.attach.dev', { n: LOG_ATTACH }) }}</span>
            <span v-else>{{ t('settings.feedback.attach.normal') }}</span>
          </div>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="closeFeedback">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!feedbackText.trim() || feedbackSending" :loading="feedbackSending" @click="sendFeedback">{{ t('settings.feedback.submit') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <v-dialog v-model="devLogDialog" max-width="720" persistent>
      <v-card >
        <v-card-title class="d-flex align-center">
          <v-icon icon="mdi-console" />
          <span>{{ t('settings.devlogs') }}</span>
          <v-spacer />
          <span class="text-caption text-medium-emphasis">{{ t('settings.devlogs.count', { n: devLogLines.length }) }}</span>
        </v-card-title>
        <v-card-text>
          <div class="d-flex ga-2 mb-3 flex-wrap">
            <v-btn size="small" variant="tonal" @click="refreshDevLogs">{{ t('settings.devlogs.refresh') }}</v-btn>
            <v-btn size="small" variant="tonal" @click="clearDevLogs">{{ t('settings.devlogs.clear') }}</v-btn>
            <v-btn size="small" variant="tonal" @click="copyDevLogs">{{ t('settings.devlogs.copy') }}</v-btn>
            <v-btn size="small" variant="tonal" @click="downloadDevLogs">{{ t('settings.devlogs.download') }}</v-btn>
            <v-spacer />
            <v-checkbox v-model="devLogLive"  density="compact" hide-details :label="t('settings.devlogs.live')" />
          </div>
          <pre >{{ devLogText || t('settings.devlogs.empty') }}</pre>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="devLogDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <local-backup-dialog v-model="backupDialog" />

    <v-snackbar v-model="snack" :timeout="1800">{{ snackMsg }}</v-snackbar>
  </v-sheet>
</template>

<script setup lang="ts">
  import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
  import { useRouter } from 'vue-router'

  import { api } from '@/lib/api'
  import { confirm } from '@/lib/confirm'
  import { t } from '@/lib/i18n'
  import { copyText } from '@/lib/clipboard'
  import {
    buffer_,
    clientSnapshot,
    clear as clearClientLog,
    download as downloadClientLog,
    subscribe,
    toText,
    type LogEntry,
  } from '@/lib/clientlog'
  import { clearMediaCache, mediaCacheCount } from '@/lib/files'
  import { idbEstimateBytes } from '@/lib/idb'
  import {
    MediaPermissionError,
    queryPermissionState,
    requestCameraStream,
    requestMicrophoneStream,
    requestNotificationPermission,
    translateMediaError,
    type PermissionKind,
    type PermissionState,
  } from '@/lib/permissions'
  import { stopRealtime } from '@/lib/realtime'
  import { checkForUpdate, formatBuild, RUNNING_VERSION, updateState } from '@/lib/updater'
  import { APP_VERSION } from '@/lib/version'
  import VerifyDialog from '@/components/VerifyDialog.vue'
  import { challengeFromError, needsHumanVerify, setHumanVerifyEnabled, type CaptchaPayload, type ChallengeMode, type VerifyDialogExpose } from '@/lib/verify'
  import LocalBackupDialog from '@/components/LocalBackupDialog.vue'
    import { useAuthStore } from '@/stores/auth'
  import { useContactsStore } from '@/stores/contacts'
  import { useLanguageStore } from '@/stores/language'
  import { clearConversationCache, conversationCacheSize } from '@/stores/conversations'

  const router = useRouter()
  const auth = useAuthStore()
  const contacts = useContactsStore()
  const langStore = useLanguageStore()

  const langOptions = computed(() => [
    { value: 'auto', label: t('settings.lang.auto') },
    { value: 'zh', label: t('settings.lang.zh') },
    { value: 'zhHant', label: t('settings.lang.zhHant') },
    { value: 'en', label: t('settings.lang.en') },
  ])
  const langValue = computed(() => langStore.mode)
  const langButtonLabel = computed(() => {
    switch (langValue.value) {
      case 'auto': return t('settings.lang.auto')
      case 'zh': return t('settings.lang.zh')
      case 'zhHant': return t('settings.lang.zhHant')
      default: return t('settings.lang.en')
    }
  })
  const snack = ref(false)
  const snackMsg = ref('')

  function toast (msg: string) {
    snackMsg.value = msg
    snack.value = true
  }

  function goBack () {
    router.push({ name: 'me' })
  }

  function sleep (ms: number) { return new Promise<void>(r => setTimeout(r, ms)) }

  const pwdDialog = ref(false)
  const oldPwd = ref('')
  const newPwd = ref('')
  const newPwd2 = ref('')
  const pwdLoading = ref(false)
  const pwdValid = computed(() => oldPwd.value.length > 0 && newPwd.value.length >= 8 && newPwd.value === newPwd2.value)

  const pwdPassToken = ref('')
  let pwdCaptcha: CaptchaPayload | null = null
  const pwdChallenge = ref<ChallengeMode>('slider')
  const pwdVerifyRef = ref<VerifyDialogExpose | null>(null)

  async function loadChallengeMode (target: { value: ChallengeMode }): Promise<void> {
    try {
      const res = await api.get('/auth/policy')
      target.value = res.data.challenge === 'captcha' ? 'captcha' : 'slider'
    } catch { /* 保持上一次判定；服务端始终按真实环境强制校验 */ }
  }

  async function openPwdDialog () {
    pwdDialog.value = true
    pwdPassToken.value = ''
    pwdCaptcha = null
    await loadChallengeMode(pwdChallenge)
  }

  function changePassword () {
    if (!pwdValid.value || pwdLoading.value) return
    pwdPassToken.value = ''
    pwdCaptcha = null
    // 所有人机验证都在弹窗内完成：正常环境滑块，异常环境图形验证码
    pwdVerifyRef.value?.open(pwdChallenge.value)
  }

  function onPwdSliderPass (token: string) {
    if (pwdLoading.value) return   // 防重入：滑块二次通过不双发
    pwdPassToken.value = token
    pwdCaptcha = null
    void (async () => {
      if (token) await sleep(1500)
      await submitPassword()
    })()
  }

  function onPwdCaptcha (payload: CaptchaPayload) {
    if (pwdLoading.value) return
    pwdCaptcha = payload
    pwdPassToken.value = ''
    void submitPassword()
  }

  async function submitPassword () {
    if (pwdLoading.value) return
    pwdLoading.value = true
    try {
      await api.post('/account/password', {
        oldPassword: oldPwd.value,
        newPassword: newPwd.value,
        captchaId: pwdCaptcha?.captchaId,
        captcha: pwdCaptcha?.captcha,
        passToken: pwdPassToken.value || undefined,
      })
      pwdVerifyRef.value?.close()
      toast(t('settings.pwd.ok'))
      pwdDialog.value = false
      await auth.logout()
      stopRealtime()
      router.push({ name: 'login' })
    } catch (error: any) {
      const msg = error?.response?.data?.error ?? t('settings.pwd.fail')
      toast(msg)
      // 凭据一次性：失败后重置，并按服务端要求的验证方式重新弹出验证弹窗
      pwdPassToken.value = ''
      pwdCaptcha = null
      if (needsHumanVerify(error)) {
        const next = challengeFromError(error)
        if (next) pwdChallenge.value = next
        pwdVerifyRef.value?.open(pwdChallenge.value, msg)
      } else {
        pwdVerifyRef.value?.close()
      }
    } finally {
      pwdLoading.value = false
    }
  }

  const notifyDialog = ref(false)
  const notify = reactive({ sound: true, desktop: false, vibrate: true })

  const permDialog = ref(false)
  const permBusy = ref<PermissionKind | ''>('')
  const permStates = reactive<Record<PermissionKind, PermissionState>>({
    microphone: 'prompt',
    camera: 'prompt',
    notifications: 'prompt',
  })
  const permRows = computed(() => [
    { key: 'microphone' as const, icon: 'mdi-microphone', label: t('settings.perm.mic'), desc: t('settings.perm.mic.desc') },
    { key: 'camera' as const, icon: 'mdi-camera', label: t('settings.perm.cam'), desc: t('settings.perm.cam.desc') },
    { key: 'notifications' as const, icon: 'mdi-bell-ring', label: t('settings.perm.notify'), desc: t('settings.perm.notify.desc') },
  ])

  function permStateLabel (state: PermissionState): string {
    switch (state) {
      case 'granted': return t('settings.perm.granted')
      case 'denied': return t('settings.perm.denied')
      case 'unsupported': return t('settings.perm.unsupported')
      case 'insecure': return t('settings.perm.insecure')
      default: return t('settings.perm.prompt')
    }
  }

  async function refreshPermStates (): Promise<void> {
    await Promise.all((Object.keys(permStates) as PermissionKind[]).map(async k => {
      permStates[k] = await queryPermissionState(k)
    }))
  }

  function openPermDialog (): void {
    permDialog.value = true
    void refreshPermStates()
  }

  function openNotifyDialog (): void {
    notifyDialog.value = true
    void refreshPermStates().then(() => {
      // 浏览器里权限被重置/撤销后，界面开关不能还显示为已开启
      if (permStates.notifications !== 'granted') notify.desktop = false
    })
  }

  async function onDesktopToggle (v: boolean | null) {
    if (!v) return
    const state = await requestNotificationPermission()
    permStates.notifications = state
    if (state === 'granted') {
      notify.desktop = true
      toast(t('settings.perm.grantedToast'))
    } else {
      notify.desktop = false
      if (state === 'denied') toast(t('settings.notify.deny'))
      else if (state === 'unsupported') toast(t('settings.notify.unsupported'))
      else if (state === 'insecure') toast(t('settings.notify.insecure'))
    }
  }

  async function requestPerm (kind: PermissionKind): Promise<void> {
    if (permBusy.value) return
    permBusy.value = kind
    try {
      if (kind === 'notifications') {
        const state = await requestNotificationPermission()
        permStates.notifications = state
        if (state === 'granted') {
          notify.desktop = true
          toast(t('settings.perm.grantedToast'))
        } else if (state === 'denied') {
          notify.desktop = false
          toast(t('settings.perm.deniedToast'))
        } else if (state === 'unsupported') {
          toast(t('settings.notify.unsupported'))
        } else if (state === 'insecure') {
          toast(t('settings.notify.insecure'))
        }
        return
      }

      try {
        const stream = kind === 'microphone' ? await requestMicrophoneStream() : await requestCameraStream()
        for (const track of stream.getTracks()) track.stop()
        permStates[kind] = 'granted'
        toast(t('settings.perm.grantedToast'))
      } catch (err) {
        if (err instanceof MediaPermissionError) {
          if (err.code === 'denied') permStates[kind] = 'denied'
          else if (err.code === 'insecure') permStates[kind] = 'insecure'
          else if (err.code === 'unsupported') permStates[kind] = 'unsupported'
          else permStates[kind] = await queryPermissionState(kind)
          toast(translateMediaError(err.code, kind === 'microphone' ? 'mic' : 'cam'))
        } else {
          toast(kind === 'microphone' ? t('input.mic.deny') : t('scan.cam.fail'))
        }
      }
    } finally {
      permBusy.value = ''
    }
  }

  function onPermWindowFocus (): void {
    if (permDialog.value || notifyDialog.value) void refreshPermStates()
  }

  function saveNotify () {
    localStorage.setItem('wx_notify', JSON.stringify(notify))
    notifyDialog.value = false
    toast(t('settings.notify.saved'))
  }

  const privacyDialog = ref(false)
  const privacy = reactive<Record<string, boolean>>({ showOnline: true, searchable: true, strangerMoments: true, signatureVisible: true, searchByPhone: true, searchByWxId: true })
  const privacyLoading = ref(false)

  async function savePrivacy () {
    privacyLoading.value = true
    try {
      const res = await api.put('/users/me', { privacy: { ...privacy } })
      auth.user = res.data
      privacyDialog.value = false
      toast(t('settings.privacy.saved'))
    } catch {
      toast(t('common.save.fail'))
    } finally {
      privacyLoading.value = false
    }
  }

  const wxidDialog = ref(false)
  const newWxId = ref('')
  const wxidLoading = ref(false)

  const wxidCooldownAt = ref('')

  const wxidError = ref('')

  const wxidReplaying = ref(false)

  const wxidValid = computed(() => /^[a-z][a-z0-9_-]{5,19}$/.test(newWxId.value))
  const wxidVerifyRef = ref<VerifyDialogExpose | null>(null)
  const wxidChallenge = ref<ChallengeMode>('slider')
  const wxidPassToken = ref('')
  let wxidCaptcha: CaptchaPayload | null = null

  function openWxidDialog () {
    newWxId.value = auth.user?.wxId ?? ''
    wxidCooldownAt.value = ''
    wxidError.value = ''
    wxidLoading.value = false
    wxidPassToken.value = ''
    wxidCaptcha = null
    wxidDialog.value = true
    void loadChallengeMode(wxidChallenge)
  }

  function fmtDate (iso: string): string {
    const d = new Date(iso)
    if (Number.isNaN(d.getTime())) return iso
    const p = (n: number) => String(n).padStart(2, '0')
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
  }

  async function changeWxId () {
    if (!wxidValid.value || wxidLoading.value) return
    wxidLoading.value = true
    wxidError.value = ''
    wxidCooldownAt.value = ''
    try {
      const res = await api.put('/users/me/wxid', {
        wxId: newWxId.value.trim(),
        passToken: wxidPassToken.value || undefined,
        captchaId: wxidCaptcha?.captchaId,
        captcha: wxidCaptcha?.captcha,
      })
      wxidVerifyRef.value?.close()
      auth.user = res.data
      toast(t('account.wxid.ok'))
      wxidDialog.value = false
    } catch (error: any) {
      const data = error?.response?.data
      wxidPassToken.value = ''
      wxidCaptcha = null
      if (needsHumanVerify(error)) {
        const next = challengeFromError(error)
        if (next) wxidChallenge.value = next
        wxidVerifyRef.value?.open(wxidChallenge.value, data?.error ?? '')
        return
      }

      const next = data?.nextAllowedAt
      if (next) {
        wxidCooldownAt.value = fmtDate(next)
        toast(t('account.wxid.cooldown', { date: wxidCooldownAt.value }))
      } else {
        wxidError.value = data?.error ?? t('common.save.fail')
        toast(wxidError.value)
      }
    } finally {
      wxidLoading.value = false
    }
  }

  function onWxidSliderPass (token: string) {
    if (wxidLoading.value || wxidReplaying.value) return
    if (!wxidValid.value) return
    wxidReplaying.value = true
    wxidError.value = ''
    wxidPassToken.value = token
    wxidCaptcha = null
    void (async () => {
      try {
        if (token) await sleep(1500)
        await changeWxId()
      } finally {
        wxidReplaying.value = false
      }
    })()
  }

  function onWxidCaptcha (payload: CaptchaPayload) {
    if (wxidLoading.value || wxidReplaying.value) return
    if (!wxidValid.value) return
    wxidReplaying.value = true
    wxidError.value = ''
    wxidCaptcha = payload
    wxidPassToken.value = ''
    void (async () => {
      try {
        await changeWxId()
      } finally {
        wxidReplaying.value = false
      }
    })()
  }

  const emailDialog = ref(false)
  const bindEmail = ref('')
  const bindCode = ref('')
  const bindPassword = ref('')
  const emailLoading = ref(false)
  const emailCodeLeft = ref(0)
  const emailCodeSending = ref(false)
  let emailCodeTimer: ReturnType<typeof setInterval> | null = null
  let emailCodeDeadline = 0
  let emailStatusTimer: ReturnType<typeof setTimeout> | null = null
  const emailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(bindEmail.value.trim()))

  // 邮箱验证码固定 8 位数字：过滤非数字并截断，避免多输字符后按钮静默禁用。
  function sanitizeEmailCode (v: unknown): string {
    return String(v ?? '').replace(/\D/g, '').slice(0, 8)
  }

  const emailVerifyRef = ref<VerifyDialogExpose | null>(null)
  const emailChallenge = ref<ChallengeMode>('slider')
  let emailCaptcha: CaptchaPayload | null = null

  async function openEmailDialog () {
    bindEmail.value = auth.user?.email ?? ''
    bindCode.value = ''
    emailCaptcha = null
    emailDialog.value = true
    await loadChallengeMode(emailChallenge)
    await restoreEmailCodeCooldown(bindEmail.value)
  }

  function stopEmailCodeCountdown () {
    if (emailCodeTimer) { clearInterval(emailCodeTimer); emailCodeTimer = null }
    emailCodeDeadline = 0
    emailCodeLeft.value = 0
  }

  function startEmailCodeCountdown (seconds = 60) {
    const secs = Math.max(1, Math.ceil(Number(seconds) || 60))
    emailCodeDeadline = Date.now() + secs * 1000
    emailCodeLeft.value = secs
    if (emailCodeTimer) clearInterval(emailCodeTimer)
    emailCodeTimer = setInterval(() => {
      const left = Math.ceil((emailCodeDeadline - Date.now()) / 1000)
      if (left <= 0) {
        stopEmailCodeCountdown()
      } else {
        emailCodeLeft.value = left
      }
    }, 250)
  }

  async function restoreEmailCodeCooldown (email: string) {
    const em = email.trim()
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(em)) return
    try {
      const res = await api.get('/auth/email-code/status', { params: { email: em } })
      const remain = Number(res.data?.cooldown ?? res.data?.retryAfter ?? 0)
      if (remain <= 0) return
      if (bindEmail.value.trim() !== em) return
      startEmailCodeCountdown(remain)
    } catch { /* 网络异常时保持当前状态 */ }
  }

  function scheduleRestoreEmailCooldown (email: string) {
    if (emailStatusTimer) { clearTimeout(emailStatusTimer); emailStatusTimer = null }
    stopEmailCodeCountdown()
    if (!/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email.trim())) return
    emailStatusTimer = setTimeout(() => {
      emailStatusTimer = null
      void restoreEmailCodeCooldown(email)
    }, 300)
  }

  watch(bindEmail, v => scheduleRestoreEmailCooldown(v))

  interface DeviceSession { id: string, device: string, lastIp: string, lastSeen: string, createdAt: string, current: boolean }
  const sessionsOpen = ref(false)
  const sessions = ref<DeviceSession[]>([])

  async function openSessions () {
    sessionsOpen.value = true
    try {
      sessions.value = (await api.get('/users/me/sessions')).data
    } catch {
      sessions.value = []
    }
  }

  function sessionLabel (ua: string): string {
    const s = ua || ''
    const os = /Android/i.test(s) ? t('settings.sessions.os.android')
      : /iPhone|iPad|iOS/i.test(s) ? t('settings.sessions.os.ios')
      : /Windows/i.test(s) ? t('settings.sessions.os.windows')
      : /Macintosh|Mac OS/i.test(s) ? t('settings.sessions.os.macos')
      : t('settings.sessions.os.unknown')
    const browser = /DingTalk/i.test(s) ? t('settings.sessions.app.dingtalk')
      : /MicroMessenger/i.test(s) ? t('settings.sessions.app.wechat')
      : /Edg\//i.test(s) ? t('settings.sessions.app.edge')
      : /Chrome/i.test(s) ? t('settings.sessions.app.chrome')
      : /Safari/i.test(s) ? t('settings.sessions.app.safari')
      : /Firefox/i.test(s) ? t('settings.sessions.app.firefox') : ''
    return browser ? `${os} · ${browser}` : os
  }

  async function kickSession (id: string) {
    if (!(await confirm({ text: t('settings.kick.one.text'), danger: true }))) return
    try {
      await api.delete(`/users/me/sessions/${id}`)
      sessions.value = sessions.value.filter(x => x.id !== id)
      snackMsg.value = t('settings.sessions.kicked')
      snack.value = true
    } catch (e: unknown) {
      snackMsg.value = (e as { response?: { data?: { error?: string } } })?.response?.data?.error ?? t('common.op.fail')
      snack.value = true
    }
  }

  async function kickAll () {
    // 一键下线全设备不可逆：先确认（与其他危险操作同规）
    if (!(await confirm({ text: t('settings.kick.all.text'), danger: true }))) return
    try {
      const r = await api.delete('/users/me/sessions')
      sessions.value = sessions.value.filter(x => x.current)
      snackMsg.value = t('settings.sessions.kickedN', { n: (r.data as { kicked?: number }).kicked ?? 0 })
      snack.value = true
    } catch {
      snackMsg.value = t('common.op.fail')
      snack.value = true
    }
  }

  function sendBindEmailCode () {
    if (!emailValid.value || emailCodeLeft.value > 0 || emailCodeSending.value) return
    emailCaptcha = null
    // 人机验证在弹窗内完成：正常环境滑块，异常环境图形验证码
    emailVerifyRef.value?.open(emailChallenge.value)
  }

  function onEmailSliderPass (token: string) {
    if (emailCodeSending.value) return
    emailCodeSending.value = true
    emailCaptcha = null
    void (async () => {
      if (token) await sleep(1300)
      await sendBindEmailCodeWithHuman(token)
    })()
  }

  function onEmailCaptcha (payload: CaptchaPayload) {
    if (emailCodeSending.value) return
    emailCodeSending.value = true
    emailCaptcha = payload
    void sendBindEmailCodeWithHuman()
  }

  async function sendBindEmailCodeWithHuman (token = '') {
    const cap = emailCaptcha
    try {
      const res = await api.post('/auth/email-code', {
        email: bindEmail.value.trim(),
        purpose: 'bind',
        ...(token ? { passToken: token } : { captchaId: cap?.captchaId, captcha: cap?.captcha }),
      })
      emailVerifyRef.value?.close()
      toast(t('account.email.code.sent'))
      startEmailCodeCountdown(Number(res.data?.cooldown ?? res.data?.retryAfter ?? 60))
    } catch (error: any) {
      const msg = error?.response?.data?.error ?? t('account.email.code.fail')
      toast(msg)
      const retryAfter = Number(error?.response?.data?.retryAfter ?? error?.response?.data?.cooldown ?? 0)
      if (retryAfter > 0) startEmailCodeCountdown(retryAfter)
      if (needsHumanVerify(error)) {
        const next = challengeFromError(error)
        if (next) emailChallenge.value = next
        emailVerifyRef.value?.open(emailChallenge.value, msg)
      } else {
        emailVerifyRef.value?.close()
      }
    } finally {
      emailCodeSending.value = false
      emailCaptcha = null
    }
  }

  async function bindEmailSubmit () {
    if (!emailValid.value || bindCode.value.trim().length !== 8 || emailLoading.value) return
    if (!bindPassword.value) {
      toast(t('account.email.password.ph'))
      return
    }
    emailLoading.value = true
    try {
      const res = await api.put('/users/me/email', {
        email: bindEmail.value.trim(),
        code: bindCode.value.trim(),
        password: bindPassword.value,
      })
      auth.user = res.data
      toast(t('account.email.ok'))
      emailDialog.value = false
      bindPassword.value = ''
    } catch (error: any) {
      toast(error?.response?.data?.error ?? t('common.save.fail'))
    } finally {
      emailLoading.value = false
    }
  }

  const cacheSize = ref(t('common.loading'))
  const cacheDialog = ref(false)
  const backupDialog = ref(false)
  const cacheClearing = ref(false)
  const cacheOpts = reactive({ chat: true, media: true, local: false })
  const anyCacheChecked = computed(() => cacheOpts.chat || cacheOpts.media || cacheOpts.local)

  const KEEP_KEYS = new Set(['wx_access_token', 'wx_refresh_token', 'wx_browser_confirmed'])

  function localCacheBytes (): { size: number, keys: string[] } {

    let size = 0
    const keys: string[] = []
    for (let i = 0; i < localStorage.length; i++) {
      const k = localStorage.key(i)
      if (!k || KEEP_KEYS.has(k)) continue
      keys.push(k)
      size += (k.length + (localStorage.getItem(k)?.length ?? 0)) * 2
    }
    return { size, keys }
  }

  function humanSize (bytes: number): string {
    if (bytes < 1024) return `${bytes}B`
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)}KB`
    return `${(bytes / 1024 / 1024).toFixed(1)}MB`
  }

  async function refreshCacheSize () {
    const [chat, media, total] = await Promise.all([
      conversationCacheSize().catch(() => 0),
      Promise.resolve(mediaCacheCount()),
      idbEstimateBytes().catch(() => 0),
    ])
    const parts: string[] = []
    if (chat > 0) parts.push(t('settings.cache.part.chat', { n: chat }))
    if (media > 0) parts.push(t('settings.cache.part.media', { n: media }))
    if (total > 0) parts.push(humanSize(total))
    cacheSize.value = parts.length > 0 ? parts.join(' · ') : '0B'
  }

  async function doClearCache () {
    cacheClearing.value = true
    try {
      let cleared = 0
      if (cacheOpts.chat) {
        const n = await conversationCacheSize().catch(() => 0)
        await clearConversationCache()
        cleared += n
      }
      if (cacheOpts.media) {
        await clearMediaCache()

        try {
          if (typeof caches !== 'undefined') {
            const keys = await caches.keys()
            await Promise.all(keys.map(k => caches.delete(k)))
          }
        } catch {  }
      }
      if (cacheOpts.local) {
        const { keys } = localCacheBytes()
        for (const k of keys) localStorage.removeItem(k)
        cleared += keys.length
      }
      cacheOpts.chat = cacheOpts.media = cacheOpts.local = false
      toast(cleared > 0 ? t('settings.cache.cleared', { n: cleared }) : t('settings.cache.empty'))
      await refreshCacheSize()
      cacheDialog.value = false
    } finally {
      cacheClearing.value = false
    }
  }

  const checkingUpdate = ref(false)

  const appVersion = APP_VERSION

  const updateAvailable = computed(() => updateState.value.available)

  async function onCheckUpdate () {
    if (checkingUpdate.value) return
    checkingUpdate.value = true
    try {
      const has = await checkForUpdate(true)
      if (has) return
      const latest = updateState.value.latest
      toast(latest && latest !== RUNNING_VERSION
        ? t('settings.update.ignoredTip')
        : t('settings.update.latest', { n: formatBuild(RUNNING_VERSION) }))
    } finally {
      checkingUpdate.value = false
    }
  }

  function prefetchAbout () {
    void import('@/views/AboutView.vue').catch(() => {})
  }

  function openAbout () {
    prefetchAbout()
    void checkForUpdate(false)
    router.push({ name: 'about' })
  }

  const logoutDialog = ref(false)
  const logoutLoading = ref(false)

  async function doLogout () {
    logoutLoading.value = true
    await auth.logout()
    stopRealtime()
    logoutLoading.value = false
    router.push({ name: 'login' })
  }

  const blockedCount = ref(0)

  async function loadBlockedCount () {
    try {
      const list = await contacts.loadBlocked()
      blockedCount.value = list.length
    } catch {  }
  }

  const statusEnabled = ref(false)

  onMounted(() => {
    window.addEventListener('focus', onPermWindowFocus)
    void refreshPermStates()
    void refreshCacheSize()
    void loadBlockedCount()
    api.get('/auth/policy').then(res => {
      statusEnabled.value = !!res.data?.statusEnabled
      setHumanVerifyEnabled(res.data?.challenge !== 'none' && !!(res.data?.slider || res.data?.captcha))
    }).catch(() => {})
    window.setTimeout(prefetchAbout, 350)
    try {
      const saved = JSON.parse(localStorage.getItem('wx_notify') ?? 'null')
      if (saved) Object.assign(notify, saved)
    } catch {  }
    const p = auth.user?.privacy
    if (p) for (const k of Object.keys(privacy)) {
      if (typeof p[k] === 'boolean') privacy[k] = p[k]
    }
  })

  watch(() => auth.user?.privacy, p => {
    if (p) for (const k of Object.keys(privacy)) {
      if (typeof p[k] === 'boolean') privacy[k] = p[k]
    }
  })

  const LOG_ATTACH = 80
  const feedbackDialog = ref(false)
  const feedbackText = ref('')
  const feedbackSending = ref(false)

  const devUnlocked = ref(false)
  let devClicks = 0
  let devClickTimer: ReturnType<typeof setTimeout> | null = null

  onMounted(() => {
    devUnlocked.value = sessionStorage.getItem('wx_dev_mode') === '1'

    refreshDevLogs()
  })

  function onTitleClick () {
    devClicks++
    if (devClickTimer) clearTimeout(devClickTimer)

    devClickTimer = setTimeout(() => { devClicks = 0 }, 2500)
    if (devClicks >= 5) {
      devClicks = 0
      devUnlocked.value = true
      sessionStorage.setItem('wx_dev_mode', '1')
      toast(t('settings.dev.unlocked'))
    }
  }

  function openFeedback () {
    feedbackDialog.value = true
  }

  function closeFeedback () {
    feedbackDialog.value = false
  }

  async function sendFeedback () {
    const body = feedbackText.value.trim()
    if (!body || feedbackSending.value) return
    feedbackSending.value = true
    try {
      const client = clientSnapshot(devUnlocked.value, LOG_ATTACH)
      await api.post('/feedback', { body, client })
      feedbackText.value = ''
      feedbackDialog.value = false
      toast(t('settings.feedback.ok'))
    } catch (error: any) {
      toast(error?.response?.data?.error ?? t('settings.feedback.fail'))
    } finally {
      feedbackSending.value = false
    }
  }

  const devLogDialog = ref(false)
  const devLogLines = ref<LogEntry[]>([])

  const logCount = computed(() => devLogLines.value.length)
  const devLogLive = ref(true)
  let devLogUnsub: (() => void) | null = null

  const devLogText = computed(() => toText(devLogLines.value))

  function refreshDevLogs () {
    devLogLines.value = buffer_()
  }

  function clearDevLogs () {
    clearClientLog()
    devLogLines.value = []
  }

  async function copyDevLogs () {
    const ok = await copyText(devLogText.value || t('settings.devlogs.empty'))
    toast(ok ? t('common.copied') : t('common.copy.fail'))
  }

  function downloadDevLogs () {
    downloadClientLog(devLogLines.value)
  }

  function openDevLogs () {
    devLogDialog.value = true
    refreshDevLogs()
    if (devLogLive.value && !devLogUnsub) {
      devLogUnsub = subscribe(() => {
        if (!devLogLive.value || !devLogDialog.value) return
        devLogLines.value = buffer_()
      })
    }
  }

  watch(devLogDialog, open => {
    if (!open && devLogUnsub) {
      devLogUnsub()
      devLogUnsub = null
    }
  })

  onBeforeUnmount(() => {
    window.removeEventListener('focus', onPermWindowFocus)
    if (devLogUnsub) { devLogUnsub(); devLogUnsub = null }
    if (devClickTimer) clearTimeout(devClickTimer)

    if (emailCodeTimer) { clearInterval(emailCodeTimer); emailCodeTimer = null }
    if (emailStatusTimer) { clearTimeout(emailStatusTimer); emailStatusTimer = null }
  })
</script>
