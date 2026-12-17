# Deployment & Usage Guide · 部署与使用指南

This guide covers going **from zero to live** for the Go edition: one-machine self-hosting, Docker containers,
HTTPS via reverse proxy, the admin interfaces, and day-to-day ops + troubleshooting.

这份文档覆盖 Go 版**从零到上线**的全过程：单机自托管、Docker 容器、反向代理 HTTPS、管理端界面、
常见问题排查。读完即可独立完成部署与日常运维。

> Related: [README.md](../README.md) (features, security, quick start) · [Releases](https://github.com/Damianjiang/damian-chat/releases)

> **架构速览（Go 版）**：
> - 后端：`server/` 单包 Go（`go build -o wechatweb.exe .`，模块 `wechatweb`），同时托管用户站静态资源。
> - 前端：`cd web && npm install && npm run build`，一次构建同时输出 `server/wwwroot`（用户站）与 `server/adminweb`（Web 管理后台）。
> - 端口：用户站默认 `0.0.0.0:30021`；Web 管理后台默认仅回环 `127.0.0.1:30022`，两者彻底分离，**用户端口不暴露 `/api/admin/*`**。
> - 启动方式：`cd server && go build -o wechatweb.exe . && py -3 server\admin_gui.py`（由桌面管理端拉起并持有 `wechatweb.exe`）；Linux 直接跑 `./wechatweb` 或用 Docker。

---

# EN

## 1. What it does / 它能做什么

- **WeChat-style chat**: realtime 1v1 / group, recall, quote, save, delete, pat-a-pat, @mention, group announcement + confirmation.
- **QQ-style group management**: join by group number (open / question / approve / closed four policies), mute-all, per-member timed mute, group polls.
- **Moments / 朋友圈**: post text & media, like, comment.
- **Rich media**: image / voice / file; multi-device IndexedDB cache + offline fallback (Service Worker).
- **Account system**: email-code registration (SMTP) or direct account; WeChat-style "大面号" (random ID unsearchable by default, anti mass-add).
- **Deep security hardening (built-in)**: traffic firewall + auto-ban, dual captcha, httpOnly refresh tokens, isolated web honeypot, session-protected loopback admin API, sensitive-word filter.
- **Two admin surfaces**: a **Web admin console** on `127.0.0.1:30022` (responsive, light/dark, 简体/繁體/EN) and a **Windows desktop launcher** `server/admin_gui.py` (Python tkinter) that edits ports, starts/stops the service and opens either site; closing its window keeps it in the system tray and the service keeps running.

Data stays 100% on your machine. No cloud account, no telemetry.

## 2. Before you deploy / 部署前准备

| Need | Notes |
|---|---|
| OS | Backend is cross-platform (Windows / Linux / macOS). The desktop launcher `admin_gui.py` is Windows-oriented; on Linux / macOS use Docker or run `wechatweb` directly |
| Go 1.23+ | Only needed to compile the backend (`go version`). A prebuilt `wechatweb.exe` needs nothing |
| Node 20 + npm | Only needed to build the frontend (`npm run build`) |
| Python 3 + tkinter | Only needed for `server/admin_gui.py` on Windows |
| Browser | Chrome / Edge / Safari / modern Firefox (mobile browsers included) |
| Ports | User site `30021` (default), admin console `30022` (loopback only). Changeable via `server/wxadmin.json` or env vars |

> On first run `server/Data/` (code path `data/`) and `server/logs/` are created with locally generated keys and data (git-ignored, never uploaded).

## 3. Option 1 — Windows desktop launcher / 方式一 · Windows 桌面管理端

The lowest-friction path, good for "just get it running on my own PC":

```powershell
cd web; npm ci; npm run build; cd ..\server
go build -o wechatweb.exe .
py -3 admin_gui.py
```

Flow: build the frontend (`server/wwwroot` + `server/adminweb`) and `server\wechatweb.exe` → start the desktop launcher `py -3 server\admin_gui.py` → the launcher starts `wechatweb.exe` with `WX_LISTEN=0.0.0.0:<UserPort>`, `WX_ADMIN_LISTEN=127.0.0.1:<AdminPort>` and a random `WX_SHUTDOWN_TOKEN` → prints the LAN address.
- Closing the launcher window does **not** stop anything: it minimizes to the system tray and the Go service keeps running. Right-click the tray icon for restore / start / stop / open sites / exit; exit asks whether to stop the service.
- The launcher keeps only ports, status/PID, start/stop/restart and open-site buttons (no log box). Stop is graceful via the loopback + token endpoint, falls back to terminate/kill and verifies the ports are released; if the child crashes it is restarted automatically (up to 4 times within 60 s).
- The frontend is compiled into `server/wwwroot` and `server/adminweb`; **no separate Node process needed**.
- Other LAN devices reach the user site at `http://<this-IP>:30021` in a browser.
- Admin console: configure the super admin username and password in the local desktop manager first, then open `http://127.0.0.1:30022/` on the same machine and sign in with username + password + captcha. Admin APIs are protected by an HttpOnly session cookie plus per-module permissions; non-loopback Host headers, cross-site requests and cross-origin writes are rejected.

Stop: use the "Stop" button in the desktop manager / tray menu (or end the `wechatweb.exe` process).

## 4. Option 2 — Build & run the Go backend directly / 方式二 · 直接编译运行 Go 后端

Requirements: Go 1.23+ (Node 20 only if you need to rebuild the frontend).

```bat
cd web
npm install
npm run build          :: type-check + build → server\wwwroot and server\adminweb
cd ..\server
go build -o wechatweb.exe .
.\wechatweb.exe
```

On Linux / macOS:

```bash
cd server && go build -trimpath -ldflags="-s -w" -o wechatweb .
./wechatweb
```

Custom listen addresses (environment variables):

```bat
set WX_LISTEN=0.0.0.0:30021
set WX_ADMIN_LISTEN=127.0.0.1:30022
wechatweb.exe
```

The backend expects `wwwroot/` and `adminweb/` next to the working directory (override with `WX_WEBROOT` / `WX_ADMIN_WEBROOT`).
`WX_ADMIN_LISTEN` is forced back to `127.0.0.1` if a non-loopback address is given — the admin API is loopback-only by design.

## 5. Option 3 — Docker container / 方式三 · Docker 容器

Best for Linux / servers / team sharing. Root `Dockerfile` is a multi-stage build (Node → Go → Alpine):

```bash
docker build -t damian-chat .
docker run -d --name damian-chat \
  -p 30021:30021 \
  -v damian-data:/app/data \
  -v damian-logs:/app/logs \
  damian-chat
# → user site http://localhost:30021
```

- User data / keys / chat files live in the `damian-data` volume (`/app/data`), logs in `damian-logs` (`/app/logs`); **survive restarts**.
- Change the published port: `-p 9090:30021`.
- The Web admin console listens on `127.0.0.1:30022` *inside* the container and is not published. Reach it via SSH tunnel (`ssh -L 30022:127.0.0.1:30022 user@host`) or `docker exec`.
- For public access, put a reverse proxy with TLS in front (see §6).

## 6. Enable HTTPS / 启用 HTTPS 加密传输

The Go backend serves plain HTTP and has **no built-in TLS**. Default HTTP is fine for an internal LAN. For external / cross-network deployment, **strongly recommend encryption** or anyone can sniff credentials, JWTs, and full chat content — put Nginx / Caddy / Traefik in front and terminate TLS there:

```nginx
server {
    listen 443 ssl http2;
    server_name chat.example.com;
    ssl_certificate     /etc/nginx/certs/fullchain.pem;
    ssl_certificate_key /etc/nginx/certs/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:30021;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        # WebSocket (/hubs) 升级必需
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
    }
    client_max_body_size 1024m;   # 与「文件限制」里的单文件上限保持一致
}
```

- If the site is served from a different origin (e.g. a separate frontend dev server), list it in `WX_EXTRA_ORIGINS` (comma-separated).
- Keep the admin console on `127.0.0.1:30022` — never expose it through the proxy.
- Caddy equivalent: `chat.example.com { reverse_proxy 127.0.0.1:30021 }` (Caddy handles WebSocket and TLS automatically).

## 7. First account & basic use / 首个账号 & 基本使用

The repo ships "clean" — no pre-created accounts:

- **Web admin console** (`http://127.0.0.1:30022/`): "Users" → **Create user** (account + nickname + password; leave password empty to get a random one shown once). This first account is what you log in with. The desktop launcher's user management does the same.
- **Or registration with a password**: in "Security" → registration method, choose "Registration password" and set the registration password (at least 8 characters). The email-code mode uses SMTP only and needs no registration password.

After logging in:
- Add friends / start a group (shortcuts on the contacts tab)
- Send / recall / quote / pat-a-pat
- Post to Moments
- In Settings, change theme (light / dark), theme color / font size / UI language (简体中文 / 繁體中文 / English)

## 8. Day-to-day ops (admin surfaces) / 日常运维（管理端）

**Web admin console** — `http://127.0.0.1:30022/` (same machine). Top bar has light/dark toggle and 简体/繁體/EN switch; responsive layout works on narrow windows. Pages:

| Page | What it does |
|---|---|
| Overview / 概览 | service status, online users, traffic & health summary, quick actions |
| Users / 用户 | search, create / delete users, ban / unban (instant disconnect), reset password (instant token revocation) |
| Security / 安全 | registration password / mode, dual-captcha toggles, login lockout, rate limits, firewall params, SMTP, 大面号 cooldown |
| Limits / 限制 | file size / retention / download speed limits, message & upload throttles |
| Assets / 资源 | slider captcha images / login background management |
| Feedback / 反馈 | view / copy / delete items from the client "Settings → Issue feedback" |
| Honeypot / 蜜罐 | on/off + tarpit, view attack events and canaries (which decoy got stolen by whom) |
| Logs / 日志 | live view of `requests` / `auth` / `reports` logs |

**Desktop launcher** — `py -3 server\admin_gui.py`: edit user & admin ports (writes `server/wxadmin.json`), set the super admin username & password and click "Apply & Activate" (stops the service, writes the Argon2id hash through `wechatweb.exe gui-set-superadmin`, restarts so it takes effect), start / stop / restart the service, open the user site / Web admin console; closing the window minimizes to the tray and keeps the service running, tray menu can exit and choose whether to stop the service. The web console has no setup endpoint — the super admin can only be configured from this local desktop manager.

> Admin accounts: stored (salted password hashes only) in `server/Data/config/admin_accounts.json`. The super admin is configured from the local desktop manager (create or reset, which restarts the service and invalidates old sessions); the web console has no setup endpoint. The super admin can create sub-accounts with per-module permissions. Sign-in is protected by a one-time image captcha, failure lockout and per-IP rate limiting; sessions are HttpOnly + SameSite=Strict cookies and expire after 2h idle / 12h absolute. The admin server rejects non-loopback Host headers, `Sec-Fetch-Site: cross-site` and cross-origin non-GET requests, so other machines on the LAN cannot reach admin APIs even if the port were exposed.

## 9. Troubleshooting / 常见问题排查

| Symptom | Cause / fix |
|---|---|
| Can't open the page / connection refused | Service not running or wrong port: check the launcher / admin "Overview" shows running, verify the port; for external access confirm it listens on `0.0.0.0`, not `127.0.0.1` |
| LAN / mobile devices can't reach it | Open port 30021 in the local firewall (Windows Defender Firewall or `ufw`); listen address must include `0.0.0.0`; check the IP; phone and PC must be on the same network |
| Voice messages won't play on iPhone / Safari | Make sure you run the current build — file streaming supports `Range` / `206`; behind a proxy, do not buffer-strip `Accept-Ranges` |
| LAN devices can't open the admin console | By design: admin only listens on `127.0.0.1:30022`. Use the machine itself, or an SSH tunnel |
| Admin console says unauthorized | You're not on the loopback origin, or the admin session expired — sign in again or reload the page |
| Changed port but no effect | Port is read at startup from `wxadmin.json` / env; **restart the service** |
| Images / files won't download | The file has been cleaned up (retention days in "Limits"), or ownership check failed (you can only download media you uploaded or received) |
| Large file upload fails | Default per-file cap is 1 GB (adjustable in "Limits → File limits"); check disk space and reverse-proxy `client_max_body_size` |
| Forgot password | Admin "Users → Reset password" (instantly revokes all of that user's login sessions) |
| WebSocket disconnects behind proxy | Make sure the proxy forwards `Upgrade` / `Connection` headers and has a long `proxy_read_timeout` (see §6) |

## 10. Configuration reference / 配置参考

| File / variable | Purpose |
|---|---|
| `server/wxadmin.json` | Launcher config: `{"userPort":30021,"adminPort":30022}` |
| `server/Data/config/security.json` | Security policy: registration password / mode, captcha, rate limits, firewall, SMTP, 大面号 cooldown, file limits (admin UI saves apply immediately) |
| `server/Data/` | Runtime data: `chat.db` (SQLite database: users / chats / groups / moments, WAL mode), `files/` (media), `jwt.secret` / `admin.key` (locally generated keys), `feedback.jsonl`, `config/admin_accounts.json` and `config/security.json`. On first start, legacy `store.json` (plus any `files.json` file index) is merged into `chat.db` and renamed with a `.bak` suffix. |
| `WX_LISTEN` (`WX_ADDR`) | User site listen address, default `0.0.0.0:30021` |
| `WX_ADMIN_LISTEN` | Admin console listen address, default `127.0.0.1:30022` (non-loopback is forced back to `127.0.0.1`) |
| `WX_WEBROOT` / `WX_ADMIN_WEBROOT` | Static dirs for user site / admin console (default `wwwroot` / `adminweb` under the working directory) |
| `WX_CONFIG_DIR` / `WX_SECURITY_FILE` | Override config dir (default `Data/config`) / security.json path |
| `WX_JWT_SECRET_FILE` / `WX_ADMIN_KEY_FILE` / `WX_ADMIN_KEY` | Legacy key overrides (kept for compatibility; the admin console no longer uses static keys — sign in with an admin account instead) |
| `WX_EXTRA_ORIGINS` | Extra CORS allowed origins (comma-separated) |
| `WX_SHUTDOWN_TOKEN` | Optional; set by the desktop launcher only. When non-empty (≥16 chars) the loopback admin port accepts `POST /__gui/shutdown` with header `X-Shutdown-Token` to trigger graceful shutdown + data flush |
| `.env.example` | Template / comments for the optional env vars above; **no real secrets here** |

**Logs**: `server/logs/requests.jsonl` (request audit — high-frequency polling & file streams are skipped), `logs/auth.jsonl` (login / admin ops), `logs/reports.jsonl` (reports). Each file has a size cap + a 7-day periodic cleanup, so disk usage stays bounded.

---

# 中文

## 1. 它能做什么

- **类微信聊天**：实时私聊 / 多人群聊、消息撤回 / 引用 / 转存 / 删除、拍一拍、@成员 / @全体、群公告 + 确认回执。
- **QQ 式群管理**：按群号加群（开放 / 答题 / 审批 / 关闭四档）、全员禁言 / 按人限时禁言、群投票。
- **朋友圈**：图文发布、点赞、评论。
- **富媒体**：图片 / 语音 / 文件；多端 IndexedDB 缓存 + 离线兜底（Service Worker）。
- **账号体系**：注册密码注册或邮箱验证码注册（SMTP），二选一；微信式「大面号」（随机号默认不可搜，防批量加人）。
- **深度安全加固（内置零配置）**：流量防火墙 + 自动封禁、双验证码、httpOnly 刷新令牌、隔离式 Web 蜜罐、管理接口环回 + 密钥双门、敏感词过滤。
- **两套管理入口**：`127.0.0.1:30022` 的 **Web 管理后台**（响应式、亮/暗主题、简体/繁體/English 三语）与 Windows 桌面启动器 `server/admin_gui.py`（Python tkinter，负责改端口、启停服务、打开站点；无日志框；关闭窗口驻留系统托盘且服务继续运行）。

数据 100% 落在你自己机器，无云账号、无遥测。

## 2. 部署前准备

| 需要 | 说明 |
|---|---|
| 操作系统 | 后端跨平台（Windows / Linux / macOS）；桌面启动器 `admin_gui.py` 面向 Windows，Linux / macOS 用 Docker 或直接跑 `wechatweb` |
| Go 1.23+ | 仅编译后端时需要（`go version` 确认）；已有编译好的 `wechatweb.exe` 则无需安装 |
| Node 20 + npm | 仅重新构建前端时需要（`npm run build`） |
| Python 3 + tkinter | 仅 Windows 上用 `server/admin_gui.py` 时需要 |
| 浏览器 | Chrome / Edge / Safari / 现代 Firefox 均可（含手机浏览器） |
| 端口 | 用户站默认 `30021`，管理后台默认 `30022`（仅回环）。可在 `server/wxadmin.json` 或环境变量中修改 |

> 首次启动会在 `server/Data/`（代码路径 `data/`）与 `server/logs/` 生成密钥与数据目录（已被 `.gitignore` 排除，不进仓库、不上传）。

## 3. 方式一 · Windows 桌面管理端（推荐新手）

最省事的方式，适合「在自己电脑上先跑起来」：

```powershell
cd web; npm ci; npm run build; cd ..\server
go build -o wechatweb.exe .
py -3 admin_gui.py
```

流程：先构建前端（输出 `server/wwwroot` 与 `server/adminweb`）并编译 `server\wechatweb.exe` → 用 `py -3 server\admin_gui.py` 拉起桌面管理端 → 管理端以 `WX_LISTEN=0.0.0.0:<用户端口>`、`WX_ADMIN_LISTEN=127.0.0.1:<管理端口>` 和随机 `WX_SHUTDOWN_TOKEN` 拉起 `wechatweb.exe` → 打印局域网访问地址。
- 关闭管理端窗口**不会**停止服务：窗口最小化到系统托盘继续运行，Go 服务不受影响；右键托盘图标可恢复面板、启动/停止服务、打开用户站/后台、退出；退出时会询问是否停止服务。
- 管理端只保留端口设置、状态/PID、启动/停止/重启与打开站点按钮。停止服务走“回环 + 随机令牌”优雅停止接口，失败再 terminate/kill，并校验端口确实释放；子进程异常退出会在 60 秒内自动重启（最多 4 次）。
- 前端已编译进 `server/wwwroot` 与 `server/adminweb`，**无需单独启动 Node**。
- 局域网内其他设备用浏览器访问用户站 `http://<本机IP>:30021` 即可。
- 管理后台：本机浏览器打开 `http://127.0.0.1:30022/`。超级管理员账号在桌面管理端 `server\admin_gui.py` 的「超级管理员账号」中填写用户名与密码，点击「配置并生效」（会自动停服 → 调用 `wechatweb.exe gui-set-superadmin` 以同一套校验与 Argon2id 哈希写入账号文件 → 重启服务立即生效；密码只走 stdin，不落明文、不写日志；网页端不再提供创建超级管理员入口），之后用该管理员账号登录；后台接口使用 HttpOnly 会话 Cookie + 按模块区分的权限校验，非环回 Host、跨站请求与跨源写请求一律拒绝。

停止：在桌面管理端面板或托盘菜单点击「停止服务」（或结束 `wechatweb.exe` 进程）。

## 4. 方式二 · 直接编译运行 Go 后端

需要 Go 1.23+（重新构建前端才需要 Node 20）。

```bat
cd web
npm install
npm run build          :: 类型检查 + 构建 → 同时输出 server\wwwroot 与 server\adminweb
cd ..\server
go build -o wechatweb.exe .
.\wechatweb.exe
```

Linux / macOS：

```bash
cd server && go build -trimpath -ldflags="-s -w" -o wechatweb .
./wechatweb
```

自定义监听地址（环境变量）：

```bat
set WX_LISTEN=0.0.0.0:30021
set WX_ADMIN_LISTEN=127.0.0.1:30022
wechatweb.exe
```

后端要求工作目录下有 `wwwroot/` 与 `adminweb/`（可用 `WX_WEBROOT` / `WX_ADMIN_WEBROOT` 覆盖）。
`WX_ADMIN_LISTEN` 若被设为非回环地址会被强制改回 `127.0.0.1` —— 管理接口设计上只允许本机访问。

## 5. 方式三 · Docker 容器

适合 Linux / 服务器 / 团队共享。根目录 `Dockerfile` 为多阶段构建（Node → Go → Alpine）：

```bash
docker build -t damian-chat .
docker run -d --name damian-chat \
  -p 30021:30021 \
  -v damian-data:/app/data \
  -v damian-logs:/app/logs \
  damian-chat
# → 用户站 http://localhost:30021
```

- 用户数据 / 密钥 / 聊天文件落在 `damian-data` 卷（`/app/data`），日志在 `damian-logs` 卷（`/app/logs`），**重启不丢**。
- 改对外端口：`-p 9090:30021`。
- Web 管理后台只监听**容器内** `127.0.0.1:30022`，未对外发布；如需访问用 SSH 隧道（`ssh -L 30022:127.0.0.1:30022 user@host`）或 `docker exec`。
- 公网访问请在前方加带 TLS 的反向代理（见第 6 节）。

## 6. 启用 HTTPS 加密传输

Go 后端只提供明文 HTTP，**不内置 TLS**。内网自托管够用；对外 / 跨网络部署**强烈建议加密**，否则登录凭据、JWT、聊天全文可被抓包 —— 在 Nginx / Caddy / Traefik 上终结 TLS 后反代到本机：

```nginx
server {
    listen 443 ssl http2;
    server_name chat.example.com;
    ssl_certificate     /etc/nginx/certs/fullchain.pem;
    ssl_certificate_key /etc/nginx/certs/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:30021;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        # WebSocket（/hubs）升级必需
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
    }
    client_max_body_size 1024m;   # 与「限制」里的单文件上限保持一致
}
```

- 若前端与后端不同源（如独立前端开发服务），把来源加到 `WX_EXTRA_ORIGINS`（逗号分隔）。
- 管理后台保持在 `127.0.0.1:30022`，**不要**通过反向代理暴露。
- Caddy 等价写法：`chat.example.com { reverse_proxy 127.0.0.1:30021 }`（自动处理 WebSocket 与 TLS）。

## 7. 首个账号 & 基本使用

仓库是「干净项目」，没有预置账号：

- **Web 管理后台**（`http://127.0.0.1:30022/`）：「用户」页 → **创建用户**（账号 + 昵称 + 密码；密码留空则随机生成并只显示一次）。这是第一个账号，用它登录。桌面启动器的用户管理功能相同。
- **或注册密码注册**：在「安全」→ 注册方式选择「注册密码」，并设置至少 8 位的**注册密码**；选择「邮箱验证码」时只需配置 SMTP，无需注册密码。

登录后：
- 添加好友 / 发起群聊（通讯录快捷入口）
- 收发消息、撤回、引用、拍一拍
- 发布朋友圈
- 设置里可改主题（亮色 / 暗色）、主题色 / 字号 / 界面语言（简体中文 / 繁體中文 / English）

## 8. 日常运维（管理端）

**Web 管理后台** —— 本机打开 `http://127.0.0.1:30022/`。顶栏提供亮/暗切换与 简体/繁體/EN 切换，响应式布局适配窄窗口。各页面：

| 页面 | 能做什么 |
|---|---|
| 概览 | 服务状态、在线用户、流量与健康摘要、快捷操作 |
| 用户 | 搜索、创建 / 删除用户、封禁 / 解封（即时踢线）、重置密码（即时吊销令牌） |
| 安全 | 注册密码 / 注册方式 / 双验证码（强制开启不可关闭）/ 登录锁定 / 限流阈值 / 防火墙参数 / SMTP / 大面号冷却 |
| 限制 | 文件大小 / 保留天数 / 下载限速、消息与上传限流 |
| 资源 | 滑块验证背景图 / 登录页背景管理 |
| 反馈 | 查看 / 复制 / 删除客户端「设置 → 问题反馈」提交 |
| 蜜罐 | 开关 + tarpit、查看攻击事件与金丝雀（被谁套走了哪种诱饵） |
| 日志 | 实时查看 `requests` / `auth` / `reports` 日志 |

**桌面管理端** —— `py -3 server\admin_gui.py`：修改用户端口与管理端口（写入 `server/wxadmin.json`）、填写超级管理员用户名与密码并点击「配置并生效」、启停 / 重启服务、打开用户站与 Web 管理后台；关闭窗口最小化到系统托盘继续运行，托盘菜单可退出并选择是否停止服务。

> 管理员账号：保存在 `server/Data/config/admin_accounts.json`（密码仅存 Argon2id 加盐哈希，旧版 PBKDF2 哈希在登录成功后自动升级）。超级管理员只能通过桌面管理端配置（创建或重置，配置时自动停服→写入→重启生效，旧会话全部失效）；网页端不提供 `POST /api/admin/auth/setup` 初始化接口。登录启用一次性图形验证码、失败锁定与按 IP 限流；会话为 HttpOnly + SameSite=Strict Cookie 且不在响应体返回令牌，闲置 2 小时 / 最长 12 小时失效；修改密码同样带限流与当前密码失败锁定。后台不再向页面下发静态密钥，也不再接受 X-Admin-Key；管理端口会拒绝非环回 Host、Sec-Fetch-Site: cross-site 以及跨源非 GET 请求，所以即便端口被局域网访问到，其他机器也无法调用管理接口。

## 9. 常见问题排查

| 现象 | 原因 / 解决 |
|---|---|
| 打不开页面 / 连接被拒 | 服务没起或端口不对：看启动器 / 管理后台「概览」确认运行中，核对端口；外部访问确认监听的是 `0.0.0.0` 而非 `127.0.0.1` |
| 局域网 / 手机访问不了 | 本机防火墙放行 30021 端口（Windows Defender 防火墙或 `ufw`）；监听地址要含 `0.0.0.0`；IP 填对；手机与电脑在同一网络 |
| 苹果手机 / Safari 语音消息播不了 | 确认使用的是当前版本构建 —— 文件流已支持 `Range` / `206`；反代后不要去掉 `Accept-Ranges` |
| 局域网内打不开管理后台 | 设计如此：管理后台只监听 `127.0.0.1:30022`。请在本机访问或走 SSH 隧道 |
| 管理后台提示未授权 | 不是环回来源访问，或管理后台会话已过期 —— 重新登录或刷新页面即可 |
| 改了端口没生效 | 端口在启动时从 `wxadmin.json` / 环境变量读取，需**重启服务** |
| 图片 / 文件下不来 | 该文件已过期被清理（保留天数见「限制」），或归属校验不通过（只能下载自己 / 收到的媒体） |
| 上传大文件失败 | 单文件上限默认 1 GB（可在「限制 → 文件限制」调）；检查磁盘空间与反代的 `client_max_body_size` |
| 忘记密码 | 管理后台「用户 → 重置密码」（会即时吊销其全部登录态） |
| 反代下 WebSocket 老断 | 确认反代转发了 `Upgrade` / `Connection` 头并设置了较长的 `proxy_read_timeout`（见第 6 节） |

## 10. 配置参考

| 文件 / 变量 | 作用 |
|---|---|
| `server/wxadmin.json` | 启动器配置：`{"userPort":30021,"adminPort":30022}` |
| `server/Data/config/security.json` | 安全策略：注册密码 / 方式、验证码、限流、防火墙、SMTP、大面号冷却、文件限制（管理后台保存即时生效） |
| `server/Data/` | 运行时数据：`chat.db`（SQLite 数据库，保存用户 / 聊天 / 群组 / 朋友圈等，WAL 模式）、`files/`（媒体）、`jwt.secret` / `admin.key`（本地生成密钥）、`feedback.jsonl`、`config/admin_accounts.json` 与 `config/security.json`。首次启动会把旧的 `store.json`（以及旧 `files.json` 文件索引）自动合并迁入 `chat.db`，并把旧文件重命名为 `.bak` 备份 |
| `WX_LISTEN`（旧别名 `WX_ADDR`） | 用户站监听地址，默认 `0.0.0.0:30021` |
| `WX_ADMIN_LISTEN` | 管理后台监听地址，默认 `127.0.0.1:30022`（非回环会被强制改回 `127.0.0.1`） |
| `WX_WEBROOT` / `WX_ADMIN_WEBROOT` | 用户站 / 管理后台静态目录（默认工作目录下 `wwwroot` / `adminweb`） |
| `WX_CONFIG_DIR` / `WX_SECURITY_FILE` | 覆盖配置目录（默认 `Data/config`）/ security.json 路径 |
| `WX_JWT_SECRET_FILE` / `WX_ADMIN_KEY_FILE` / `WX_ADMIN_KEY` | 旧版密钥覆盖（仅为兼容保留；管理后台已不再使用静态密钥，请改用管理员账号登录） |
| `WX_EXTRA_ORIGINS` | 额外 CORS 允许来源（逗号分隔） |
| `WX_SHUTDOWN_TOKEN` | 可选；仅桌面启动器自动设置。非空（≥16 字符）时，仅监听回环的管理端口接受携带 `X-Shutdown-Token` 请求头的 `POST /__gui/shutdown`，触发优雅停止并落盘 |
| `.env.example` | 以上可选环境变量的模板与说明；**真实密钥不在这里**，只在本机 `Data/` 首启生成 |

**日志**：`server/logs/requests.jsonl`（请求审计，已跳过高频轮询与文件流）、`server/logs/auth.jsonl`（登录 / 管理操作）、`server/logs/reports.jsonl`（举报）。单文件有容量上限 + 7 天定期清理，磁盘占用有界。