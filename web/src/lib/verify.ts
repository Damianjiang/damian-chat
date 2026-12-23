export type ChallengeMode = 'slider' | 'captcha'

export interface CaptchaPayload {
  captchaId: string
  captcha: string
}

export interface VerifyDialogExpose {
  /** 打开人机验证弹窗：slider=滑块，captcha=图形验证码；message 非空时在弹窗内显示提示/错误 */
  open: (mode?: ChallengeMode, message?: string) => void
  /** 验证通过后由调用方关闭弹窗（不触发 close 事件） */
  close: () => void
  /** 验证未通过：显示错误并自动刷新题目（滑块换一张 / 图形验证码换一张） */
  fail: (msg: string) => void
}

let humanVerifyEnabled = true

export function setHumanVerifyEnabled (enabled: boolean): void {
  humanVerifyEnabled = !!enabled
}

export function isHumanVerifyEnabled (): boolean {
  return humanVerifyEnabled
}

/** 从服务端错误响应中提取应使用的验证方式（缺省返回 null） */
export function challengeFromError (error: any): ChallengeMode | null {
  const c = error?.response?.data?.challenge
  return c === 'slider' || c === 'captcha' ? c : null
}

/** 服务端是否明确要求人机验证（兼容 needCaptcha / needSlider / challenge 字段） */
export function needsHumanVerify (error: any): boolean {
  const d = error?.response?.data
  const required = !!(d && (d.needCaptcha || d.needSlider || d.challenge === 'slider' || d.challenge === 'captcha'))
  if (required) setHumanVerifyEnabled(true)
  return required
}
