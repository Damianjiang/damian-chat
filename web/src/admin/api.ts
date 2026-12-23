export interface Health {
  ok: boolean
  time: string
}

export interface OnlineUser {
  userId: string
  nickname: string
  account?: string
  avatar?: string
  connectedAt?: string
  lastActive: string
}

export interface Online {
  count: number
  users: OnlineUser[]
}

export interface AdminAccount {
  id: string
  username: string
  nickname: string
  role: 'owner' | 'sub'
  permissions: string[]
  disabled: boolean
  createdAt: string
  createdBy: string
  lastLoginAt: string
  lastLoginIp: string
  passwordChangedAt: string
}

export interface AdminAuthResult {
  account: AdminAccount
}

export interface AdminAccountsList {
  accounts: AdminAccount[]
  permissions: string[]
}

export interface AdminUser {
  id: string
  account: string
  nickname: string
  wxId: string
  email: string
  banned: boolean
  isBot: boolean
  createdAt: string
  lastSeen: string
  contacts: number
}

export interface AdminUserSession {
  id: string
  device: string
  lastIp: string
  lastSeen: string
  createdAt: string
}

export interface AdminUserDetail extends AdminUser {
  signature: string
  region: string
  gender: string
  passwordChangedAt: string
  messages: number
  sessions: AdminUserSession[]
}

export interface AdminUserList {
  count: number
  users: AdminUser[]
}

export interface CreatedUser {
  id: string
  phone: string
  nickname: string
  wxId: string
  password: string
  note: string
}

export interface OverviewDay {
  date: string
  count?: number
  blocked?: number
  banned?: number
  honeypot?: number
}

export interface RecentAttack {
  ts: string
  kind: 'honeypot' | 'firewall' | string
  ip: string
  detail: string
}

export interface CloudflareDay {
  date: string
  requests: number
  bytes: number
  cachedBytes: number
  threats: number
  uniques: number
}

export interface CloudflareHour {
  ts: number
  requests: number
  bytes: number
}

export interface CloudflareStats {
  configured: boolean
  ok?: boolean
  pending?: boolean
  error?: string
  updatedAt?: string
  today?: { date: string; requests: number; bytes: number }
  yesterday?: { date: string; requests: number; bytes: number }
  requests?: number
  bytes?: number
  cachedBytes?: number
  threats?: number
  uniques?: number
  days?: CloudflareDay[]
  hours?: CloudflareHour[]
}

export interface MetricPoint {
  ts: number
  cpu?: number
  mem?: number
  rxBps?: number
  txBps?: number
  rxTotal?: number
  txTotal?: number
  heapMb?: number
  goroutines?: number
  online?: number
}

export interface AdminOverview {
  time: string
  uptimeSeconds: number
  history?: MetricPoint[]
  historyIntervalSeconds?: number
  users: {
    total: number
    banned: number
    online: number
    todayNew: number
    weekNew: number
    contacts: number
    growth: OverviewDay[]
    growthDays: number
  }
  attacks: {
    blockedTotal: number
    blockedToday: number
    bansTotal: number
    bansToday: number
    activeBans: number
    honeypotTotal: number
    honeypotToday: number
    honeypotOn: boolean
    honeypotTarpit: boolean
    daily: OverviewDay[]
  }
  server: {
    numCpu: number
    cpuPercent: number
    sysMemTotalMb: number
    sysMemUsedMb: number
    sysMemPercent: number
    diskTotalMb: number
    diskFreeMb: number
    diskUsedPercent: number
    dataSizeMb: number
    dataBytes: number
    dataFiles: number
    onlineUsers: number
    appVersion: string
    buildVersion: string
    goVersion: string
    osArch: string
    goroutines: number
    heapMb: number
    allocMb: number
    sysMb: number
    gcCount: number
    rxBps: number
    txBps: number
    rxTotalBytes: number
    txTotalBytes: number
  }
  cloudflare: CloudflareStats
  recentAttacks: RecentAttack[]
}

export interface SmtpProvider {
  id: string
  domains: string[]
  host: string
  port: number
  ssl: boolean
  forceFrom: boolean
}

export interface SecurityConfig {
  hasRegisterKey: boolean
  challengeMode: string
  enableCaptcha: boolean
  enableSlider: boolean
  maxLoginAttempts: number
  lockoutMinutes: number
  authPerMinute: number
  apiPerMinute: number
  fwRequestsPerMinute: number
  fwMaxConcurrent: number
  fwBytesPerMinute: number
  fwBanThreshold: number
  fwBanMinutes: number
  floodMessagesPerMinute: number
  registerMode: string
  blockTempEmail: boolean
  wxIdChangeCooldownDays: number
  smtpHost: string
  smtpPort: number
  smtpUser: string
  smtpFrom: string
  smtpSsl: boolean
  hasPass: boolean
  siteName: string
  emailIpDailyLimit: number
  enableRegistration: boolean
  enableMoments: boolean
  enableFileTransfer: boolean
  enableVoice: boolean
  enableGroups: boolean
  enableFriendAdd: boolean
  enableFavorites: boolean
  enableProfileEdit: boolean
  maxDevicesPerUser: number
  autoCleanupEnabled: boolean
  envCheckEnabled: boolean
  envCheckStrict: boolean
  messageRetentionDays: number
  maxMessagesPerConversation: number
  hasCfToken: boolean
  cfZoneId: string
  cfConfigured: boolean
  statusPublic: boolean
  statusShowCPU: boolean
  statusShowMemory: boolean
  statusShowStorage: boolean
  statusShowNetwork: boolean
  statusShowRuntime: boolean
  statusShowCF: boolean
  file: string
  smtpProviders: SmtpProvider[]
}

export interface Limits {
  maxFileMb: number
  uploadSpeedMb: number
  downloadSpeedMb: number
  maxAvatarMb: number
  keepDays: number
  maxGroupMembers: number
  maxGroupAdmins: number
  maxSelectOnCreate: number
}

export interface AssetItem {
  name: string
  sizeKb: number
  modifiedAt: string
}

export interface SliderList {
  total: number
  pages: number
  page: number
  pageSize: number
  items: AssetItem[]
}

export interface LoginBg {
  mode: string
  rippleColor: string
  color: string
  image: string
}

export interface LoginBgImages {
  total: number
  items: AssetItem[]
}

export interface FeedbackItem {
  id: string
  ts: string
  user: string
  nickname: string
  body: string
  client: string
}

export interface FeedbackList {
  count: number
  items: FeedbackItem[]
}

export interface SystemNoticeItem {
  id: string
  content: string
  publisher: string
  recalled?: boolean
  ts: string
  createdAt?: string
}

export interface SystemNoticeList {
  count: number
  items: SystemNoticeItem[]
}

export interface WelcomeNoticeConfig {
  enabled: boolean
  content: string
}

export interface HoneypotEvent {
  ts: string
  ip: string
  ua: string
  method: string
  path: string
  lure: string
  delayMs: number
  canaries: string[]
  action: string
}

export interface Canary {
  id: string
  type: string
  value: string
  createdAt: string
  plantedAt: string
}

export interface Honeypot {
  enabled: boolean
  tarpit: boolean
  events: HoneypotEvent[]
  canaries: Canary[]
}

import { locale, t } from './i18n'
import { attachReplayHeaders } from '@/lib/replayHeaders'

export class AdminApiError extends Error {
  status: number
  payload: unknown

  constructor (message: string, status: number, payload: unknown) {
    super(message)
    this.status = status
    this.payload = payload
  }
}

export function getUserPort (): number | undefined {
  return window.__ADMIN_USER_PORT__
}

let unauthorizedHandler: (() => void) | null = null
export function setUnauthorizedHandler (fn: (() => void) | null): void {
  unauthorizedHandler = fn
}

type Query = Record<string, string | number | boolean | undefined>

function buildUrl (path: string, query?: Query): string {
  if (!query) return path
  const params = new URLSearchParams()
  for (const [k, v] of Object.entries(query)) {
    if (v === undefined || v === '') continue
    params.set(k, String(v))
  }
  const qs = params.toString()
  return qs ? `${path}?${qs}` : path
}

interface RequestOptions {

  body?: unknown

  form?: FormData
  query?: Query

  skipUnauthorized?: boolean
}

async function request<T> (method: string, path: string, opts: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {
    'X-Lang': locale.value,
    'Accept-Language': locale.value,
  }
  attachReplayHeaders(headers, method)
  let body: BodyInit | undefined

  if (opts.body !== undefined) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(opts.body)
  } else if (opts.form !== undefined) {
    body = opts.form
  }

  let res: Response
  try {
    res = await fetch(buildUrl(path, opts.query), {
      method,
      headers,
      body,
      credentials: 'same-origin',
    })
  } catch {
    throw new AdminApiError(t('common.networkError'), 0, null)
  }

  const text = await res.text()
  let data: unknown = null
  if (text) {
    try { data = JSON.parse(text) } catch { data = { raw: text } }
  }

  if (!res.ok) {
    const errMsg = (data as { error?: string } | null)?.error ?? t('common.httpError', { status: res.status })
    if (res.status === 401 && !opts.skipUnauthorized) {
      unauthorizedHandler?.()
    }
    throw new AdminApiError(errMsg, res.status, data)
  }
  return data as T
}

export const fetchAdminBootstrap = () =>
  request<{ needsSetup: boolean }>('GET', '/api/admin/auth/bootstrap')

export const fetchAdminCaptcha = () =>
  request<{ id: string; image: string }>('POST', '/api/admin/auth/captcha')

export const adminLogin = (payload: { username: string; password: string; captchaId: string; captcha: string }) =>
  request<AdminAuthResult>('POST', '/api/admin/auth/login', { body: payload, skipUnauthorized: true })

export const adminLogout = () => request<{ ok: boolean }>('POST', '/api/admin/auth/logout')

export const adminMe = () => request<{ account: AdminAccount }>('GET', '/api/admin/auth/me')

export const adminChangePassword = (payload: { currentPassword: string; newPassword: string }) =>
  request<{ ok: boolean }>('PUT', '/api/admin/auth/password', { body: payload })

export const getAdminAccounts = () => request<AdminAccountsList>('GET', '/api/admin/accounts')

export const createAdminAccount = (payload: { username: string; nickname: string; password: string; permissions: string[] }) =>
  request<{ account: AdminAccount }>('POST', '/api/admin/accounts', { body: payload })

export const updateAdminAccount = (id: string, payload: { nickname: string; permissions: string[]; disabled: boolean }) =>
  request<{ account: AdminAccount }>('PUT', `/api/admin/accounts/${encodeURIComponent(id)}`, { body: payload })

export const resetAdminAccountPassword = (id: string, password: string) =>
  request<{ ok: boolean }>('PUT', `/api/admin/accounts/${encodeURIComponent(id)}/password`, { body: { password } })

export const deleteAdminAccount = (id: string) =>
  request<{ ok: boolean }>('DELETE', `/api/admin/accounts/${encodeURIComponent(id)}`)

export const getOverview = () => request<AdminOverview>('GET', '/api/admin/overview')
export const refreshCloudflare = () => request<CloudflareStats>('POST', '/api/admin/cf/refresh')
export const getHealth = () => request<Health>('GET', '/api/admin/health')
export const getOnline = () => request<Online>('GET', '/api/admin/online')
export interface LogQuery {
  q?: string
  ip?: string
  user?: string
  status?: number
  since?: string
}

export interface LogShard { name: string; bytes: number; updated: string }

export const getLogs = (type: string, lines: number, f: LogQuery = {}) =>
  request<{ lines: string[], total: number, shards: LogShard[], maxShards: number }>('GET', '/api/admin/logs', { query: { type, lines, ...f } })

export interface MaintenanceInfo {
  usage: Record<string, { bytes: number, files: number, path: string }>
  totalBytes: number
  diskFree: number
  shards: Record<string, LogShard[]>
  maxShards: number
  retentionDays: number
}

export const getMaintenance = () => request<MaintenanceInfo>('GET', '/api/admin/maintenance')

export const postMaintenanceCleanup = (payload: { logs?: boolean, temp?: boolean, cache?: boolean, data?: boolean, olderDays?: number }) =>
  request<Record<string, number | boolean>>('POST', '/api/admin/maintenance/cleanup', { body: payload })

export interface AuditVerifyResult {
  valid: boolean
  count: number
  legacy: number
  brokenAt: number
  anchored: boolean
  message: string
}

export const verifyLogs = (type: string) =>
  request<AuditVerifyResult>('POST', '/api/admin/logs/verify', { query: { type } })

export const getUsers = () => request<AdminUserList>('GET', '/api/admin/users')

export const getUserDetail = (id: string) =>
  request<AdminUserDetail>('GET', `/api/admin/users/${encodeURIComponent(id)}`)

export const createUser = (payload: { phone: string; nickname: string; password: string }) =>
  request<CreatedUser>('POST', '/api/admin/users', { body: payload })

export const resetPassword = (id: string, password: string) =>
  request<{ ok: boolean }>('PUT', `/api/admin/users/${encodeURIComponent(id)}/password`, { body: { password } })

export const setBanned = (id: string, banned: boolean) =>
  request<{ ok: boolean; banned: boolean }>('PUT', `/api/admin/users/${encodeURIComponent(id)}/banned`, { body: { banned } })

export const deleteUser = (id: string) =>
  request<{ ok: boolean; user: string; removed: Record<string, number> }>('DELETE', `/api/admin/users/${encodeURIComponent(id)}`)

export const getSecurity = () => request<SecurityConfig>('GET', '/api/admin/security')

export const putSecurity = (payload: Partial<SecurityConfig> & { smtpPass?: string; clearPass?: boolean; cfApiToken?: string; clearCfApiToken?: boolean }) =>
  request<SecurityConfig>('PUT', '/api/admin/security', { body: payload })

export const sendTestEmail = (to: string) =>
  request<{ ok: boolean; to: string }>('POST', '/api/admin/security/test-email', { body: { to } })

export const getLimits = () => request<Limits>('GET', '/api/admin/limits')

export const putLimits = (payload: Partial<Limits>) =>
  request<Limits>('PUT', '/api/admin/limits', { body: payload })

export const cleanupFiles = () => request<{ removed: number; keepDays: number }>('POST', '/api/admin/files/cleanup')
export const cleanupData = () => request<{ removedMessages: number; keepDays: number }>('POST', '/api/admin/data/cleanup')

export const getSliderBackgrounds = (page: number, pageSize: number) =>
  request<SliderList>('GET', '/api/admin/slider/backgrounds', { query: { page, pageSize } })

export const uploadSliderBackground = (file: File) => {
  const form = new FormData()
  form.append('file', file)
  return request<{ ok: boolean }>('POST', '/api/admin/slider/backgrounds', { form })
}

export const deleteSliderBackground = (name: string) =>
  request<{ ok: boolean }>('DELETE', `/api/admin/slider/backgrounds/${encodeURIComponent(name)}`)

export async function fetchSliderPreview (name: string): Promise<{ url: string; revoke: () => void }> {
  let res: Response
  try {
    res = await fetch(`/api/admin/slider/backgrounds/${encodeURIComponent(name)}/preview`, {
      credentials: 'same-origin',
    })
  } catch {
    throw new AdminApiError(t('common.networkError'), 0, null)
  }
  if (res.status === 401) unauthorizedHandler?.()
  if (!res.ok) throw new AdminApiError(t('common.previewFailed'), res.status, null)
  const blob = await res.blob()
  const url = URL.createObjectURL(blob)
  return { url, revoke: () => URL.revokeObjectURL(url) }
}

export const getLoginBg = () => request<LoginBg>('GET', '/api/admin/login-background')
export const putLoginBg = (payload: Partial<LoginBg>) =>
  request<LoginBg>('PUT', '/api/admin/login-background', { body: payload })
export const getLoginBgImages = () => request<LoginBgImages>('GET', '/api/admin/login-background/images')

export const uploadLoginBgImage = (file: File) => {
  const form = new FormData()
  form.append('file', file)
  return request<{ ok: boolean; name: string }>('POST', '/api/admin/login-background/images', { form })
}

export const deleteLoginBgImage = (name: string) =>
  request<{ ok: boolean }>('DELETE', `/api/admin/login-background/images/${encodeURIComponent(name)}`)

export const getFeedback = (limit: number) =>
  request<FeedbackList>('GET', '/api/admin/feedback', { query: { limit } })

export const deleteFeedback = (id: string) =>
  request<{ ok: boolean; error?: string }>('DELETE', `/api/admin/feedback/${encodeURIComponent(id)}`)

export const getWelcomeNotice = () =>
  request<WelcomeNoticeConfig>('GET', '/api/admin/welcome-notice')

export const saveWelcomeNotice = (enabled: boolean, content: string) =>
  request<{ ok: boolean; enabled: boolean; content: string; error?: string }>('PUT', '/api/admin/welcome-notice', {
    body: { enabled, content },
  })

export const getNotices = (limit = 200) =>
  request<SystemNoticeList>('GET', '/api/admin/notices', { query: { limit } })

export const createNotice = (content: string) =>
  request<{ ok: boolean; message?: unknown; error?: string }>('POST', '/api/admin/notices', { body: { content } })

export const deleteNotice = (id: string) =>
  request<{ ok: boolean; error?: string }>('DELETE', `/api/admin/notices/${encodeURIComponent(id)}`)

export const updateNotice = (id: string, content: string) =>
  request<{ ok: boolean; error?: string }>('PUT', `/api/admin/notices/${encodeURIComponent(id)}`, { body: { content } })

export const recallNotice = (id: string) =>
  request<{ ok: boolean; error?: string }>('POST', `/api/admin/notices/${encodeURIComponent(id)}/recall`)

export const getHoneypot = (limit: number) =>
  request<Honeypot>('GET', '/api/admin/honeypot', { query: { limit } })

export const setHoneypot = (enabled: boolean, tarpit: boolean) =>
  request<{ ok: boolean; enabled: boolean; tarpit: boolean }>('PUT', '/api/admin/honeypot', {
    query: { enabled, tarpit },
  })
