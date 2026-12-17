#!/usr/bin/env node
/* 图标自检（构建期硬失败，不是运行时警告） */
import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs'
import { join, relative, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'
import * as mdi from '@mdi/js'
import { aliases } from 'vuetify/iconsets/mdi'

const webRoot = fileURLToPath(new URL('..', import.meta.url))
const srcDir = join(webRoot, 'src')
const serverDir = join(dirname(webRoot), 'server')

/** kebab-case 名 → @mdi/js 的 PascalCase 导出名（mdi-arrow-left → mdiArrowLeft）。 */
function toExportName (name) {
  return 'mdi' + name.slice(4).split('-').map(p => p.charAt(0).toUpperCase() + p.slice(1)).join('')
}

/** 递归收集文件（可按扩展名过滤）。 */
function walk (dir, exts) {
  const out = []
  if (!existsSync(dir)) return out
  ;(function rec (d) {
    for (const entry of readdirSync(d)) {
      const p = join(d, entry)
      if (statSync(p).isDirectory()) rec(p)
      else if (!exts || exts.test(entry)) out.push(p)
    }
  })(dir)
  return out
}

/** 源码里出现过的图标名 → 出现位置（便于报错定位）。 */
const used = new Map()
const badClass = []
const addUsed = (name, file) => {
  if (!used.has(name)) used.set(name, new Set())
  used.get(name).add(file)
}
for (const file of walk(srcDir, /\.(vue|ts)$/)) {
  const text = readFileSync(file, 'utf8')
  const rel = relative(webRoot, file)
  for (const m of text.matchAll(/\bmdi-[a-z0-9-]+\b/g)) {
    if (m[0] === 'mdi-svg') continue // 文件名 lib/mdi-svg 不是图标
    addUsed(m[0], rel)
  }
  // webfont 写法：Icon class 写成 "mdi mdi-refresh" 这类，项目没有 @mdi/font → 永远不显示
  for (const m of text.matchAll(/["'`]mdi\s+mdi-[a-z0-9-]+["'`]/g)) {
    badClass.push(`${rel}: ${m[0]}`)
  }
}

// 后端直接返回给前端的图标名（例如 /api/discovery/entries 的 icon 字段）
for (const file of walk(serverDir, /\.go$/)) {
  const text = readFileSync(file, 'utf8')
  const rel = '../server/' + relative(serverDir, file)
  for (const m of text.matchAll(/\bmdi-[a-z0-9-]+\b/g)) addUsed(m[0], rel)
}

/** 映射表里登记过的名字 → 实际使用的 @mdi/js 标识符。 */
const mapPath = join(srcDir, 'lib/mdi-svg.ts')
const mapped = new Map(
  [...readFileSync(mapPath, 'utf8').matchAll(/'(mdi-[a-z0-9-]+)'\s*:\s*(\w+)/g)]
    .map(m => [m[1], m[2]]),
)

let failed = false

const missing = [...used.keys()].filter(n => !mapped.has(n)).sort()
if (missing.length > 0) {
  failed = true
  console.error(`\n✗ 有 ${missing.length} 个图标没有登记到 src/lib/mdi-svg.ts：\n`)
  for (const name of missing) {
    console.error(`    ${name}   ← ${[...used.get(name)].join(', ')}`)
  }
  console.error('\n  修法：在 mdi-svg.ts 的 import 里加导出，并在 mdiIconPaths 里加一行映射。\n')
}

if (badClass.length > 0) {
  failed = true
  console.error(`\n✗ 发现 ${badClass.length} 处 webfont 图标 class 写法（项目已移除 @mdi/font，这些图标不会显示）：\n`)
  for (const item of badClass) console.error(`    ${item}`)
  console.error('\n  修法：改用内联 SVG（v-icon icon="mdi-xxx" 或 getMdiPath 渲染 svg path）。\n')
}

const invalid = []
for (const [name, ident] of mapped) {
  const expect = toExportName(name)
  const path = mdi[expect]
  if (ident !== expect) invalid.push(`${name} → ${ident}（应为 ${expect}）`)
  else if (typeof path !== 'string' || path.length === 0) invalid.push(`${name} → @mdi/js 中不存在或路径为空`)
}
if (invalid.length > 0) {
  failed = true
  console.error(`\n✗ 映射表里有 ${invalid.length} 个名字与 @mdi/js 官方图标不一致或不存在：\n`)
  for (const line of invalid) console.error(`    ${line}`)
  console.error('')
}

const aliasValues = [...new Set(Object.values(aliases))]
const aliasMissing = aliasValues.filter(n => !mapped.has(n)).sort()
if (aliasMissing.length > 0) {
  failed = true
  console.error(`\n✗ Vuetify 内部别名指向了未登记的图标：${aliasMissing.join(', ')}\n`)
}

if (failed) process.exit(1)

const unused = [...mapped.keys()].filter(n => !used.has(n)).sort()
console.log(`✓ 图标自检通过：${used.size} 个在用图标全部为 @mdi/js 官方名称并已登记（映射表共 ${mapped.size} 条，Vuetify 别名 ${aliasValues.length} 个全部覆盖）`)
if (unused.length > 0) {
  console.log(`  · 另有 ${unused.length} 条映射源码里没直接引用（Vuetify 内部别名可能用到，保留即可）`)
}