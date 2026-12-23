package main

import (
	"net/http"
	"strings"
)

type envCheckRequest struct {
	Signals []string `json:"signals"`
	Score   int      `json:"score"`
	Page    string   `json:"page"`
}

func (a *App) EnvGuardPolicy() (bool, bool) {
	return a.Sec.EnvGuardPolicy()
}

func (a *App) handleEnvCheck(w http.ResponseWriter, r *http.Request) {
	enabled, strict := a.EnvGuardPolicy()
	var req envCheckRequest
	_ = readJSON(r, &req)
	if !enabled {
		ok(w, map[string]any{"checked": false, "allowed": true})
		return
	}
	ua := userAgentHeader(r)
	if ua == "" {
		ua = r.Header.Get("User-Agent")
	}
	for _, bad := range blockedBotUA {
		if strings.Contains(strings.ToLower(ua), bad) {
			req.Signals = append(req.Signals, "ua:"+bad)
			req.Score += 2
			break
		}
	}
	if len(req.Signals) > 12 {
		req.Signals = req.Signals[:12]
	}
	allowed := true
	if strict && req.Score >= 3 {
		allowed = false
	}
	a.Log.Write("auth", map[string]any{
		"ts":      Now(),
		"result":  "env-check",
		"score":   req.Score,
		"signals": strings.Join(req.Signals, ","),
		"page":    safeLogText(req.Page, 128),
		"ip":      clientIP(r),
		"allowed": allowed,
	})
	if !allowed {
		fail(w, http.StatusForbidden, "当前浏览器环境未通过安全校验")
		return
	}
	ok(w, map[string]any{"checked": true, "allowed": true, "score": req.Score})
}
