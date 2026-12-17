import { reactive } from 'vue'

export interface ToastState {
  show: boolean
  text: string
  color: 'success' | 'error' | 'warning' | 'info'
  timeout: number
}

export const toast = reactive<ToastState>({
  show: false,
  text: '',
  color: 'success',
  timeout: 3200,
})

let timer: number | undefined

export function showToast (text: string, color: ToastState['color'] = 'success'): void {
  toast.text = text
  toast.color = color
  toast.show = true
  if (timer !== undefined) window.clearTimeout(timer)
  timer = window.setTimeout(() => { toast.show = false }, toast.timeout)
}

export function toastError (err: unknown): void {
  const msg = err instanceof Error ? err.message : String(err)
  showToast(msg || 'Error', 'error')
}
