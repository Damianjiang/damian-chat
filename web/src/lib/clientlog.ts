export type LogLevel = 'log' | 'info' | 'warn' | 'error' | 'debug'

export interface LogEntry {

  ts: number
  level: LogLevel

  msg: string

  detail?: string
}

const CAPACITY = 600

let buffer: LogEntry[] = []
let seq = 0
const listeners = new Set<(e: LogEntry) => void>()

let hooked = false

function formatArg (a: unknown): string {
  if (a instanceof Error) return a.stack ?? `${a.name}: ${a.message}`
  if (typeof a === 'object' && a !== null) {
    try {
      const s = JSON.stringify(a)
      return s ?? String(a)
    } catch {
      return String(a)
    }
  }
  return String(a)
}

function summarize (args: unknown[]): { msg: string, detail?: string } {
  const line = args.map(formatArg).join(' ')
  const msg = line.length > 300 ? line.slice(0, 300) + '…' : line
  // 仅当含 Error 对象或超长时保留完整 detail，避免普通日志把缓冲撑爆
  const hasError = args.some(a => a instanceof Error)
  const detail = (hasError || line.length > 300) ? line : undefined
  return { msg, detail }
}

function push (level: LogLevel, args: unknown[]) {
  const s = summarize(args)
  const entry: LogEntry = { ts: Date.now(), level, msg: s.msg, detail: s.detail }
  buffer.push(entry)
  if (buffer.length > CAPACITY) buffer = buffer.slice(buffer.length - CAPACITY)
  seq++
  for (const cb of listeners.values()) {
    try { cb(entry) } catch {  }
  }
}

export function installHooks () {
  if (hooked) return
  hooked = true

  const levels: LogLevel[] = ['log', 'info', 'warn', 'error', 'debug']
  for (const lvl of levels) {
    const orig = console[lvl].bind(console)
    console[lvl] = (...args: unknown[]) => {

      try { push(lvl, args) } catch {  }
      orig(...args)
    }
  }

  window.addEventListener('error', (e: ErrorEvent) => {
    const target = e.target instanceof Element ? e.target : null
    if (target && 'tagName' in target) {

      push('error', [`资源加载失败：${(target as HTMLElement).tagName} ${e.message || ''}`])
      return
    }
    if (!e.error) {

      push('error', [e.message, e.filename || '', e.lineno ?? 0])
      return
    }
    push('error', [`未捕获异常：`, e.error])
  })

  window.addEventListener('unhandledrejection', (e: PromiseRejectionEvent) => {
    const reason = e.reason
    if (reason instanceof Error) {
      push('error', [`未处理的 Promise 拒绝：`, reason])
    } else {
      push('error', ['未处理的 Promise 拒绝：', reason])
    }
  })
}

export function mark (msg: string, detail?: string) {
  push('info', [msg, detail ?? ''])
}

export function buffer_ (): LogEntry[] {
  return buffer.slice()
}

export function recent (n: number): LogEntry[] {
  return buffer.slice(Math.max(0, buffer.length - n))
}

export function clear () {
  buffer = []
  seq++
}

export function fmtEntry (e: LogEntry): string {
  const t = new Date(e.ts)
  const pad = (x: number) => (x < 10 ? '0' + x : '' + x)
  const time = `${pad(t.getHours())}:${pad(t.getMinutes())}:${pad(t.getSeconds())}.${String(t.getMilliseconds()).padStart(3, '0')}`
  const up = e.msg.replace(/\n/g, ' ')
  return `[${time}] ${e.level.toUpperCase()} ${up}`
}

export function toText (entries: LogEntry[] = buffer_()): string {
  return entries.map(fmtEntry).join('\n')
}

export function subscribe (cb: (e: LogEntry) => void): () => void {
  listeners.add(cb)
  return () => { listeners.delete(cb) }
}

export function clientSnapshot (withRecentLogs = false, maxLogs = 50): string {
  const w = window as unknown as Record<string, unknown>
  const buildVersion = (typeof __BUILD_VERSION__ !== 'undefined' ? __BUILD_VERSION__ : 'unknown')
  const lines: string[] = []
  lines.push(`版本=${buildVersion}`)
  lines.push(`UA=${navigator.userAgent}`)
  try {
    const swVersion = w.__swVersion ? String(w.__swVersion) : 'unknown'
    lines.push(`SW=${swVersion}`)
  } catch { lines.push('SW=n/a') }
  lines.push(`在线=${navigator.onLine ? 'yes' : 'no'}`)
  lines.push(`视口=${window.innerWidth}x${window.innerHeight} · 设备像素比=${window.devicePixelRatio}`)
  const theme = localStorage.getItem('dm_theme') ?? localStorage.getItem('wx_theme') ?? 'default'
  const mode = localStorage.getItem('dm_mode') ?? localStorage.getItem('wx_mode') ?? 'unknown'
  lines.push(`主题=${theme} 模式=${mode}`)

  if (withRecentLogs) {
    const logText = toText(recent(maxLogs))
    lines.push(`---- 最近 ${Math.min(maxLogs, buffer.length)} 条客户端日志 ----`)
    lines.push(logText || '（无日志）')
  }
  return lines.join('\n')
}

export function download (entries: LogEntry[] = buffer_()) {
  const text = toText(entries)
  const blob = new Blob([text], { type: 'text/plain;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `clientlog-${new Date().toISOString().slice(0, 19).replace(/[:T]/g, '')}.txt`
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
