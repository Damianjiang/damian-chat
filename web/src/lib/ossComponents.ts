import type { Lang } from '@/lib/i18n'

export type OssGroup = 'frontend' | 'build' | 'backend'

export interface OssComponent {
  id: string
  name: string
  version: string
  license: string
  group: OssGroup
  repo: string

  desc: Record<Lang, string>
}

export const OSS_COMPONENTS: OssComponent[] = [
  {
    id: 'vue',
    name: 'Vue',
    version: '3.5.43',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/vuejs/core',
    desc: {
      zh: '渐进式 JavaScript 框架，负责整个聊天界面的响应式渲染与组件化。',
      zhHant: '漸進式 JavaScript 框架，負責整個聊天介面的響應式渲染與元件化。',
      en: 'Progressive JavaScript framework powering the reactive UI and component model.',
    },
  },
  {
    id: 'vue-router',
    name: 'Vue Router',
    version: '4.6.4',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/vuejs/router',
    desc: {
      zh: 'Vue 官方路由管理器，处理聊天、通讯录、设置与关于页等页面导航。',
      zhHant: 'Vue 官方路由管理器，處理聊天、通訊錄、設定與關於頁等頁面導覽。',
      en: 'Official router for Vue, handling navigation between chat, contacts, settings and the about page.',
    },
  },
  {
    id: 'pinia',
    name: 'Pinia',
    version: '3.0.4',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/vuejs/pinia',
    desc: {
      zh: 'Vue 官方状态管理库，保存登录用户、会话、联系人、主题与语言等状态。',
      zhHant: 'Vue 官方狀態管理函式庫，儲存登入使用者、會話、聯絡人、主題與語言等狀態。',
      en: 'Official state library for Vue, storing the signed-in user, conversations, contacts, theme and language.',
    },
  },
  {
    id: 'vuetify',
    name: 'Vuetify',
    version: '4.2.4',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/vuetifyjs/vuetify',
    desc: {
      zh: 'Material Design 组件库，提供按钮、列表、对话框与亮暗主题等界面组件。',
      zhHant: 'Material Design 元件庫，提供按鈕、清單、對話框與明暗主題等介面元件。',
      en: 'Material Design component library providing buttons, lists, dialogs and light/dark theming.',
    },
  },
  {
    id: 'signalr',
    name: '@microsoft/signalr',
    version: '8.0.29',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/dotnet/aspnetcore/tree/main/src/SignalR/clients/ts/signalr',
    desc: {
      zh: '微软 SignalR 客户端，承载 WebSocket 实时消息、系统通知与安全事件推送。',
      zhHant: '微軟 SignalR 用戶端，承載 WebSocket 即時訊息、系統通知與安全事件推送。',
      en: 'Microsoft SignalR client carrying real-time messages, system notices and security events over WebSocket.',
    },
  },
  {
    id: 'axios',
    name: 'Axios',
    version: '1.20.0',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/axios/axios',
    desc: {
      zh: '基于 Promise 的 HTTP 客户端，统一处理 REST API 请求与登录令牌续期。',
      zhHant: '基於 Promise 的 HTTP 用戶端，統一處理 REST API 請求與登入權杖續期。',
      en: 'Promise-based HTTP client handling REST API calls and automatic token refresh.',
    },
  },
  {
    id: 'pdfjs',
    name: 'PDF.js',
    version: '4.10.38',
    license: 'Apache-2.0',
    group: 'frontend',
    repo: 'https://github.com/mozilla/pdf.js',
    desc: {
      zh: 'Mozilla PDF.js 发行包，在文件查看器中渲染和预览 PDF 文档。',
      zhHant: 'Mozilla PDF.js 發行包，在檔案檢視器中渲染與預覽 PDF 文件。',
      en: 'Mozilla PDF.js distribution used to render and preview PDF documents in the file viewer.',
    },
  },
  {
    id: 'qrcode',
    name: 'node-qrcode',
    version: '1.5.4',
    license: 'MIT',
    group: 'frontend',
    repo: 'https://github.com/soldair/node-qrcode',
    desc: {
      zh: '二维码生成库，用于生成个人名片与群组分享二维码。',
      zhHant: '二維碼產生函式庫，用於產生個人名片與群組分享二維碼。',
      en: 'QR code generator used for personal contact cards and group share codes.',
    },
  },
  {
    id: 'jsqr',
    name: 'jsQR',
    version: '1.4.0',
    license: 'Apache-2.0',
    group: 'frontend',
    repo: 'https://github.com/cozmo/jsQR',
    desc: {
      zh: '二维码识别库，从上传图片或摄像头画面中扫描二维码内容。',
      zhHant: '二維碼識別函式庫，從上傳圖片或攝影機畫面中掃描二維碼內容。',
      en: 'QR code scanner used to read codes from uploaded images or camera frames.',
    },
  },
  {
    id: 'mdi',
    name: '@mdi/js',
    version: '7.4.47',
    license: 'Apache-2.0',
    group: 'frontend',
    repo: 'https://github.com/Templarian/MaterialDesign-JS',
    desc: {
      zh: 'Material Design Icons 图标库，提供全站界面使用的 SVG 图标数据。',
      zhHant: 'Material Design Icons 圖示庫，提供全站介面使用的 SVG 圖示資料。',
      en: 'Material Design Icons package providing SVG icon data across the interface.',
    },
  },
  {
    id: 'roboto',
    name: '@fontsource/roboto',
    version: '5.2.7',
    license: 'OFL-1.1',
    group: 'frontend',
    repo: 'https://github.com/fontsource/fontsource',
    desc: {
      zh: 'Roboto 字体自托管发行包，统一界面西文与数字的字形显示。',
      zhHant: 'Roboto 字型自架發行包，統一介面西文與數字的字形顯示。',
      en: 'Self-hosted Roboto font package for consistent Latin text and numerals.',
    },
  },

  {
    id: 'vite',
    name: 'Vite',
    version: '7.3.7',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/vitejs/vite',
    desc: {
      zh: '前端构建工具，负责开发服务器、依赖预构建与生产环境打包。',
      zhHant: '前端建置工具，負責開發伺服器、相依預建置與正式環境打包。',
      en: 'Frontend build tool for the dev server, dependency pre-bundling and production builds.',
    },
  },
  {
    id: 'typescript',
    name: 'TypeScript',
    version: '5.9.3',
    license: 'Apache-2.0',
    group: 'build',
    repo: 'https://github.com/microsoft/TypeScript',
    desc: {
      zh: '带静态类型的 JavaScript 超集，为前端源码与构建配置提供类型检查。',
      zhHant: '帶靜態型別的 JavaScript 超集，為前端原始碼與建置設定提供型別檢查。',
      en: 'Typed superset of JavaScript providing static type checking for the frontend and configs.',
    },
  },
  {
    id: 'vue-tsc',
    name: 'vue-tsc',
    version: '3.3.12',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/vuejs/language-tools',
    desc: {
      zh: 'Vue 官方类型检查工具，在构建前检查模板与 TypeScript 类型。',
      zhHant: 'Vue 官方型別檢查工具，在建置前檢查樣板與 TypeScript 型別。',
      en: 'Official Vue type checker validating templates and TypeScript before builds.',
    },
  },
  {
    id: 'vite-plugin-vue',
    name: '@vitejs/plugin-vue',
    version: '6.0.9',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/vitejs/vite-plugin-vue',
    desc: {
      zh: 'Vite 官方 Vue 插件，支持单文件组件编译与热更新。',
      zhHant: 'Vite 官方 Vue 外掛，支援單一檔案元件編譯與熱更新。',
      en: 'Official Vue plugin for Vite enabling single-file component compilation and HMR.',
    },
  },
  {
    id: 'vite-plugin-vuetify',
    name: 'vite-plugin-vuetify',
    version: '2.1.3',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/vuetifyjs/vuetify-loader',
    desc: {
      zh: 'Vuetify 官方 Vite 插件，按需自动导入组件并转换模板资源。',
      zhHant: 'Vuetify 官方 Vite 外掛，按需自動匯入元件並轉換樣板資源。',
      en: 'Official Vuetify plugin for Vite with automatic on-demand imports and asset transforms.',
    },
  },
  {
    id: 'sass',
    name: 'sass-embedded',
    version: '1.105.1',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/sass/embedded-host-node',
    desc: {
      zh: 'Sass 官方嵌入式编译器的 Node 发行版，用于处理组件样式预处理。',
      zhHant: 'Sass 官方嵌入式編譯器的 Node 發行版，用於處理元件樣式預處理。',
      en: 'Node distribution of the official embedded Sass compiler used for stylesheet preprocessing.',
    },
  },
  {
    id: 'eslint',
    name: 'ESLint',
    version: '9.39.5',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/eslint/eslint',
    desc: {
      zh: 'JavaScript / TypeScript 代码检查工具，发现潜在错误与不规范写法。',
      zhHant: 'JavaScript / TypeScript 程式碼檢查工具，發現潛在錯誤與不規範寫法。',
      en: 'JavaScript and TypeScript linter catching potential errors and style issues.',
    },
  },
  {
    id: 'eslint-config-vuetify',
    name: 'eslint-config-vuetify',
    version: '4.7.2',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/vuetifyjs/eslint-config-vuetify',
    desc: {
      zh: 'Vuetify 官方 ESLint 配置，统一项目代码规范。',
      zhHant: 'Vuetify 官方 ESLint 設定，統一專案程式碼規範。',
      en: 'Official Vuetify ESLint config keeping project code style consistent.',
    },
  },
  {
    id: 'npm-run-all2',
    name: 'npm-run-all2',
    version: '8.0.4',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/bcomnes/npm-run-all2',
    desc: {
      zh: '并行或串行执行多个 npm 脚本，负责构建与检查流程编排。',
      zhHant: '並行或串列執行多個 npm 指令碼，負責建置與檢查流程編排。',
      en: 'Runs multiple npm scripts in parallel or sequence for build and check pipelines.',
    },
  },
  {
    id: 'unplugin-vue-components',
    name: 'unplugin-vue-components',
    version: '29.2.0',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/unplugin/unplugin-vue-components',
    desc: {
      zh: '自动按需导入 Vue 组件，减少手工注册代码。',
      zhHant: '自動按需匯入 Vue 元件，減少手動註冊程式碼。',
      en: 'Automatically imports Vue components on demand, reducing manual registration.',
    },
  },
  {
    id: 'unplugin-fonts',
    name: 'unplugin-fonts',
    version: '1.4.0',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/cssninjaStudio/unplugin-fonts',
    desc: {
      zh: '自动接入 @fontsource 字体并生成字体样式与预加载配置。',
      zhHant: '自動接入 @fontsource 字型並產生字型樣式與預載設定。',
      en: 'Integrates @fontsource fonts and generates font styles and preload configuration.',
    },
  },
  {
    id: 'vue-tsconfig',
    name: '@vue/tsconfig',
    version: '0.8.1',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/vuejs/tsconfig',
    desc: {
      zh: 'Vue 官方推荐的 TypeScript 基础配置。',
      zhHant: 'Vue 官方推薦的 TypeScript 基礎設定。',
      en: 'Recommended base TypeScript configuration from the Vue team.',
    },
  },
  {
    id: 'tsconfig-node22',
    name: '@tsconfig/node22',
    version: '22.0.6',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/tsconfig/bases',
    desc: {
      zh: 'Node.js 22 推荐 TypeScript 配置基础。',
      zhHant: 'Node.js 22 推薦 TypeScript 設定基礎。',
      en: 'Base TypeScript configuration for Node.js 22.',
    },
  },
  {
    id: 'types-node',
    name: '@types/node',
    version: '22.20.5',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/DefinitelyTyped/DefinitelyTyped',
    desc: {
      zh: 'Node.js 标准库的 TypeScript 类型声明。',
      zhHant: 'Node.js 標準函式庫的 TypeScript 型別宣告。',
      en: 'TypeScript declarations for the Node.js standard library.',
    },
  },
  {
    id: 'types-qrcode',
    name: '@types/qrcode',
    version: '1.5.6',
    license: 'MIT',
    group: 'build',
    repo: 'https://github.com/DefinitelyTyped/DefinitelyTyped',
    desc: {
      zh: 'qrcode 二维码库的 TypeScript 类型声明。',
      zhHant: 'qrcode 二維碼函式庫的 TypeScript 型別宣告。',
      en: 'TypeScript declarations for the qrcode library.',
    },
  },

  {
    id: 'go',
    name: 'Go',
    version: '1.27.5',
    license: 'BSD-3-Clause',
    group: 'backend',
    repo: 'https://github.com/golang/go',
    desc: {
      zh: 'Google 开发的静态编译语言；后端由单个 Go 程序实现 HTTP、SignalR、文件与后台服务。',
      zhHant: 'Google 開發的靜態編譯語言；後端由單一 Go 程式實現 HTTP、SignalR、檔案與後台服務。',
      en: 'Statically compiled language from Google; the single Go backend serves HTTP, SignalR, files and admin APIs.',
    },
  },
  {
    id: 'modernc-sqlite',
    name: 'modernc.org/sqlite',
    version: '1.36.3',
    license: 'BSD-3-Clause',
    group: 'backend',
    repo: 'https://github.com/modernc-org/sqlite',
    desc: {
      zh: '纯 Go 实现的 SQLite 驱动（主仓库位于 GitLab），用于本地数据库存储用户、会话、消息与后台数据。',
      zhHant: '純 Go 實作的 SQLite 驅動（主倉庫位於 GitLab），用於本機資料庫儲存使用者、會話、訊息與後台資料。',
      en: 'Pure-Go SQLite driver (canonical repo on GitLab) persisting users, conversations, messages and admin data.',
    },
  },
  {
    id: 'x-crypto',
    name: 'golang.org/x/crypto',
    version: '0.31.0',
    license: 'BSD-3-Clause',
    group: 'backend',
    repo: 'https://github.com/golang/crypto',
    desc: {
      zh: 'Go 官方扩展加密库，使用其中的 Argon2id 算法哈希用户与管理员密码。',
      zhHant: 'Go 官方擴充加密函式庫，使用其中的 Argon2id 演算法雜湊使用者與管理員密碼。',
      en: 'Official Go cryptography extensions; Argon2id hashes user and admin passwords.',
    },
  },
  {
    id: 'python',
    name: 'Python',
    version: '3.x',
    license: 'PSF-2.0',
    group: 'backend',
    repo: 'https://github.com/python/cpython',
    desc: {
      zh: '桌面管理面板（admin_gui.py）的运行环境，仅使用标准库 tkinter 与托盘能力，不依赖额外组件。',
      zhHant: '桌面管理面板（admin_gui.py）的執行環境，僅使用標準函式庫 tkinter 與系統匣能力，不依賴額外元件。',
      en: 'Runtime for the desktop manager (admin_gui.py), using only standard-library tkinter and tray support.',
    },
  },
]

export function componentsByGroup (group: OssGroup): OssComponent[] {
  return OSS_COMPONENTS.filter(c => c.group === group)
}
