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
	ChallengeMode          *string `json:"challengeMode"`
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
	SiteName               *string
	EmailIPDailyLimit      *int

	EnableRegistration  *bool
	EnableMoments       *bool
	EnableFileTransfer  *bool
	EnableVoice         *bool
	EnableGroups        *bool
	EnableFriendAdd     *bool
	EnableFavorites     *bool
	EnableProfileEdit   *bool
	MaxDevicesPerUser   *int
	AutoCleanupEnabled  *bool
	EnvCheckEnabled     *bool
	EnvCheckStrict      *bool
	MessageRetentionDays *int
	MaxMessagesPerConversation *int

	CFApiToken        *string `json:"cfApiToken"`
	ClearCFApiToken   *bool   `json:"clearCfApiToken"`
	CFZoneID          *string `json:"cfZoneId"`
	StatusPublic      *bool   `json:"statusPublic"`
	StatusShowCPU     *bool   `json:"statusShowCPU"`
	StatusShowMemory  *bool   `json:"statusShowMemory"`
	StatusShowStorage *bool   `json:"statusShowStorage"`
	StatusShowNetwork *bool   `json:"statusShowNetwork"`
	StatusShowRuntime *bool   `json:"statusShowRuntime"`
	StatusShowCF      *bool   `json:"statusShowCF"`
}

func (a *App) securityBody() map[string]any {
	s := a.Sec
	return map[string]any{
		"hasRegisterKey":         s.RegisterKey != "",
		"challengeMode":          s.ChallengeMode,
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
		"siteName":               s.SiteName,
		"emailIpDailyLimit":      s.EmailIPDailyLimit,
		"enableRegistration":     s.EnableRegistration,
		"enableMoments":          s.EnableMoments,
		"enableFileTransfer":     s.EnableFileTransfer,
		"enableVoice":            s.EnableVoice,
		"enableGroups":           s.EnableGroups,
		"enableFriendAdd":        s.EnableFriendAdd,
		"enableFavorites":        s.EnableFavorites,
		"enableProfileEdit":      s.EnableProfileEdit,
		"maxDevicesPerUser":      s.MaxDevicesPerUser,
		"autoCleanupEnabled":     s.AutoCleanupEnabled,
		"envCheckEnabled":        s.EnvCheckEnabled,
		"envCheckStrict":         s.EnvCheckStrict,
		"messageRetentionDays":   s.MessageRetentionDays,
		"maxMessagesPerConversation": s.MaxMessagesPerConversation,
		"hasCfToken":             s.CFApiToken != "",
		"cfZoneId":               s.CFZoneID,
		"cfConfigured":           s.CFConfigured(),
		"statusPublic":           s.StatusPublic,
		"statusShowCPU":          s.StatusShowCPU,
		"statusShowMemory":       s.StatusShowMemory,
		"statusShowStorage":      s.StatusShowStorage,
		"statusShowNetwork":      s.StatusShowNetwork,
		"statusShowRuntime":      s.StatusShowRuntime,
		"statusShowCF":           s.StatusShowCF,
		"file":                   filepath.Base(securityFilePath()),
		"smtpProviders":          smtpProvidersPayload(),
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

	// 先在副本上修改、校验并写入磁盘，成功后再替换内存设置；
	// 任何一步失败都不会留下“仅内存生效、重启就丢”的半保存状态。
	next := a.Sec.editCopy()

	if req.RegisterKey != nil {
		key := strings.TrimSpace(*req.RegisterKey)
		if len(key) > 0 && len(key) < 8 {
			fail(w, http.StatusBadRequest, "注册密码至少 8 位（留空 = 关闭注册）")
			return
		}
		if len(key) > 0 {
			next.RegisterKey = key
		} else if req.ClearRegisterKey != nil && *req.ClearRegisterKey {
			next.RegisterKey = ""
		}
	} else if req.ClearRegisterKey != nil && *req.ClearRegisterKey {
		next.RegisterKey = ""
	}
	if req.ChallengeMode != nil {
		mode := strings.TrimSpace(*req.ChallengeMode)
		if !isValidChallengeMode(mode) {
			fail(w, http.StatusBadRequest, "人机验证方式不正确")
			return
		}
		next.ChallengeMode = mode
	}
	if req.ChallengeMode == nil && (req.EnableCaptcha != nil || req.EnableSlider != nil) {
		wantCaptcha := next.EnableCaptcha
		wantSlider := next.EnableSlider
		if req.EnableCaptcha != nil {
			wantCaptcha = *req.EnableCaptcha
		}
		if req.EnableSlider != nil {
			wantSlider = *req.EnableSlider
		}
		switch {
		case wantCaptcha && wantSlider:
			next.ChallengeMode = ChallengeModeBoth
		case wantSlider:
			next.ChallengeMode = ChallengeModeSlider
		case wantCaptcha:
			next.ChallengeMode = ChallengeModeCaptcha
		default:
			next.ChallengeMode = ChallengeModeOff
		}
	}
	if req.MaxLoginAttempts != nil {
		next.MaxLoginAttempts = *req.MaxLoginAttempts
	}
	if req.LockoutMinutes != nil {
		next.LockoutMinutes = *req.LockoutMinutes
	}
	if req.AuthPerMinute != nil {
		next.AuthPerMinute = *req.AuthPerMinute
	}
	if req.ApiPerMinute != nil {
		next.ApiPerMinute = *req.ApiPerMinute
	}
	if req.FwRequestsPerMinute != nil {
		next.FwRequestsPerMinute = *req.FwRequestsPerMinute
	}
	if req.FwMaxConcurrent != nil {
		next.FwMaxConcurrent = *req.FwMaxConcurrent
	}
	if req.FwBytesPerMinute != nil {
		next.FwBytesPerMinute = *req.FwBytesPerMinute
	}
	if req.FwBanThreshold != nil {
		next.FwBanThreshold = *req.FwBanThreshold
	}
	if req.FwBanMinutes != nil {
		next.FwBanMinutes = *req.FwBanMinutes
	}
	if req.FloodMessagesPerMinute != nil {
		next.FloodMessagesPerMinute = *req.FloodMessagesPerMinute
	}
	if req.RegisterMode != nil && (*req.RegisterMode == "direct" || *req.RegisterMode == "email") {
		next.RegisterMode = *req.RegisterMode
	}
	if req.BlockTempEmail != nil {
		next.BlockTempEmail = *req.BlockTempEmail
	}
	if req.WxIdChangeCooldownDays != nil {
		next.WxIdChangeCooldownDays = *req.WxIdChangeCooldownDays
	}
	if req.SmtpHost != nil {
		next.SmtpHost = strings.TrimSpace(*req.SmtpHost)
	}
	if req.SmtpPort != nil && *req.SmtpPort >= 1 && *req.SmtpPort <= 65535 {
		next.SmtpPort = *req.SmtpPort
	}
	if req.SmtpPass != nil && len(*req.SmtpPass) > 256 {
		fail(w, http.StatusBadRequest, "SMTP 授权码过长")
		return
	}
	if req.ClearPass != nil && *req.ClearPass {
		next.SmtpPass = ""
	} else if req.SmtpPass != nil {
		if pass := strings.TrimSpace(*req.SmtpPass); pass != "" {
			next.SmtpPass = pass
		}
	}
	if req.SmtpFrom != nil {
		next.SmtpFrom = strings.TrimSpace(*req.SmtpFrom)
	}
	if req.SmtpSsl != nil {
		next.SmtpSsl = *req.SmtpSsl
	}
	if req.SiteName != nil {
		next.SiteName = *req.SiteName
	}
	if req.EmailIPDailyLimit != nil {
		next.EmailIPDailyLimit = *req.EmailIPDailyLimit
	}
	if req.SmtpUser != nil {
		next.SmtpUser = strings.TrimSpace(*req.SmtpUser)
		if next.SmtpUser != "" {
			if len(next.SmtpUser) > 254 || !validEmail(next.SmtpUser) {
				fail(w, http.StatusBadRequest, "请输入正确的邮箱地址")
				return
			}
			if strings.TrimSpace(next.SmtpHost) == "" && smtpProviderFor(next.SmtpUser) == nil {
				fail(w, http.StatusBadRequest, "未识别该邮箱服务商，请选择服务商或填写 SMTP 服务器地址")
				return
			}
		} else {
			next.SmtpHost = ""
			next.SmtpFrom = ""
		}
	}
	// 端口与加密方式按常规约定对齐，避免管理端选错导致发信失败。
	if next.SmtpPort == 465 {
		next.SmtpSsl = true
	} else if next.SmtpPort == 587 {
		next.SmtpSsl = false
	}
	// 主流服务商要求 From 与登录账号一致时，保存值也统一，保证后台回显与实际发信一致。
	if p := smtpProviderByHost(next.SmtpHost); p != nil && p.ForceFrom {
		next.SmtpFrom = next.SmtpUser
	} else if p2 := smtpProviderFor(next.SmtpUser); p2 != nil && p2.ForceFrom && strings.TrimSpace(next.SmtpHost) == "" {
		next.SmtpFrom = next.SmtpUser
	}
	for _, v := range []string{next.SmtpHost, next.SmtpUser, next.SmtpPass, next.SmtpFrom} {
		if strings.ContainsAny(v, "\r\n") {
			fail(w, http.StatusBadRequest, "邮件配置包含非法字符")
			return
		}
	}
	if strings.TrimSpace(next.SmtpHost) != "" && !validSMTPHost(strings.TrimSpace(next.SmtpHost)) {
		fail(w, http.StatusBadRequest, "SMTP 服务器地址格式不正确")
		return
	}
	if strings.TrimSpace(next.SmtpFrom) != "" && !validMailHeaderAddress(next.SmtpFrom) {
		fail(w, http.StatusBadRequest, "发件人地址格式不正确")
		return
	}

	// Cloudflare 接入：token 只保存，不回显；Zone ID 必须为 32 位十六进制
	cfChanged := false
	if req.CFApiToken != nil {
		token := strings.TrimSpace(*req.CFApiToken)
		if len(token) > 512 || strings.ContainsAny(token, "\r\n\t ") {
			fail(w, http.StatusBadRequest, "Cloudflare API Token 格式不正确")
			return
		}
		if token != "" && token != next.CFApiToken {
			next.CFApiToken = token
			cfChanged = true
		}
	}
	if req.ClearCFApiToken != nil && *req.ClearCFApiToken {
		if next.CFApiToken != "" {
			cfChanged = true
		}
		next.CFApiToken = ""
	}
	if req.CFZoneID != nil {
		zone := strings.TrimSpace(*req.CFZoneID)
		if zone != "" && !isCFZoneID(zone) {
			fail(w, http.StatusBadRequest, "Cloudflare Zone ID 应为 32 位十六进制字符")
			return
		}
		if zone != next.CFZoneID {
			next.CFZoneID = zone
			cfChanged = true
		}
	}
	for _, item := range []struct {
		val *bool
		dst *bool
	}{
		{req.EnableRegistration, &next.EnableRegistration},
		{req.EnableMoments, &next.EnableMoments},
		{req.EnableFileTransfer, &next.EnableFileTransfer},
		{req.EnableVoice, &next.EnableVoice},
		{req.EnableGroups, &next.EnableGroups},
		{req.EnableFriendAdd, &next.EnableFriendAdd},
		{req.EnableFavorites, &next.EnableFavorites},
		{req.EnableProfileEdit, &next.EnableProfileEdit},
	} {
		if item.val != nil {
			*item.dst = *item.val
		}
	}
	if a.Sec.Features() != next.Features() {
		a.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "admin-features-updated",
			"flags":  next.Features(),
		})
	}

	wasCFConfigured := a.Sec.CFConfigured()
	if req.EnvCheckEnabled != nil {
		next.EnvCheckEnabled = *req.EnvCheckEnabled
	}
	if req.EnvCheckStrict != nil {
		next.EnvCheckStrict = *req.EnvCheckStrict
	}
	if req.AutoCleanupEnabled != nil {
		next.AutoCleanupEnabled = *req.AutoCleanupEnabled
	}
	if req.MessageRetentionDays != nil {
		next.MessageRetentionDays = *req.MessageRetentionDays
	}
	if req.MaxMessagesPerConversation != nil {
		next.MaxMessagesPerConversation = *req.MaxMessagesPerConversation
	}
	if req.MaxDevicesPerUser != nil {
		next.MaxDevicesPerUser = *req.MaxDevicesPerUser
	}
	if req.StatusPublic != nil {
		next.StatusPublic = *req.StatusPublic
	}
	if req.StatusShowCPU != nil {
		next.StatusShowCPU = *req.StatusShowCPU
	}
	if req.StatusShowMemory != nil {
		next.StatusShowMemory = *req.StatusShowMemory
	}
	if req.StatusShowStorage != nil {
		next.StatusShowStorage = *req.StatusShowStorage
	}
	if req.StatusShowNetwork != nil {
		next.StatusShowNetwork = *req.StatusShowNetwork
	}
	if req.StatusShowRuntime != nil {
		next.StatusShowRuntime = *req.StatusShowRuntime
	}
	if req.StatusShowCF != nil {
		next.StatusShowCF = *req.StatusShowCF
	}
	// 首次配置好 Cloudflare（token + zone）后自动开启用户端 CF 展示；清空配置自动关闭
	if next.CFConfigured() && !wasCFConfigured {
		next.StatusShowCF = true
	}
	if !next.CFConfigured() && req.StatusShowCF == nil {
		next.StatusShowCF = false
	}

	// 与启动加载共用同一套默认值和上下界，保证写入磁盘的值在重启后原样生效。
	next.normalizeInPlace()

	if err := next.Save(); err != nil {
		fail(w, http.StatusInternalServerError, "安全设置保存失败，请检查 Data/config 目录写入权限")
		return
	}
	a.Sec.ApplyFrom(next)
	a.Store.Lock()
	a.Store.MaxLoginSessions = next.MaxDevicesPerUser
	a.Store.Unlock()
	if cfChanged {
		a.invalidateCloudflareCache()
	}
	a.Log.Write("auth", map[string]any{
		"ts":         Now(),
		"result":     "admin-security-updated",
		"cfChanged":  cfChanged,
		"cfConfiged": next.CFConfigured(),
		"file":       filepath.Base(securityFilePath()),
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
		return "SMTP 授权码不正确，或对应邮箱尚未开启 SMTP 服务"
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
		fail(w, http.StatusBadRequest, "请先填写并保存邮箱地址和 SMTP 授权码")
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
