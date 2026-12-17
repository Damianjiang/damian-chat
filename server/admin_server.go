package main

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 独立管理后台服务（仅环回监听，与用户站端口分离）

const (
	defaultUserAddr  = ":30021"
	defaultAdminAddr = "127.0.0.1:30022"
)

func adminListenAddr() string {
	addr := strings.TrimSpace(os.Getenv("WX_ADMIN_LISTEN"))
	if addr == "" {
		addr = defaultAdminAddr
	}
	if _, err := strconv.Atoi(addr); err == nil {
		addr = net.JoinHostPort("127.0.0.1", addr)
	} else if !strings.Contains(addr, ":") {
		addr = net.JoinHostPort("127.0.0.1", addr)
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		return defaultAdminAddr
	}
	if host == "" || !isLoopbackIP(host) {
		return net.JoinHostPort("127.0.0.1", port)
	}
	return net.JoinHostPort(host, port)
}

func adminWebRoot(wd string) string {
	if v := strings.TrimSpace(os.Getenv("WX_ADMIN_WEBROOT")); v != "" {
		return v
	}
	return filepath.Join(wd, "adminweb")
}

func (a *App) adminConfigJS(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// 双重保险：仅允许本机环回访问；若浏览器跨站加载本脚本（Sec-Fetch-Site 非 same-origin/none）则拒绝。
	if !isLoopbackIP(clientIP(r)) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site != "" && site != "same-origin" && site != "none" {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	userPort := portOfAddr(listenAddr(), 30021)
	body := "window.__ADMIN_USER_PORT__=" + strconv.Itoa(userPort) + ";\n"
	w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}

func portOfAddr(addr string, def int) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		if n, e := strconv.Atoi(strings.TrimSpace(addr)); e == nil && n > 0 && n <= 65535 {
			return n
		}
		return def
	}
	n, err := strconv.Atoi(port)
	if err != nil || n <= 0 || n > 65535 {
		return def
	}
	return n
}

func serveAdminStatic(webRoot string, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.NotFound(w, r)
		return
	}
	if pathHasPrefix(r.URL.Path, "/api") || pathHasPrefix(r.URL.Path, "/hubs") {
		http.NotFound(w, r)
		return
	}
	clean := pathCleanURL(r.URL.Path)
	rel := strings.TrimPrefix(clean, "/")
	if full, safe := safeWebPath(webRoot, rel); safe && fileExists(full) {
		serveStaticFile(w, r, full, clean)
		return
	}
	index := filepath.Join(webRoot, "index.html")
	if fileExists(index) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		http.ServeFile(w, r, index)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(localizeMessage(writerLang(w), "管理后台前端尚未编译：请在 web 目录执行 npm run build（产物输出到 server/adminweb）。")))
}

func pathCleanURL(p string) string {
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	parts := strings.Split(p, "/")
	out := make([]string, 0, len(parts))
	for _, seg := range parts {
		switch seg {
		case "", ".":
			continue
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, seg)
		}
	}
	return "/" + strings.Join(out, "/")
}

func buildAdminHandler(app *App, webRoot string) http.Handler {
	mux := http.NewServeMux()
	registerAdminRoutes(mux, app)
	mux.HandleFunc("/admin-config.js", app.adminConfigJS)
	// Python 桌面管理端优雅停止通道（需环境变量 WX_SHUTDOWN_TOKEN，仅回环 + POST + 令牌）
	mux.HandleFunc("/__gui/shutdown", app.handleGuiShutdown)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		serveAdminStatic(webRoot, w, r)
	})

	// 中间件（由外到内）：安全头（不启用 HSTS，纯 HTTP 回环）→ 语言 → 异常兜底 → 请求体上限 →
	var h http.Handler = mux
	h = mwAdminHostGuard(h)
	h = mwAdminRateLimit(h)
	h = mwReplayProtect(app, h)
	h = mwGzip(h)
	h = mwRequestHeaderGuard(true, h)
	h = mwBodyLimit(h)
	h = recoverMW(app, h)
	h = mwLang(h)
	h = mwSecurityHeaders(h, false)
	return h
}

func newAdminServer(app *App, webRoot string) *http.Server {
	return &http.Server{
		Handler:           buildAdminHandler(app, webRoot),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       2 * time.Minute,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    64 << 10,
	}
}
