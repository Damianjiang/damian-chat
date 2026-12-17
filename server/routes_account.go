package main

import "net/http"

func registerAccountRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/users/me", a.handleUserMe)
	mux.HandleFunc("PUT /api/users/me", a.handleUpdateMe)
	mux.HandleFunc("GET /api/users/{id}", a.handleUserById)

	mux.HandleFunc("PUT /api/users/me/wxid", a.handleChangeWxId)
	mux.HandleFunc("PUT /api/users/me/wxid-prompt-ack", a.handleAckWxIdPrompt)

	mux.HandleFunc("PUT /api/users/me/email", a.handleBindEmail)

	mux.HandleFunc("GET /api/users/me/sessions", a.handleMySessions)
	mux.HandleFunc("DELETE /api/users/me/sessions/{sid}", a.handleKickSession)
	mux.HandleFunc("DELETE /api/users/me/sessions", a.handleKickAllOtherSessions)

	mux.HandleFunc("POST /api/account/password", a.handleChangePassword)
}
