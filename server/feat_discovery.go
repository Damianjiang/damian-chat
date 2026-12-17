package main

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

func registerDiscoveryRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/discovery/entries", a.handleDiscoveryEntries)
	mux.HandleFunc("POST /api/reports", a.handleReport)
	mux.HandleFunc("POST /api/feedback", a.handleSubmitFeedback)
}

func (a *App) handleDiscoveryEntries(w http.ResponseWriter, r *http.Request) {
	ok(w, []map[string]any{
		{
			"id":          "moments",
			"name":        "朋友圈",
			"icon":        "mdi-camera-account",
			"route":       "/moments",
			"placeholder": false,
			"optional":    false,
		},
		{
			"id":          "qrcode",
			"name":        "扫一扫",
			"icon":        "mdi-qrcode-scan",
			"route":       "",
			"placeholder": false,
			"optional":    false,
		},
	})
}

type reportRequest struct {
	TargetType string
	TargetId   string
	Reason     string
}

func (a *App) handleReport(w http.ResponseWriter, r *http.Request) {
	var req reportRequest
	_ = readJSON(r, &req)

	if strings.TrimSpace(req.Reason) == "" {
		fail(w, http.StatusBadRequest, "请填写举报原因")
		return
	}
	targetType := StripHtml(req.TargetType)
	targetId := StripHtml(req.TargetId)
	reason := StripHtml(req.Reason)
	if len([]rune(targetType)) > 64 {
		fail(w, http.StatusBadRequest, "举报类型过长")
		return
	}
	if len([]rune(targetId)) > 64 {
		fail(w, http.StatusBadRequest, "举报目标无效")
		return
	}
	if len([]rune(reason)) > 500 {
		fail(w, http.StatusBadRequest, "举报原因过长")
		return
	}

	me := currentUserID(r)
	var retry int
	if a.ActionRL.IsOverLimit("report", me, 5, time.Hour, &retry) {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      "举报过于频繁，" + strconv.Itoa(retry) + " 秒后再试",
			"retryAfter": retry,
		})
		return
	}

	a.Log.Write("reports", map[string]any{
		"ts":         Now(),
		"user":       me,
		"targetType": targetType,
		"targetId":   targetId,
		"reason":     reason,
	})
	ok(w, map[string]any{"ok": true})
}

type feedbackRequest struct {
	Body   string
	Client string
}

func (a *App) handleSubmitFeedback(w http.ResponseWriter, r *http.Request) {
	var req feedbackRequest
	_ = readJSON(r, &req)

	if len([]rune(req.Body)) > feedbackMaxBody {
		fail(w, http.StatusBadRequest, "反馈内容过长")
		return
	}
	if len([]rune(req.Client)) > feedbackMaxClient {
		fail(w, http.StatusBadRequest, "客户端快照过长")
		return
	}

	user := currentUserID(r)
	var retry int
	if a.ActionRL.IsOverLimit("feedback", user, 10, time.Hour, &retry) {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      "反馈提交过于频繁，" + strconv.Itoa(retry) + " 秒后再试",
			"retryAfter": retry,
		})
		return
	}

	var nickname string
	a.Store.Lock()
	if u, ok := a.Store.Users[user]; ok {
		nickname = u.Nickname
	}
	a.Store.Unlock()

	client := StripHtml(req.Client)
	if err := a.Feedback.Add(user, nickname, req.Body, client); err != "" {
		fail(w, http.StatusBadRequest, err)
		return
	}

	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "feedback-submitted",
		"user":   user,
		"len":    len([]rune(strings.TrimSpace(req.Body))),
	})
	ok(w, map[string]any{"ok": true})
}
