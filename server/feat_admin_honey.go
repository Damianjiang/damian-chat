package main

import (
	"net/http"
	"strconv"
	"strings"
)

func (a *App) handleAdminHoneypotGet(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 100)
	ok(w, map[string]any{
		"enabled":  a.Honey.Enabled,
		"tarpit":   a.Honey.Tarpit,
		"events":   a.Honey.Events(limit),
		"canaries": a.Honey.Canaries(),
	})
}

func (a *App) handleAdminHoneypotPut(w http.ResponseWriter, r *http.Request) {
	if raw := strings.TrimSpace(r.URL.Query().Get("enabled")); raw != "" {
		if v, err := strconv.ParseBool(raw); err == nil {
			a.Honey.SetEnabled(v)
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("tarpit")); raw != "" {
		if v, err := strconv.ParseBool(raw); err == nil {
			a.Honey.SetTarpit(v)
		}
	}
	a.Honey.SaveConfig()

	a.Log.Write("auth", map[string]any{
		"ts":      Now(),
		"result":  "honeypot-config",
		"enabled": a.Honey.Enabled,
		"tarpit":  a.Honey.Tarpit,
	})
	ok(w, map[string]any{"ok": true, "enabled": a.Honey.Enabled, "tarpit": a.Honey.Tarpit})
}
