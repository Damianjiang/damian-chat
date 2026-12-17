package main

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

func registerMomentRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/moments", a.handleMomentsTimeline)
	mux.HandleFunc("GET /api/moments/{id}", a.handleMomentDetail)
	mux.HandleFunc("POST /api/moments", a.handleMomentCreate)
	mux.HandleFunc("POST /api/moments/{id}/like", a.handleMomentLike)
	mux.HandleFunc("DELETE /api/moments/{id}/like", a.handleMomentUnlike)
	mux.HandleFunc("POST /api/moments/{id}/comments", a.handleMomentComment)
	mux.HandleFunc("DELETE /api/moments/{id}", a.handleMomentRemove)
}

func (a *App) handleMomentsTimeline(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}

	q := r.URL.Query()
	before := q.Get("before")
	count := 10
	if s := q.Get("count"); s != "" {
		if n, err := strconv.Atoi(s); err == nil {
			count = n
		}
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	byAuthor := map[string][]*Moment{}
	for _, m := range a.Store.Moments {
		if m.Scope == "private" && m.AuthorId != me {
			continue
		}
		byAuthor[m.AuthorId] = append(byAuthor[m.AuthorId], m)
	}

	var visible []*Moment
	for authorId, list := range byAuthor {
		if authorId == me {
			visible = append(visible, list...)
			continue
		}
		if a.momentIsFriend(me, authorId) {
			for _, m := range list {
				if m.Scope != "private" {
					visible = append(visible, m)
				}
			}
			continue
		}
		author, ok := a.Store.Users[authorId]
		if !ok {
			continue
		}
		if v, exists := author.Privacy["strangerMoments"]; exists && !v {
			continue
		}
		var all []*Moment
		for _, m := range list {
			if m.Scope == "all" {
				all = append(all, m)
			}
		}
		sortMomentsByCreatedAtDesc(all)
		if len(all) > momentStrangerWindow {
			all = all[:momentStrangerWindow]
		}
		visible = append(visible, all...)
	}

	sortMomentsByCreatedAtDesc(visible)

	if before != "" {
		var b *Moment
		for _, m := range a.Store.Moments {
			if m.Id == before {
				b = m
				break
			}
		}
		if b != nil {
			filtered := visible[:0]
			for _, m := range visible {
				if m.CreatedAt.Time.Before(b.CreatedAt.Time) {
					filtered = append(filtered, m)
				}
			}
			visible = filtered
		}
	}

	take := count
	if take < 1 {
		take = 1
	}
	if take > 50 {
		take = 50
	}
	var page []*Moment
	if len(visible) > take {
		page = visible[:take]
	} else {
		page = visible
	}

	items := make([]any, 0, len(page))
	for _, m := range page {
		items = append(items, a.momentDto(m))
	}
	var nextBefore any
	if len(page) == take {
		nextBefore = page[len(page)-1].Id
	}
	ok(w, map[string]any{"items": items, "nextBefore": nextBefore})
}

func (a *App) handleMomentDetail(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	m := a.findMomentLocked(id)
	if m == nil || !a.momentIsVisible(m, me) {
		writeJSON(w, http.StatusNotFound, nil)
		return
	}
	ok(w, a.momentDto(m))
}

type createMomentReq struct {
	Text   string
	Images []string
	Scope  string
}

func (a *App) handleMomentCreate(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}

	var retry int
	if a.ActionRL.IsOverLimit("moment-create", me, 20, time.Hour, &retry) {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      fmt.Sprintf("发布过于频繁，%d 秒后再试", retry),
			"retryAfter": retry,
		})
		return
	}

	var req createMomentReq
	_ = readJSON(r, &req)

	if len([]rune(req.Text)) > MaxMomentText {
		fail(w, http.StatusBadRequest, "动态正文过长")
		return
	}
	images := req.Images
	if images == nil {
		images = []string{}
	}
	if len(images) > MaxImagesPerMoment {
		fail(w, http.StatusBadRequest, fmt.Sprintf("最多 %d 张图片", MaxImagesPerMoment))
		return
	}
	for _, img := range images {
		if !IsFileId(img) {
			fail(w, http.StatusBadRequest, "图片无效，请重新上传")
			return
		}
	}
	scope := req.Scope
	if scope != "all" && scope != "friends" && scope != "private" {
		scope = "all"
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	for _, imgId := range images {
		fm, ok := a.Store.Files[imgId]
		if !ok || fm.UploaderId != me || fm.Kind != "image" {
			fail(w, http.StatusBadRequest, "图片无效，请重新上传")
			return
		}
	}
	authored := 0
	for _, x := range a.Store.Moments {
		if x.AuthorId == me {
			authored++
		}
	}
	if authored >= 500 {
		fail(w, http.StatusBadRequest, "你的动态已达上限（500 条），请先删除部分旧动态")
		return
	}

	text, _ := Clean(req.Text, MaxMomentText)
	created := &Moment{
		Id:        newID(),
		AuthorId:  me,
		Text:      text,
		Images:    images,
		Scope:     scope,
		CreatedAt: Now(),
	}
	a.Store.Moments = append(a.Store.Moments, created)
	a.Store.MarkDirty()
	ok(w, a.momentDto(created))
}

func (a *App) handleMomentLike(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	m := a.findMomentLocked(id)
	if m == nil || !a.momentIsVisible(m, me) {
		writeJSON(w, http.StatusNotFound, nil)
		return
	}
	already := false
	for _, l := range m.Likes {
		if l == me {
			already = true
			break
		}
	}
	if !already {
		m.Likes = append(m.Likes, me)
	}
	a.Store.MarkDirty()
	ok(w, map[string]any{"likes": len(m.Likes)})
}

func (a *App) handleMomentUnlike(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	m := a.findMomentLocked(id)
	if m == nil || !a.momentIsVisible(m, me) {
		writeJSON(w, http.StatusNotFound, nil)
		return
	}
	kept := m.Likes[:0]
	for _, l := range m.Likes {
		if l != me {
			kept = append(kept, l)
		}
	}
	m.Likes = kept
	a.Store.MarkDirty()
	ok(w, map[string]any{"likes": len(m.Likes)})
}

type addCommentReq struct {
	Text string
}

func (a *App) handleMomentComment(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}

	var req addCommentReq
	_ = readJSON(r, &req)

	if len([]rune(req.Text)) > MaxComment {
		fail(w, http.StatusBadRequest, "评论过长")
		return
	}
	text, cleanOK := Clean(req.Text, MaxComment)
	if !cleanOK || text == "" {
		fail(w, http.StatusBadRequest, "评论内容不能为空")
		return
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	id := r.PathValue("id")
	m := a.findMomentLocked(id)
	if m == nil || !a.momentIsVisible(m, me) {
		writeJSON(w, http.StatusNotFound, nil)
		return
	}
	if len(m.Comments) >= 500 {
		fail(w, http.StatusBadRequest, "这条动态的评论已达上限（500 条）")
		return
	}
	c := MomentComment{
		Id:        newID(),
		UserId:    me,
		Text:      text,
		CreatedAt: Now(),
	}
	m.Comments = append(m.Comments, c)
	a.Store.MarkDirty()

	nickname := "未知用户"
	if u, ok := a.Store.Users[me]; ok {
		nickname = u.Nickname
	}
	ok(w, map[string]any{
		"id":        c.Id,
		"userId":    c.UserId,
		"nickname":  nickname,
		"text":      c.Text,
		"createdAt": c.CreatedAt,
	})
}

func (a *App) handleMomentRemove(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	idx := -1
	for i, x := range a.Store.Moments {
		if x.Id == id && x.AuthorId == me {
			idx = i
			break
		}
	}
	if idx < 0 {
		writeJSON(w, http.StatusNotFound, nil)
		return
	}
	a.Store.Moments = append(a.Store.Moments[:idx], a.Store.Moments[idx+1:]...)
	a.Store.MarkDirty()
	ok(w, nil)
}
