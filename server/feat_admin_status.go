package main

import (
	"net/http"
)

func (a *App) handleAdminOnline(w http.ResponseWriter, r *http.Request) {
	online := a.Store.OnlineUsers()
	a.Store.Lock()
	rows := make([]map[string]any, 0, len(online))
	for _, u := range online {
		nick := u.UserId
		if x, ok := a.Store.Users[u.UserId]; ok && x.Nickname != "" {
			nick = x.Nickname
		}
		rows = append(rows, map[string]any{
			"userId":     u.UserId,
			"nickname":   nick,
			"lastActive": u.LastActive,
		})
	}
	a.Store.Unlock()

	ok(w, map[string]any{"count": len(rows), "users": rows})
}

func (a *App) handleAdminLogs(w http.ResponseWriter, r *http.Request) {
	typ := r.URL.Query().Get("type")
	if typ == "" {
		typ = "requests"
	}
	if typ != "requests" && typ != "auth" && typ != "reports" && typ != "firewall" {
		fail(w, http.StatusBadRequest, "type 只能是 requests / auth / reports / firewall")
		return
	}
	lines := queryInt(r, "lines", 100)
	ok(w, map[string]any{"lines": a.Log.Tail(typ, clampInt(lines, 1, 1000))})
}

func (a *App) handleAdminHealth(w http.ResponseWriter, r *http.Request) {
	ok(w, map[string]any{
		"ok":   true,
		"time": Now(),
	})
}
