# 大面聊天 · Damian Chat

[简体中文](#简体中文) · [繁體中文](#繁體中文) · [English](#english)

---

## 简体中文

大面聊天是一套可自托管的类微信即时通讯系统：Go 单包后端 + Vue 3 / Vuetify 前端，数据全部保存在本机，支持桌面与手机浏览器。

### 功能

- 私聊 / 群聊：文本、图片、语音、文件、引用、撤回、转发、拍一拍、@成员、群公告。
- 群管理：按群号加群、入群审批、全员 / 单人限时禁言、群投票、群接龙。
- 朋友圈、收藏、好友与隐私开关、登录设备管理、大面号（自定义 ID）。
- 简体中文 / 繁體中文 / English，亮色 / 暗色主题，PDF / 文本预览，多端离线缓存。
- 个性化与本地备份：毛玻璃 / 半透明界面、自定义壁纸、界面动效；聊天记录与设置支持本地导入导出，导出文件使用当前账号密码加密（仅本机处理，不上传服务器）。
- 在线状态与通知：联系人可见在线状态（可在设置中关闭）、系统通知与未读红点、新用户欢迎通知。

### 安全

- 图形 + 滑块双验证码、登录失败锁定、按 IP / 账号限流、消息防洪泛、流量防火墙与自动封禁。
- 用户站与管理后台端口分离，管理后台仅监听 `127.0.0.1` 并拒绝非回环 Host 与跨站请求。
- 管理员账号仅可通过本机桌面管理端配置；写请求防重放，文件下载票据绑定客户端 IP，登录态使用 HttpOnly Cookie。
- 内置蜜罐、敏感词过滤；反向代理场景自动识别真实客户端 IP（`WX_TRUSTED_PROXIES` 可追加可信代理网段）。
- QQ 邮箱 SMTP 验证码注册 / 登录，拦截临时邮箱，后台可发送测试邮件。

### 快速开始

需要 Go 1.23+、Node 20+；桌面管理端需要 Python 3（含 tkinter，仅 Windows）。

```powershell
cd web
npm ci
npm run build        # 输出 server/wwwroot 与 server/adminweb

cd ..\server
go build -o wechatweb.exe .
.\wechatweb.exe      # 或双击 admin_gui.exe（或 py -3 admin_gui.py）使用桌面管理端配置端口与超级管理员并启停服务
```

- 用户站：`http://127.0.0.1:30021`（手机访问 `http://<局域网 IP>:30021`）
- 管理后台：`http://127.0.0.1:30022`（先在桌面管理端 `admin_gui.exe` 或 `admin_gui.py` 配置超级管理员账号）

**Docker**：`docker build -t damian-chat .` 后运行容器并映射 `30021` 端口，管理后台仅在容器内 `127.0.0.1:30022` 监听。

部署、HTTPS 反向代理、环境变量与排障见 [docs/deployment-guide.md](docs/deployment-guide.md)。

### 许可

[MIT](./LICENSE)

---

## 繁體中文

大面聊天是一套可自架的類微信即時通訊系統：Go 單包後端 + Vue 3 / Vuetify 前端，資料全部保存在本機，支援桌面與手機瀏覽器。

### 功能

- 私聊 / 群聊：文字、圖片、語音、檔案、引用、撤回、轉發、拍一拍、@成員、群公告。
- 群組管理：以群號加群、入群審核、全員 / 單人限時禁言、群投票、群接龍。
- 朋友圈、收藏、好友與隱私開關、登入裝置管理、大面號（自訂 ID）。
- 简体中文 / 繁體中文 / English，亮色 / 暗色主題，PDF / 文字預覽，多端離線快取。
- 個人化與本機備份：毛玻璃 / 半透明介面、自訂桌布、介面動效；聊天紀錄與設定支援本機匯入匯出，匯出檔案使用目前帳號密碼加密（僅在本機處理，不上傳伺服器）。
- 線上狀態與通知：聯絡人可見線上狀態（可在設定中關閉）、系統通知與未讀紅點、新使用者歡迎通知。

### 安全性

- 圖形 + 滑塊雙驗證碼、登入失敗鎖定、依 IP / 帳號限流、訊息防洪泛、流量防火牆與自動封禁。
- 使用者站與管理後台連接埠分離，管理後台僅監聽 `127.0.0.1` 並拒絕非回環 Host 與跨站請求。
- 管理員帳號僅可透過本機桌面管理端設定；寫入請求防重放，檔案下載票據綁定用戶端 IP，登入狀態使用 HttpOnly Cookie。
- 內建蜜罐、敏感詞過濾；反向代理場景自動識別真實用戶端 IP（`WX_TRUSTED_PROXIES` 可追加可信代理網段）。
- QQ 郵箱 SMTP 驗證碼註冊 / 登入，攔截臨時郵箱，後台可傳送測試郵件。

### 快速開始

需要 Go 1.23+、Node 20+；桌面管理端需要 Python 3（含 tkinter，僅 Windows）。

```powershell
cd web
npm ci
npm run build        # 輸出 server/wwwroot 與 server/adminweb

cd ..\server
go build -o wechatweb.exe .
.\wechatweb.exe      # 或雙擊 admin_gui.exe（或 py -3 admin_gui.py）使用桌面管理端設定連接埠與超級管理員並啟停服務
```

- 使用者站：`http://127.0.0.1:30021`（手機請開啟 `http://<區網 IP>:30021`）
- 管理後台：`http://127.0.0.1:30022`（先在桌面管理端 `admin_gui.exe` 或 `admin_gui.py` 設定超級管理員帳號）

**Docker**：`docker build -t damian-chat .` 後執行容器並對應 `30021` 連接埠，管理後台僅在容器內 `127.0.0.1:30022` 監聽。

部署、HTTPS 反向代理、環境變數與疑難排解見 [docs/deployment-guide.md](docs/deployment-guide.md)。

### 授權

[MIT](./LICENSE)

---

## English

Damian Chat is a self-hosted, WeChat-style instant messenger with a single-package Go backend and a Vue 3 / Vuetify frontend. All data stays on your machine; works in desktop and mobile browsers.

### Features

- Private / group chat: text, images, voice, files, quote reply, recall, forward, pat-a-pat, @mentions, group announcements.
- Group management: join by group number, join approval, timed mute, polls, solitaires.
- Moments, favorites, friend / privacy toggles, login device management, custom ID.
- Simplified Chinese / Traditional Chinese / English, light / dark themes, PDF / text preview, multi-device offline cache.
- Personalization & local backup: frosted-glass / translucent UI, custom wallpaper, motion effects; chat history and settings can be imported / exported locally, with exports encrypted using your account password (processed on-device only, never uploaded).
- Presence & notifications: online status visible to contacts (can be disabled in settings), system notifications with unread badge, welcome notice for new users.

### Security

- Image + slider dual captcha, login lockout, per-IP / per-account rate limits, message flood control, traffic firewall with auto-ban.
- Separate user and admin ports; the admin console binds to `127.0.0.1` only and rejects non-loopback Host headers and cross-site requests.
- Admin accounts are configured only from the local desktop manager; replay-protected writes, IP-bound file download tickets, HttpOnly session cookies.
- Built-in honeypot and sensitive-word filter; real client IPs are resolved behind reverse proxies (`WX_TRUSTED_PROXIES` extends trusted proxies).
- QQ Mail SMTP verification-code registration / sign-in, disposable-email blocking, and a test-email button in the admin console.

### Quick start

Requirements: Go 1.23+, Node 20+; Python 3 with tkinter for the Windows desktop manager.

```powershell
cd web
npm ci
npm run build        # emits server/wwwroot and server/adminweb

cd ..\server
go build -o wechatweb.exe .
.\wechatweb.exe      # or double-click admin_gui.exe (or: py -3 admin_gui.py) for the desktop manager (ports, super admin, start/stop)
```

- User site: `http://127.0.0.1:30021` (LAN / mobile: `http://<lan-ip>:30021`)
- Web admin: `http://127.0.0.1:30022` (configure the super admin in the local desktop manager first)

**Docker**: `docker build -t damian-chat .`, then run the container with port `30021` published; the admin console listens on `127.0.0.1:30022` inside the container only.

See [docs/deployment-guide.md](docs/deployment-guide.md) for deployment, HTTPS reverse proxy, environment variables, and troubleshooting.

### License

[MIT](./LICENSE)