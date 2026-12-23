package main

import (
	"crypto/rand"
	"net/http"
	"strconv"
	"strings"
)

func registerAdminRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/admin/auth/bootstrap", a.handleAdminAuthBootstrap)
	mux.HandleFunc("POST /api/admin/auth/captcha", a.handleAdminAuthCaptcha)
	mux.HandleFunc("POST /api/admin/auth/login", a.handleAdminAuthLogin)
	mux.HandleFunc("GET /api/admin/auth/me", a.adminPerm("", a.handleAdminAuthMe))
	mux.HandleFunc("POST /api/admin/auth/logout", a.adminPerm("", a.handleAdminAuthLogout))
	mux.HandleFunc("PUT /api/admin/auth/password", a.adminPerm("", a.handleAdminAuthPassword))

	mux.HandleFunc("GET /api/admin/overview", a.adminPerm("overview", a.handleAdminOverview))
	mux.HandleFunc("POST /api/admin/cf/refresh", a.adminPerm("overview", a.handleAdminCFRefresh))
	mux.HandleFunc("GET /api/admin/online", a.adminPerm("overview", a.handleAdminOnline))
	mux.HandleFunc("GET /api/admin/health", a.adminPerm("overview", a.handleAdminHealth))

	mux.HandleFunc("GET /api/admin/logs", a.adminPerm("logs", a.handleAdminLogs))
	mux.HandleFunc("POST /api/admin/logs/verify", a.adminPerm("logs", a.handleAdminLogsVerify))
	mux.HandleFunc("GET /api/admin/maintenance", a.adminPerm("maintenance", a.handleAdminMaintenance))
	mux.HandleFunc("POST /api/admin/maintenance/cleanup", a.adminPerm("maintenance", a.handleAdminMaintenanceCleanup))

	mux.HandleFunc("GET /api/admin/security", a.adminPerm("security", a.handleAdminSecurityGet))
	mux.HandleFunc("PUT /api/admin/security", a.adminPerm("security", a.handleAdminSecurityPut))
	mux.HandleFunc("POST /api/admin/security/test-email", a.adminPerm("security", a.handleAdminTestEmail))

	mux.HandleFunc("GET /api/admin/limits", a.adminPerm("limits", a.handleAdminLimitsGet))
	mux.HandleFunc("PUT /api/admin/limits", a.adminPerm("limits", a.handleAdminLimitsPut))
	mux.HandleFunc("POST /api/admin/files/cleanup", a.adminPerm("limits", a.handleAdminFilesCleanup))
	mux.HandleFunc("POST /api/admin/data/cleanup", a.adminPerm("limits", a.handleAdminDataCleanup))

	mux.HandleFunc("GET /api/admin/slider/backgrounds", a.adminPerm("assets", a.handleAdminSliderBgList))
	mux.HandleFunc("GET /api/admin/slider/backgrounds/{name}/preview", a.adminPerm("assets", a.handleAdminSliderBgPreview))
	mux.HandleFunc("POST /api/admin/slider/backgrounds", a.adminPerm("assets", a.handleAdminSliderBgUpload))
	mux.HandleFunc("DELETE /api/admin/slider/backgrounds/{name}", a.adminPerm("assets", a.handleAdminSliderBgDelete))

	mux.HandleFunc("GET /api/admin/login-background", a.adminPerm("assets", a.handleAdminLoginBgGet))
	mux.HandleFunc("PUT /api/admin/login-background", a.adminPerm("assets", a.handleAdminLoginBgPut))
	mux.HandleFunc("GET /api/admin/login-background/images", a.adminPerm("assets", a.handleAdminLoginBgImages))
	mux.HandleFunc("POST /api/admin/login-background/images", a.adminPerm("assets", a.handleAdminLoginBgImageUpload))
	mux.HandleFunc("DELETE /api/admin/login-background/images/{name}", a.adminPerm("assets", a.handleAdminLoginBgImageDelete))

	mux.HandleFunc("GET /api/admin/feedback", a.adminPerm("feedback", a.handleAdminFeedbackList))
	mux.HandleFunc("DELETE /api/admin/feedback/{id}", a.adminPerm("feedback", a.handleAdminFeedbackDelete))

	mux.HandleFunc("GET /api/admin/honeypot", a.adminPerm("honeypot", a.handleAdminHoneypotGet))
	mux.HandleFunc("PUT /api/admin/honeypot", a.adminPerm("honeypot", a.handleAdminHoneypotPut))

	mux.HandleFunc("GET /api/admin/welcome-notice", a.adminPerm("notices", a.handleAdminWelcomeNoticeGet))
	mux.HandleFunc("PUT /api/admin/welcome-notice", a.adminPerm("notices", a.handleAdminWelcomeNoticeSave))
	mux.HandleFunc("GET /api/admin/notices", a.adminPerm("notices", a.handleAdminNoticesList))
	mux.HandleFunc("POST /api/admin/notices", a.adminPerm("notices", a.handleAdminNoticeCreate))
	mux.HandleFunc("PUT /api/admin/notices/{id}", a.adminPerm("notices", a.handleAdminNoticeUpdate))
	mux.HandleFunc("POST /api/admin/notices/{id}/recall", a.adminPerm("notices", a.handleAdminNoticeRecall))
	mux.HandleFunc("DELETE /api/admin/notices/{id}", a.adminPerm("notices", a.handleAdminNoticeDelete))

	mux.HandleFunc("POST /api/admin/users", a.adminPerm("users", a.handleAdminCreateUser))
	mux.HandleFunc("GET /api/admin/users", a.adminPerm("users", a.handleAdminUsers))
	mux.HandleFunc("GET /api/admin/users/{id}", a.adminPerm("users", a.handleAdminUserDetail))
	mux.HandleFunc("PUT /api/admin/users/{id}/password", a.adminPerm("users", a.handleAdminResetPassword))
	mux.HandleFunc("PUT /api/admin/users/{id}/banned", a.adminPerm("users", a.handleAdminSetBanned))
	mux.HandleFunc("DELETE /api/admin/users/{id}", a.adminPerm("users", a.handleAdminDeleteUser))

	mux.HandleFunc("GET /api/admin/accounts", a.adminPerm("admins", a.handleAdminAccountsList))
	mux.HandleFunc("POST /api/admin/accounts", a.adminPerm("admins", a.handleAdminAccountsCreate))
	mux.HandleFunc("PUT /api/admin/accounts/{id}", a.adminPerm("admins", a.handleAdminAccountsUpdate))
	mux.HandleFunc("PUT /api/admin/accounts/{id}/password", a.adminPerm("admins", a.handleAdminAccountsResetPassword))
	mux.HandleFunc("DELETE /api/admin/accounts/{id}", a.adminPerm("admins", a.handleAdminAccountsDelete))
}

func queryInt(r *http.Request, name string, def int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return def
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return def
	}
	return n
}

func mbToBytes(v *int64) *int64 {
	if v == nil {
		return nil
	}
	b := *v * 1024 * 1024
	return &b
}

func randomPassword() string {
	const letters = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"
	const digits = "23456789"
	const alphabet = letters + digits
	pick := func(alpha string) byte {
		buf := make([]byte, 1)
		_, _ = rand.Read(buf)
		return alpha[int(buf[0])%len(alpha)]
	}
	chars := make([]byte, 0, 10)
	chars = append(chars, pick(letters), pick(digits))
	for i := 2; i < 10; i++ {
		chars = append(chars, pick(alphabet))
	}
	for i := len(chars) - 1; i > 0; i-- {
		buf := make([]byte, 1)
		_, _ = rand.Read(buf)
		j := int(buf[0]) % (i + 1)
		chars[i], chars[j] = chars[j], chars[i]
	}
	return string(chars)
}
