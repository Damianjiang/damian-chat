<template>
  <v-sheet class="wx-panes" flat>
    <div class="wx-pane-bar wx-chat-bar">
      <v-btn v-if="isMobile" icon="mdi-arrow-left" variant="text" @click="goBack" />

      <v-toolbar-title class="text-body-large font-weight-medium" @click="onTitleClick">{{ t('settings.title') }}</v-toolbar-title>
    </div>

    <div class="wx-settings-bg flex-grow-1 overflow-y-auto wx-scroll pa-2">

      <v-list bg-color="surface" class="wx-settings-group">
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
            <span class="text-body-medium text-medium-emphasis mr-1 wx-wxid-text">{{ auth.user?.wxId || '--' }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>

        <v-list-item @click="openEmailDialog">
          <v-list-item-title>{{ t('account.email') }}</v-list-item-title>
          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1 wx-wxid-text">{{ auth.user?.email || t('account.email.notBound') }}</span>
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

      <v-list bg-color="surface" class="wx-settings-group mt-2">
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
                <v-btn v-bind="props" class="wx-lang-btn" density="comfortable" size="small" variant="tonal">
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

        <v-list-item @click="onCheckUpdate">
          <v-list-item-title>{{ t('settings.update') }}</v-list-item-title>

          <template #append>
            <span v-if="checkingUpdate" class="text-body-small text-medium-emphasis mr-1">{{ t('settings.update.checking') }}</span>
            <v-icon v-if="updateAvailable" color="secondary" icon="mdi-update" size="20" />
            <v-icon v-else icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>
      </v-list>

      <v-list bg-color="surface" class="wx-settings-group mt-2">
        <v-list-item @click="openAbout">
          <v-list-item-title>{{ t('settings.about') }}</v-list-item-title>

          <template #append>
            <span class="text-body-medium text-medium-emphasis mr-1">{{ t('settings.version') }} {{ appVersion }}</span>
            <v-icon icon="mdi-chevron-right" size="small" />
          </template>
        </v-list-item>
      </v-list>

      <template v-if="devUnlocked">
        <v-list bg-color="surface" class="wx-settings-group mt-2">
          <v-list-item @click="openDevLogs">
            <v-list-item-title>{{ t('settings.devlogs') }}</v-list-item-title>
            <template #append>
              <span v-if="logCount > 0" class="text-body-medium text-medium-emphasis mr-1">{{ logCount }}</span>
              <v-icon icon="mdi-console" /><v-icon icon="mdi-chevron-right" size="small" />
            </template>
          </v-list-item>
        </v-list>
      </template>

      <v-list bg-color="surface" class="wx-settings-group mt-2">
        <v-list-item @click="logoutDialog = true">
          <div class="text-body-large text-center" style="width: 100%; color: #fa5151">{{ t('settings.logout') }}</div>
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

          <div v-if="pwdCaptchaRequired" class="d-flex align-center gap-2 mt-2">
            <v-text-field
              v-model="pwdCaptchaInput"
              :label="t('login.captcha')"
              :placeholder="t('login.captcha.ph')"
              density="compact"
              hide-details
              variant="outlined"
            />
            <img
              v-if="pwdCaptchaImage"
              :alt="t('login.captcha')"
              :src="pwdCaptchaImage"
              :title="t('login.captcha.refresh')"
              style="height:48px;border-radius:8px;cursor:pointer;border:1px solid rgba(0,0,0,.12);flex:0 0 auto"
              @click="refreshPwdCaptcha"
            >
          </div>
        </v-card-text>

        <v-card-actions>
          <v-spacer />
          <v-btn variant="text" @click="pwdDialog = false">{{ t('common.cancel') }}</v-btn>
          <v-btn color="primary" :disabled="!pwdValid" :loading="pwdLoading" @click="changePassword">{{ t('settings.pwd.submit') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

    <slider-captcha ref="pwdSliderRef" @success="onPwdSliderPass" />

    <slider-captcha ref="wxidSliderRef" @success="onWxidSliderPass" />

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

          <div class="d-flex align-center gap-2">
            <v-text-field
              v-model="bindCode"
              class="flex-grow-1"
              :label="t('account.email.code')"
              :placeholder="t('account.email.code.ph')"
            />

            <v-btn
              class="wx-code-btn"
              :disabled="!emailValid || emailCodeLeft > 0"
              :loading="emailCodeSending"
              variant="tonal"
              @click="sendBindEmailCode"
            >{{ emailCodeLeft > 0 ? t('account.email.code.resend', { n: emailCodeLeft }) : t('account.email.code.send') }}</v-btn>
          </div>

          <div v-if="settingsCaptchaRequired" class="d-flex align-center gap-2 mt-2">
            <v-text-field
              v-model="settingsCaptchaInput"
              class="flex-grow-1"
              density="compact"
              hide-details
              :label="t('login.captcha')"
              :placeholder="t('login.captcha.ph')"
            />
            <div class="wx-settings-captcha" :title="t('login.captcha.refresh')" @click="refreshSettingsCaptcha">
              <img v-if="settingsCaptchaImage" :alt="t('login.captcha')" :src="settingsCaptchaImage">
              <v-icon v-else icon="mdi-reload" />
            </div>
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
            :disabled="!emailValid || bindCode.trim().length !== 6 || bindPassword.length === 0"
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
            class="feedback-ta"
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
      <v-card class="devlog-card">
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
            <v-checkbox v-model="devLogLive" class="devlog-live" density="compact" hide-details :label="t('settings.devlogs.live')" />
          </div>
          <pre class="devlog-viewer">{{ devLogText || t('settings.devlogs.empty') }}</pre>
        </v-card-text>
        <v-card-actions>
          <v-spacer />
          <v-btn color="primary" variant="text" @click="devLogDialog = false">{{ t('common.close') }}</v-btn>
        </v-card-actions>
      </v-card>
    </v-dialog>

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
  import { isPageMode } from '@/lib/device'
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
  import SliderCaptcha from '@/components/SliderCaptcha.vue'
    import { useAuthStore } from '@/stores/auth'
  import { useContactsStore } from '@/stores/contacts'
  import { useLanguageStore } from '@/stores/language'
  import { clearConversationCache, conversationCacheSize } from '@/stores/conversations'

  const router = useRouter()
  const auth = useAuthStore()
  const contacts = useContactsStore()
  const langStore = useLanguageStore()

  const isMobile = isPageMode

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

  const pwdCaptchaRequired = ref(true)
  const pwdSliderRequired = ref(true)
  const pwdCaptchaId = ref('')
  const pwdCaptchaImage = ref('')
  const pwdCaptchaInput = ref('')
  const pwdPassToken = ref('')
  const pwdSliderRef = ref<{ open: () => void } | null>(null)

  const wxidSliderRef = ref<{ open: () => void } | null>(null)
  async function refreshPwdCaptcha () {
    try {
      const res = await api.get('/auth/captcha')
      pwdCaptchaId.value = res.data.captchaId
      pwdCaptchaImage.value = res.data.image
      pwdCaptchaInput.value = ''
    } catch {  }
  }

  async function openPwdDialog () {
    pwdDialog.value = true
    pwdPassToken.value = ''
    try {
      await api.get('/auth/policy')
    } catch {  }
    // 人机验证为服务端强制项：前端固定要求，不因策略字段降级
    pwdCaptchaRequired.value = true
    pwdSliderRequired.value = true
    await refreshPwdCaptcha()
  }

  function changePassword () {
    if (pwdCaptchaRequired.value && !pwdCaptchaInput.value.trim()) {
      toast(t('login.captcha.ph'))
      return
    }
    if (pwdSliderRequired.value) {
      pwdSliderRef.value?.open()
      return
    }
    void submitPassword()
  }

  function onPwdSliderPass (token: string) {
    if (pwdLoading.value) return   // 防重入：滑块二次通过不双发
    pwdPassToken.value = token
    void (async () => {

      await sleep(1500)
      await submitPassword()
    })()
  }

  async function submitPassword () {
    if (pwdLoading.value) return
    pwdLoading.value = true
    try {
      await api.post('/account/password', {
        oldPassword: oldPwd.value,
        newPassword: newPwd.value,
        captchaId: pwdCaptchaRequired.value ? pwdCaptchaId.value : undefined,
        captcha: pwdCaptchaRequired.value ? pwdCaptchaInput.value.trim() : undefined,
        passToken: pwdPassToken.value || undefined,
      })
      toast(t('settings.pwd.ok'))
      pwdDialog.value = false
      await auth.logout()
      stopRealtime()
      router.push({ name: 'login' })
    } catch (error: any) {
      const needCaptcha = !!error?.response?.data?.needCaptcha
      const needSlider = !!error?.response?.data?.needSlider
      toast(error?.response?.data?.error ?? t('settings.pwd.fail'))
      // 验证码/滑块都是一次性的：失败后必须换一张、重置 token
      pwdPassToken.value = ''
      if (pwdCaptchaRequired.value) await refreshPwdCaptcha()

      if (needCaptcha || needSlider) pwdSliderRef.value?.open()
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
  const privacy = reactive<Record<string, boolean>>({ searchable: true, strangerMoments: true, signatureVisible: true, searchByPhone: true, searchByWxId: true })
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

  function openWxidDialog () {
    newWxId.value = auth.user?.wxId ?? ''
    wxidCooldownAt.value = ''
    wxidError.value = ''
    wxidLoading.value = false
    wxidDialog.value = true
  }

  function fmtDate (iso: string): string {
    const d = new Date(iso)
    if (Number.isNaN(d.getTime())) return iso
    const p = (n: number) => String(n).padStart(2, '0')
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}`
  }

  async function changeWxId (passToken?: string) {
    if (!wxidValid.value || wxidLoading.value) return
    wxidLoading.value = true
    wxidError.value = ''
    wxidCooldownAt.value = ''
    try {
      const res = await api.put('/users/me/wxid', { wxId: newWxId.value.trim(), passToken })
      auth.user = res.data
      toast(t('account.wxid.ok'))
      wxidDialog.value = false
    } catch (error: any) {

      if (error?.response?.data?.needCaptcha) {
        wxidSliderRef.value?.open()
        return
      }

      const next = error?.response?.data?.nextAllowedAt
      if (next) {
        wxidCooldownAt.value = fmtDate(next)
        toast(t('account.wxid.cooldown', { date: wxidCooldownAt.value }))
      } else {
        wxidError.value = error?.response?.data?.error ?? t('common.save.fail')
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
    void (async () => {
      try {
        await sleep(1500)
        await changeWxId(token)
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
  const emailValid = computed(() => /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(bindEmail.value.trim()))

  const settingsPolicyLoaded = ref(false)
  const settingsCaptchaRequired = ref(true)
  const settingsCaptchaId = ref('')
  const settingsCaptchaImage = ref('')
  const settingsCaptchaInput = ref('')

  async function refreshSettingsCaptcha () {
    try {
      const res = await api.get('/auth/captcha')
      settingsCaptchaId.value = res.data.captchaId
      settingsCaptchaImage.value = res.data.image
      settingsCaptchaInput.value = ''
    } catch {  }
  }

  async function openEmailDialog () {
    bindEmail.value = auth.user?.email ?? ''
    bindCode.value = ''
    settingsCaptchaInput.value = ''
    emailDialog.value = true

    if (!settingsPolicyLoaded.value) {
      try {
        await api.get('/auth/policy')

        settingsCaptchaRequired.value = true
        settingsPolicyLoaded.value = true
      } catch {  }
    }
    if (settingsCaptchaRequired.value) await refreshSettingsCaptcha()
  }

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

  function startEmailCodeCountdown () {
    emailCodeLeft.value = 60
    if (emailCodeTimer) clearInterval(emailCodeTimer)
    emailCodeTimer = setInterval(() => {
      emailCodeLeft.value--
      if (emailCodeLeft.value <= 0 && emailCodeTimer) {
        clearInterval(emailCodeTimer)
        emailCodeTimer = null
      }
    }, 1000)
  }

  async function sendBindEmailCode () {
    if (!emailValid.value || emailCodeLeft.value > 0 || emailCodeSending.value) return
    if (settingsCaptchaRequired.value && !settingsCaptchaInput.value.trim()) {
      toast(t('login.captcha.ph'))
      return
    }
    emailCodeSending.value = true
    try {
      await api.post('/auth/email-code', {
        email: bindEmail.value.trim(),
        captchaId: settingsCaptchaId.value || undefined,
        captcha: settingsCaptchaRequired.value ? settingsCaptchaInput.value.trim() : undefined,
      })
      toast(t('account.email.code.sent'))
      startEmailCodeCountdown()

      if (settingsCaptchaRequired.value) await refreshSettingsCaptcha()
    } catch (error: any) {
      toast(error?.response?.data?.error ?? t('account.email.code.fail'))
      if (settingsCaptchaRequired.value) await refreshSettingsCaptcha()
    } finally {
      emailCodeSending.value = false
    }
  }

  async function bindEmailSubmit () {
    if (!emailValid.value || bindCode.value.trim().length !== 6 || emailLoading.value) return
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

  function openAbout () {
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

  onMounted(() => {
    window.addEventListener('focus', onPermWindowFocus)
    void refreshPermStates()
    void refreshCacheSize()
    void loadBlockedCount()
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
  })
</script>

<style scoped>
.wx-chat-bar {
  border-bottom: 1px solid rgb(var(--v-theme-wechat-divider));
}

.wx-settings-bg {
  background: #ededed;
}

.v-theme--dark .wx-settings-bg {
  background: #121212;
}

.wx-settings-group {
  border-radius: 10px;
  overflow: hidden;
}
.dm-theme-swatches {
  display: flex;
  gap: 6px;
  align-items: center;
}

.dm-swatch {
  width: 20px;
  height: 20px;
  border: 2px solid transparent;
  border-radius: 50%;
  cursor: pointer;
  padding: 0;
  transition: transform 0.12s ease;
}

.dm-swatch:hover {
  transform: scale(1.12);
}

.dm-swatch-active {
  border-color: rgb(var(--v-theme-on-surface));
  transform: scale(1.12);
}

.feedback-ta :deep(.v-field__field) { min-height: 110px; }
.feedback-ta :deep(textarea) { line-height: 1.5; }

.devlog-viewer {
  margin: 0;
  padding: 10px;
  height: 360px;
  overflow: auto;
  white-space: pre-wrap;
  word-break: break-word;
  font-family: Consolas, "SFMono-Regular", Menlo, monospace;
  font-size: 12px;
  line-height: 1.55;
  background: #0f172a;
  color: #d7e0ef;
  border-radius: 8px;
}
.v-theme--dark .devlog-viewer { background: #000; }
.devlog-live { margin: 0 !important; }

.wx-wxid-text { max-width: 160px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.wx-code-btn { flex: 0 0 auto; }

.wx-settings-captcha {
  flex: 0 0 auto;
  width: 110px;
  height: 40px;
  border: 1px solid rgba(0, 0, 0, 0.14);
  border-radius: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  overflow: hidden;
  cursor: pointer;
  background: #ffffff;
}
.v-theme--dark .wx-settings-captcha {
  background: rgba(255, 255, 255, 0.06);
  border-color: rgba(255, 255, 255, 0.16);
}
.wx-settings-captcha img { width: 100%; height: 100%; object-fit: contain; }

.wx-lang-btn {
  background: rgba(0, 0, 0, 0.05);
  border: 1px solid rgba(0, 0, 0, 0.12);
  color: #1a1a1a;
}
.wx-lang-btn:hover { background: rgba(0, 0, 0, 0.09); }
html[data-dm-mode='dark'] .wx-lang-btn {
  background: rgba(255, 255, 255, 0.12);
  border-color: rgba(255, 255, 255, 0.18);
  color: #f5f5f5;
}
html[data-dm-mode='dark'] .wx-lang-btn:hover { background: rgba(255, 255, 255, 0.18); }

</style>
