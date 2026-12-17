/// <reference types="vite/client" />

declare module '*.scss'
declare module '*.css'
declare module 'unfonts.css'

// 兜底：纯 JS 的第三方 .vue 组件（如 vendor/dragVerifyImgChip.vue）从 <script setup lang="ts">

declare module '*.vue' {
  import type { DefineComponent } from 'vue'
  const component: DefineComponent<Record<string, unknown>, Record<string, unknown>, unknown>
  export default component
}

// 构建期注入：当前打包版本的唯一标识（vite define 全局），用于与服务端 /version.json 比对「是否有更新」。
declare const __BUILD_VERSION__: string

// pdf.js 旧浏览器兼容构建（legacy build）：复用官方类型声明
declare module 'pdfjs-dist/legacy/build/pdf.mjs' {
  export * from 'pdfjs-dist'
}
declare module 'pdfjs-dist/legacy/build/pdf.worker.min.mjs?url' {
  const url: string
  export default url
}

declare module 'virtual:readme' {
  const readme: string
  export default readme
}
