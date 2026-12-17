package main

import "net/http"

func feedbackTS(t Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func (a *App) handleAdminFeedbackList(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", 200)
	all := a.Feedback.List()

	n := clampInt(limit, 1, 1000)
	if n > len(all) {
		n = len(all)
	}
	rows := make([]map[string]any, 0, n)
	for _, f := range all[:n] {
		rows = append(rows, map[string]any{
			"id":       f.Id,
			"ts":       feedbackTS(f.CreatedAt),
			"user":     f.User,
			"nickname": f.Nickname,
			"body":     f.Body,
			"client":   f.Client,
		})
	}
	ok(w, map[string]any{"count": len(rows), "items": rows})
}

func (a *App) handleAdminFeedbackDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := a.Feedback.Delete(id)
	ok(w, map[string]any{"ok": err == "", "error": err})
}
