import { reactive } from 'vue'

import {
  adminLogin,
  adminLogout,
  adminMe,
  fetchAdminBootstrap,
  setUnauthorizedHandler,
  type AdminAccount,
} from './api'

export type AdminAuthState = 'loading' | 'setup' | 'login' | 'authed' | 'offline'

export const adminAuth = reactive({
  state: 'loading' as AdminAuthState,
  account: null as AdminAccount | null,
  detail: '',
})

export function can (perm: string): boolean {
  const acc = adminAuth.account
  if (!acc) return false
  if (acc.role === 'owner') return true
  if (!perm || perm === 'overview') return true
  return acc.permissions.includes(perm)
}

export function isOwner (): boolean {
  return adminAuth.account?.role === 'owner'
}

setUnauthorizedHandler(() => {
  if (adminAuth.state === 'authed') {
    adminAuth.account = null
    adminAuth.state = 'login'
  }
})

function errMessage (err: unknown): string {
  return err instanceof Error ? err.message : String(err)
}

export async function bootAuth (): Promise<void> {
  adminAuth.state = 'loading'
  adminAuth.detail = ''
  try {
    const boot = await fetchAdminBootstrap()
    if (boot.needsSetup) {
      adminAuth.account = null
      adminAuth.state = 'setup'
      return
    }
  } catch (err) {
    adminAuth.state = 'offline'
    adminAuth.detail = errMessage(err)
    return
  }
  try {
    const me = await adminMe()
    adminAuth.account = me.account
    adminAuth.state = 'authed'
  } catch (err) {
    const status = (err as { status?: number })?.status
    if (status === 401) {
      adminAuth.account = null
      adminAuth.state = 'login'
    } else {
      adminAuth.state = 'offline'
      adminAuth.detail = errMessage(err)
    }
  }
}

export async function loginAdmin (payload: { username: string; password: string; captchaId: string; captcha: string }): Promise<void> {
  const res = await adminLogin(payload)
  adminAuth.account = res.account
  adminAuth.state = 'authed'
}

export async function logoutAdmin (): Promise<void> {
  try { await adminLogout() } catch {  }
  adminAuth.account = null
  adminAuth.state = 'login'
}

export async function refreshMe (): Promise<void> {
  try {
    const me = await adminMe()
    adminAuth.account = me.account
  } catch {

  }
}
