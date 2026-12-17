import { createApp } from 'vue'

import { registerPlugins } from '@/plugins'

import App from './App.vue'

import { installHooks, mark as logMark } from '@/lib/clientlog'
// 首屏即设置 <html lang>（language store 模块副作用，按 localStorage/navigator 自动识别），避免语言闪烁
import '@/stores/language'
import 'unfonts.css'
import '@/styles/wechat.scss'

installHooks()

try {
  const app = createApp(App)
  registerPlugins(app)

  // 主题 + 低端设备自适应：两个小模块并行取（串行动态 import 在高 RTT 手机上多一跳瀑布）。都在挂载前写入 <html> 属性，避免首屏闪烁（主题变量 / .wx-low-perf 关磨砂与动效）。
  const [themeMod, perfMod] = await Promise.all([
    import('@/lib/theme').catch(() => null),
    import('@/lib/perf').catch(() => null),
  ])
  try {
    const { currentPreset, getThemeId, resolveDark } = themeMod!
    const p = currentPreset()
    const root = document.documentElement
    root.style.setProperty('--dm-primary', p.primary)
    root.style.setProperty('--dm-secondary', p.secondary)
    root.style.setProperty('--dm-accent', p.accent)
    root.style.setProperty('--dm-tint', p.surfaceTint)
    root.dataset.dmTheme = getThemeId()
    root.dataset.dmMode = resolveDark() ? 'dark' : 'light'
  } catch {  }

  try {
    perfMod?.applyPerf()
  } catch {  }

  app.mount('#app')
  logMark('Vue 已挂载')

  // 个性化（特效开关 / 组件半透明 / 用户壁纸）：读 localStorage + IndexedDB 壁纸并即时应用，不刷新也能生效；失败静默降级为默认外观。
  try {
    const { initPersonalize } = await import('@/lib/personalize')
    initPersonalize()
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
