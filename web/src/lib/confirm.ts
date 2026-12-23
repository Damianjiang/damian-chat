import { reactive } from 'vue'
import { t } from '@/lib/i18n'

export const confirmState = reactive({
  show: false,

  title: '',
  text: '',
  confirmText: '',
  cancelText: '',
  danger: true,
})

let resolver: ((ok: boolean) => void) | null = null

export function confirm (opts: {
  title?: string
  text: string
  confirmText?: string
  cancelText?: string
  danger?: boolean
}): Promise<boolean> {
  // 已有确认框时直接拒绝，防止连续点击把多个解析器堆叠
  if (confirmState.show && resolver) return Promise.resolve(false)
  confirmState.title = opts.title ?? t('common.confirm.title')
  confirmState.text = opts.text
  confirmState.confirmText = opts.confirmText ?? t('common.confirm')
  confirmState.cancelText = opts.cancelText ?? t('common.cancel')
  confirmState.danger = opts.danger ?? true
  confirmState.show = true
  return new Promise<boolean>(res => { resolver = res })
}

export function notifyDialog (text: string, title?: string): void {
  if (confirmState.show && resolver) return
  confirmState.title = title ?? t('common.confirm.title')
  confirmState.text = text
  confirmState.confirmText = t('common.confirm')
  confirmState.cancelText = ''
  confirmState.danger = false
  confirmState.show = true
  resolver = () => {}
}

export function resolveConfirm (ok: boolean): void {
  const r = resolver
  resolver = null
  confirmState.show = false
  if (r) r(ok)
}
