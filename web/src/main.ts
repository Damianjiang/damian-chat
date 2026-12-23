import { createApp } from 'vue'

import { registerPlugins } from '@/plugins'

import App from './App.vue'

import { installHooks, mark as logMark } from '@/lib/clientlog'
// 首屏即设置 <html lang>（language store 模块副作用，按 localStorage/navigator 自动识别），避免语言闪烁
import '@/stores/language'
import 'unfonts.css'
import '@/styles/wechat.scss'
import '@/styles/personalize.css'
import '@/styles/motion.css'

installHooks()

try {
  const app = createApp(App)
  registerPlugins(app)

  try {
    const perfMod = await import('@/lib/perf').catch(() => null)
    perfMod?.applyPerf()
  } catch {  }

  try {
    const personalizeMod = await import('@/lib/personalize')
    personalizeMod.initPersonalize()
  } catch {  }

  app.mount('#app')
  logMark('Vue 已挂载')

  try {
    const { scheduleEnvCheck } = await import('@/lib/envGuard')
    scheduleEnvCheck()
  } catch {  }

  // Vue 挂载成功：隐藏资源加载动画；若当前离线（但靠 UI 缓存才进来），提示网络不可用
  const w = window as unknown as Record<string, ((...a: unknown[]) => void) | undefined>
  try {
    w.__wxHideLoader?.()
    if (!navigator.onLine) {
      w.__wxHideNeterr?.()
      // 有 UI 缓存才可能离线进来；此时仍提示"网络不可用"，接口不可达
      w.__wxShowNeterr?.()
    }
  } catch {  }

  try {
    const { initUpdater } = await import('@/lib/updater')
    initUpdater()
    logMark('更新检测已启动')
  } catch {  }
} catch (error) {

  console.error('[boot] Vue 挂载失败，使用纯 HTML 确认门 / 网络错误提示', error)
  try {
    ;(window as unknown as Record<string, ((...a: unknown[]) => void) | undefined>).__wxShowNeterr?.()
  } catch {  }
}
