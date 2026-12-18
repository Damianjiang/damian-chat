import { ref } from 'vue'

const STORAGE_KEY = 'wx_site_name'

function readStored (): string {
  try {
    return (localStorage.getItem(STORAGE_KEY) || '').trim()
  } catch {
    return ''
  }
}

/** 站点名称（由后台「安全设置 → 站点信息」配置，通过 /auth/policy 下发并本地缓存） */
export const siteName = ref<string>(readStored())

export function setSiteName (name: string | undefined | null): void {
  const v = String(name ?? '').trim()
  if (!v) return
  siteName.value = v
  try {
    localStorage.setItem(STORAGE_KEY, v)
  } catch {  }
}