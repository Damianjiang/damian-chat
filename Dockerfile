# ============================================================================
# 大面聊天 · Damian Chat（Go 版）— 多阶段构建
#   阶段 1 (web)  : 构建 Vue 3 + Vuetify 前端 → server/wwwroot 与 server/adminweb
#   阶段 2 (api)  : 编译 Go 单包后端 wechatweb.exe / wechatweb（含静态托管）
#   阶段 3 (run)  : 运行时（scratch / alpine），仅需此镜像
#
# 构建:
#   docker build -t damian-chat .
# 运行 (数据/日志持久化到宿主机卷):
#   docker run -d --name damian-chat \
#     -p 30021:30021 \
#     -v damian-data:/app/data \
#     -v damian-logs:/app/logs \
#     damian-chat
#   → 用户站 http://localhost:30021
#   → Web 管理后台只监听容器内 127.0.0.1:30022（不对外暴露；本机可用 docker exec 或 SSH 隧道访问）
# ============================================================================

# ---- Stage 1: 前端构建（用户站 + Web 管理后台）----
FROM node:20-alpine AS web
WORKDIR /src
COPY web/package.json web/package-lock.json ./web/
RUN cd web && npm ci
COPY web/ ./web/
RUN cd web && npm run build-only

# ---- Stage 2: Go 后端编译 ----
FROM golang:1.23-alpine AS api
WORKDIR /src
COPY server/ ./server/
RUN cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o /out/wechatweb .

# ---- Stage 3: 运行时 ----
FROM alpine:3.20
RUN apk add --no-cache tzdata ca-certificates
WORKDIR /app
COPY --from=api /out/wechatweb ./wechatweb
COPY --from=web /src/server/wwwroot ./wwwroot
COPY --from=web /src/server/adminweb ./adminweb

# 用户站默认监听 30021；管理后台固定回环 127.0.0.1:30022，可用 WX_ADMIN_LISTEN 覆盖（仍强制回环）
ENV WX_LISTEN=0.0.0.0:30021
ENV WX_ADMIN_LISTEN=127.0.0.1:30022
EXPOSE 30021

# 运行时生成 data/（用户数据 / 密钥 / 文件）与 logs/
VOLUME ["/app/data", "/app/logs"]

ENTRYPOINT ["/app/wechatweb"]