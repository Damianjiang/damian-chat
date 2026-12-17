import { reactive } from 'vue'
import type { RouteLocationNormalized } from 'vue-router'

export type NavDirection = 'forward' | 'back' | 'lateral'

export const navMotion = reactive<{ dir: NavDirection }>({ dir: 'lateral' })

function routeRank (r: RouteLocationNormalized): number {
  if (r.name === 'about') return 2
  if (r.name === 'login') return 0
  if (!r.meta.section) return 0
  if (!r.meta.detail) return 0
  if (r.meta.detail === 'personalize') return 2
  return 1
}

function historyPos (): number | null {
  const s = window.history.state as { position?: unknown } | null
  return s && typeof s.position === 'number' ? s.position : null
}

export function installNavigationMotion (afterEach: (hook: (to: RouteLocationNormalized, from: RouteLocationNormalized, failure?: unknown) => void) => void): void {
  let lastPos: number | null = null
  afterEach((to, from, failure) => {
    if (failure) return
    const pos = historyPos()
    const fromRank = routeRank(from)
    const toRank = routeRank(to)
    let dir: NavDirection = 'lateral'

    if (to.name === 'login' || from.name === 'login') {
      dir = 'lateral'
    } else if (toRank > fromRank) {
      dir = 'forward'
    } else if (toRank < fromRank) {
      dir = 'back'
    } else if (lastPos !== null && pos !== null && pos !== lastPos) {
      dir = pos > lastPos ? 'forward' : 'back'
    }

    // 底部/侧边主导航的一级页面之间切换：用横向淡入淡出，不走推入
    if (from.meta.section && to.meta.section && !from.meta.detail && !to.meta.detail && from.meta.section !== to.meta.section) {
      dir = 'lateral'
    }

    navMotion.dir = dir
    if (pos !== null) lastPos = pos
  })
}

// 直接使用 Vuetify 官方内置过渡（与组件库同一套 Material 曲线与时长）
export function directionTransition (dir: NavDirection): string {
  if (dir === 'forward') return 'slide-x-reverse-transition'
  if (dir === 'back') return 'slide-x-transition'
  return 'fade-transition'
}
