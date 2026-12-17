package main

import (
	"net/http"
	"os"
	"strings"
)

var guiShutdownReq = make(chan struct{}, 1)

func (a *App) handleGuiShutdown(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(os.Getenv("WX_SHUTDOWN_TOKEN"))
	if len(token) < 16 {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		fail(w, http.StatusMethodNotAllowed, "仅支持 POST")
		return
	}
	if !isLoopbackIP(clientIP(r)) {
		fail(w, http.StatusForbidden, "仅允许本机访问")
		return
	}
	// 浏览器发起的 POST 一定带 Origin；桌面管理端（Python urllib）不会带。拒绝任何带 Origin 的调用，避免后台页面被 XSS 后借道停服（令牌也不会进入浏览器）。
	if strings.TrimSpace(r.Header.Get("Origin")) != "" {
		fail(w, http.StatusForbidden, "拒绝浏览器来源的停服请求")
		return
	}
	got := strings.TrimSpace(r.Header.Get("X-Shutdown-Token"))
	if !fixedEquals(token, got) {
		fail(w, http.StatusUnauthorized, "停止令牌无效")
		return
	}
	ok(w, map[string]any{"ok": true, "message": "服务正在优雅停止"})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	select {
	case guiShutdownReq <- struct{}{}:
	default:
	}
}
