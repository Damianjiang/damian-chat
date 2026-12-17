import { reactive } from 'vue'

export const securityAlertState = reactive({
  show: false,
  type: '' as 'new-device-login' | 'email-changed' | '',
  device: '',
  ip: '',
  email: '',
  time: '',
})

export function showSecurityAlert (payload: { type: string, device?: string, ip?: string, email?: string, time?: string }) {
  securityAlertState.show = true
  securityAlertState.type = (payload.type as typeof securityAlertState.type) ?? ''
  securityAlertState.device = payload.device ?? ''
  securityAlertState.ip = payload.ip ?? ''
  securityAlertState.email = payload.email ?? ''
  securityAlertState.time = payload.time ?? ''
}

export function dismissSecurityAlert () {
  securityAlertState.show = false
}
