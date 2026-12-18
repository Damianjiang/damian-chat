package main

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var guiShutdownReq = make(chan struct{}, 1)

var serverShutdownToken string

// initShutdownToken 确定本进程的停服令牌并落盘到 Data/shutdown.token：
// 优先使用桌面管理端通过 WX_SHUTDOWN_TOKEN 传入的令牌，否则沿用/随机生成持久令牌。
// 这样即使管理端重启后接管「外部实例」，也能读取令牌文件发起优雅停服（触发 SQLite 全量落盘）。
func initShutdownToken() {
	token := strings.TrimSpace(os.Getenv("WX_SHUTDOWN_TOKEN"))
	path := filepath.Join(workingDir(), "Data", "shutdown.token")
	if len(token) < 16 {
		if b, err := os.ReadFile(path); err == nil {
			if v := strings.TrimSpace(string(b)); len(v) >= 16 {
				token = v
			}
		}
	}
	if len(token) < 16 {
		b := make([]byte, 24)
		if _, err := rand.Read(b); err == nil {
			token = hex.EncodeToString(b)
		}
	}
	serverShutdownToken = token
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = writeFileAtomic(path, []byte(token))
	restrictToOwner(path)
}

func shutdownTokenMatches(got string) bool {
	if serverShutdownToken != "" {
		return fixedEquals(serverShutdownToken, got)
	}
	token := strings.TrimSpace(os.Getenv("WX_SHUTDOWN_TOKEN"))
	return len(token) >= 16 && fixedEquals(token, got)
}

func (a *App) handleGuiShutdown(w http.ResponseWriter, r *http.Request) {
	if serverShutdownToken == "" && len(strings.TrimSpace(os.Getenv("WX_SHUTDOWN_TOKEN"))) < 16 {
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
	if !shutdownTokenMatches(got) {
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
