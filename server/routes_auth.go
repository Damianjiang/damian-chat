package main

import "net/http"

func registerAuthRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/auth/login-theme", a.handleLoginTheme)
	mux.HandleFunc("GET /api/auth/login-bg/{name}", a.handleLoginBg)
	mux.HandleFunc("GET /api/auth/captcha", a.handleCaptcha)
	mux.HandleFunc("GET /api/auth/policy", a.handlePolicy)
	mux.HandleFunc("POST /api/env-check", a.handleEnvCheck)
	mux.HandleFunc("POST /api/auth/email-code", a.handleEmailCode)
	mux.HandleFunc("GET /api/auth/email-code/status", a.handleEmailCodeStatus)
	mux.HandleFunc("POST /api/auth/login", a.handleLogin)
	mux.HandleFunc("POST /api/auth/login-email", a.handleLoginEmail)
	mux.HandleFunc("POST /api/auth/register", a.handleRegister)
	mux.HandleFunc("POST /api/auth/refresh", a.handleRefresh)
	mux.HandleFunc("POST /api/auth/logout", a.handleLogout)
}
