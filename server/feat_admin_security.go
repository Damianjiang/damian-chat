package main

import (
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
	BlockTempEmail         *bool
	WxIdChangeCooldownDays *int
	SmtpHost               *string
	SmtpPort               *int
	SmtpUser               *string
	SmtpPass               *string
	ClearPass              *bool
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
		"blockTempEmail":         s.BlockTempEmail,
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
	if req.BlockTempEmail != nil {
		s.BlockTempEmail = *req.BlockTempEmail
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
	if req.SmtpPass != nil && len(*req.SmtpPass) > 256 {
		fail(w, http.StatusBadRequest, "SMTP 授权码过长")
		return
	}
	if req.ClearPass != nil && *req.ClearPass {
		s.SmtpPass = ""
	} else if req.SmtpPass != nil {
		if pass := strings.TrimSpace(*req.SmtpPass); pass != "" {
			s.SmtpPass = pass
		}
	}
	if req.SmtpFrom != nil {
		s.SmtpFrom = strings.TrimSpace(*req.SmtpFrom)
	}
	if req.SmtpSsl != nil {
		s.SmtpSsl = *req.SmtpSsl
	}
	if req.SmtpUser != nil {
		s.SmtpUser = strings.TrimSpace(*req.SmtpUser)
		if s.SmtpUser != "" {
			if len(s.SmtpUser) > 254 || !validEmail(s.SmtpUser) {
				fail(w, http.StatusBadRequest, "请输入正确的 QQ 邮箱地址")
				return
			}
			if isQQMailbox(s.SmtpUser) {
				// QQ / Foxmail 邮箱固定走 smtp.qq.com:465 SSL，发件人必须是邮箱本身
				s.SmtpHost = "smtp.qq.com"
				s.SmtpPort = 465
				s.SmtpSsl = true
				s.SmtpFrom = s.SmtpUser
			} else if strings.TrimSpace(s.SmtpHost) == "" {
				fail(w, http.StatusBadRequest, "邮件服务目前仅支持 QQ 邮箱（@qq.com / @foxmail.com）")
				return
			}
		} else {
			s.SmtpHost = ""
			s.SmtpFrom = ""
		}
	}
	for _, v := range []string{s.SmtpHost, s.SmtpUser, s.SmtpPass, s.SmtpFrom} {
		if strings.ContainsAny(v, "\r\n") {
			fail(w, http.StatusBadRequest, "邮件配置包含非法字符")
			return
		}
	}

	if err := s.Save(); err != nil {
		fail(w, http.StatusInternalServerError, "安全设置保存失败，请检查 Data/config 目录写入权限")
		return
	}
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "admin-security-updated",
		"file":   filepath.Base(securityFilePath()),
	})
	ok(w, a.securityBody())
}

func friendlySMTPError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(msg, "535") || strings.Contains(lower, "auth") || strings.Contains(lower, "password"):
		return "QQ 邮箱授权码不正确，或对应邮箱尚未开启 SMTP 服务"
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline exceeded"):
		return "连接 SMTP 服务器超时，请检查服务器网络"
	case strings.Contains(lower, "x509") || strings.Contains(lower, "tls") || strings.Contains(lower, "certificate"):
		return "TLS/SSL 握手失败，请检查服务器时间或网络环境"
	case strings.Contains(lower, "no such host") || strings.Contains(lower, "connection refused"):
		return "无法连接 SMTP 服务器，请检查服务器网络"
	default:
		return msg
	}
}

func (a *App) handleAdminTestEmail(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To string
	}
	_ = readJSON(r, &req)
	sec := a.Sec
	if _, ok := resolveSMTP(sec); !ok {
		fail(w, http.StatusBadRequest, "请先填写并保存 QQ 邮箱地址和 SMTP 授权码")
		return
	}
	to := normalizeEmail(req.To)
	if to == "" {
		to = normalizeEmail(sec.SmtpUser)
	}
	if len(to) > 254 || !validEmail(to) {
		fail(w, http.StatusBadRequest, "请输入正确的测试收件邮箱")
		return
	}
	if isDisposableEmail(to) {
		fail(w, http.StatusBadRequest, "不支持向临时邮箱发送测试邮件")
		return
	}
	key := clientIP(r)
	if acc := currentAdmin(r); acc != nil && acc.Username != "" {
		key = acc.Username
	}
	var retry int
	if a.ActionRL.IsOverLimit("admin-test-email", key, 5, 10*time.Minute, &retry) {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		fail(w, http.StatusTooManyRequests, fmt.Sprintf("测试邮件发送过于频繁，请 %d 秒后再试", retry))
		return
	}
	if err := sendTestSMTP(sec, to); err != nil {
		a.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "admin-test-email-fail",
			"to":     to,
			"error":  err.Error(),
		})
		fail(w, http.StatusBadGateway, "测试邮件发送失败："+friendlySMTPError(err))
		return
	}
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "admin-test-email-sent",
		"to":     to,
	})
	ok(w, map[string]any{"ok": true, "to": to})
}
