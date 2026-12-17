package main

import (
	"net/http"
	"path/filepath"
	"strings"
)

type adminSecurityUpdate struct {
	RegisterKey            *string
	ClearRegisterKey       *bool
	EnableCaptcha          *bool
	EnableSlider           *bool
	MaxLoginAttempts       *int
	LockoutMinutes         *int
	AuthPerMinute          *int
	ApiPerMinute           *int
	FwRequestsPerMinute    *int
	FwMaxConcurrent        *int
	FwBytesPerMinute       *int64
	FwBanThreshold         *int
	FwBanMinutes           *int
	FloodMessagesPerMinute *int
	RegisterMode           *string
	WxIdChangeCooldownDays *int
	SmtpHost               *string
	SmtpPort               *int
	SmtpUser               *string
	SmtpPass               *string
	SmtpFrom               *string
	SmtpSsl                *bool
}

func (a *App) securityBody() map[string]any {
	s := a.Sec
	return map[string]any{
		"hasRegisterKey":         s.RegisterKey != "",
		"enableCaptcha":          s.EnableCaptcha,
		"enableSlider":           s.EnableSlider,
		"maxLoginAttempts":       s.MaxLoginAttempts,
		"lockoutMinutes":         s.LockoutMinutes,
		"authPerMinute":          s.AuthPerMinute,
		"apiPerMinute":           s.ApiPerMinute,
		"fwRequestsPerMinute":    s.FwRequestsPerMinute,
		"fwMaxConcurrent":        s.FwMaxConcurrent,
		"fwBytesPerMinute":       s.FwBytesPerMinute,
		"fwBanThreshold":         s.FwBanThreshold,
		"fwBanMinutes":           s.FwBanMinutes,
		"floodMessagesPerMinute": s.FloodMessagesPerMinute,
		"registerMode":           s.RegisterMode,
		"wxIdChangeCooldownDays": s.WxIdChangeCooldownDays,
		"smtpHost":               s.SmtpHost,
		"smtpPort":               s.SmtpPort,
		"smtpUser":               s.SmtpUser,
		"smtpFrom":               s.SmtpFrom,
		"smtpSsl":                s.SmtpSsl,
		"hasPass":                s.SmtpPass != "",
		"file":                   filepath.Base(securityFilePath()),
	}
}

func (a *App) handleAdminSecurityGet(w http.ResponseWriter, r *http.Request) {
	ok(w, a.securityBody())
}

func (a *App) handleAdminSecurityPut(w http.ResponseWriter, r *http.Request) {
	var req adminSecurityUpdate
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}

	s := a.Sec

	if req.RegisterKey != nil {
		key := strings.TrimSpace(*req.RegisterKey)
		if len(key) > 0 && len(key) < 8 {
			fail(w, http.StatusBadRequest, "注册密码至少 8 位（留空 = 关闭注册）")
			return
		}
		if len(key) > 0 {
			s.RegisterKey = key
		} else if req.ClearRegisterKey != nil && *req.ClearRegisterKey {
			s.RegisterKey = ""
		}
	} else if req.ClearRegisterKey != nil && *req.ClearRegisterKey {
		s.RegisterKey = ""
	}
	// 人机验证为强制安全项：任何情况下不能关闭（传 false 直接拒绝，防止绕过）
	if (req.EnableCaptcha != nil && !*req.EnableCaptcha) || (req.EnableSlider != nil && !*req.EnableSlider) {
		fail(w, http.StatusBadRequest, "人机验证为强制安全项，不能关闭")
		return
	}
	s.EnableCaptcha = true
	s.EnableSlider = true
	// 关键安全参数做安全下界/上界钳制，防止被改成极端值绕过限流/锁定
	if req.MaxLoginAttempts != nil {
		s.MaxLoginAttempts = clampInt(*req.MaxLoginAttempts, 3, 20)
	}
	if req.LockoutMinutes != nil {
		s.LockoutMinutes = clampInt(*req.LockoutMinutes, 1, 1440)
	}
	if req.AuthPerMinute != nil {
		s.AuthPerMinute = clampInt(*req.AuthPerMinute, 5, 300)
	}
	if req.ApiPerMinute != nil {
		s.ApiPerMinute = clampInt(*req.ApiPerMinute, 10, 10000)
	}
	if req.FwRequestsPerMinute != nil {
		s.FwRequestsPerMinute = clampInt(*req.FwRequestsPerMinute, 100, 1_000_000)
	}
	if req.FwMaxConcurrent != nil && *req.FwMaxConcurrent >= 2 && *req.FwMaxConcurrent < 100000 {
		s.FwMaxConcurrent = *req.FwMaxConcurrent
	}
	if req.FwBytesPerMinute != nil && *req.FwBytesPerMinute >= 1_048_576 && *req.FwBytesPerMinute < 1_073_741_824_000 {
		s.FwBytesPerMinute = *req.FwBytesPerMinute
	}
	if req.FwBanThreshold != nil {
		s.FwBanThreshold = clampInt(*req.FwBanThreshold, 10, 10000)
	}
	if req.FwBanMinutes != nil {
		s.FwBanMinutes = clampInt(*req.FwBanMinutes, 1, 10080)
	}
	if req.FloodMessagesPerMinute != nil {
		s.FloodMessagesPerMinute = clampInt(*req.FloodMessagesPerMinute, 1, 100_000)
	}
	if req.RegisterMode != nil && (*req.RegisterMode == "direct" || *req.RegisterMode == "email") {
		s.RegisterMode = *req.RegisterMode
	}
	if req.WxIdChangeCooldownDays != nil {
		s.WxIdChangeCooldownDays = clampInt(*req.WxIdChangeCooldownDays, 0, 3650)
	}
	if req.SmtpHost != nil {
		s.SmtpHost = strings.TrimSpace(*req.SmtpHost)
	}
	if req.SmtpPort != nil && *req.SmtpPort >= 1 && *req.SmtpPort <= 65535 {
		s.SmtpPort = *req.SmtpPort
	}
	if req.SmtpUser != nil {
		s.SmtpUser = strings.TrimSpace(*req.SmtpUser)
	}
	if req.SmtpPass != nil {
		s.SmtpPass = *req.SmtpPass
	}
	if req.SmtpFrom != nil {
		s.SmtpFrom = strings.TrimSpace(*req.SmtpFrom)
	}
	if req.SmtpSsl != nil {
		s.SmtpSsl = *req.SmtpSsl
	}

	s.Save()
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "admin-security-updated",
		"file":   filepath.Base(securityFilePath()),
	})
	ok(w, a.securityBody())
}
