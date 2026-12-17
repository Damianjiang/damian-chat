package main

import (
	"net/http"
	"sort"
)

const favoritesMaxPerUser = 500

func registerFavoriteRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/favorites", a.handleFavoriteList)
	mux.HandleFunc("POST /api/favorites", a.handleFavoriteAdd)
	mux.HandleFunc("DELETE /api/favorites/{id}", a.handleFavoriteDelete)
}

func (a *App) handleFavoriteList(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	a.Store.Lock()
	defer a.Store.Unlock()

	var mine []*Favorite
	for _, f := range a.Store.Favorites {
		if f.UserId == me {
			mine = append(mine, f)
		}
	}
	sort.Slice(mine, func(i, j int) bool { return mine[i].CreatedAt.After(mine[j].CreatedAt.Time) })
	if len(mine) > favoritesMaxPerUser {
		mine = mine[:favoritesMaxPerUser]
	}
	list := make([]map[string]any, 0, len(mine))
	for _, f := range mine {
		list = append(list, map[string]any{
			"id":         f.Id,
			"targetType": f.TargetType,
			"targetId":   f.TargetId,
			"title":      f.Title,
			"preview":    f.Preview,
			"imageUrl":   f.ImageUrl,
			"createdAt":  f.CreatedAt,
		})
	}
	ok(w, list)
}

type addFavoriteReq struct {
	TargetType string
	TargetId   string
	Title      string
	Preview    string
	ImageUrl   string
}

func (a *App) handleFavoriteAdd(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req addFavoriteReq
	_ = readJSON(r, &req)

	if req.TargetType != "message" && req.TargetType != "moment" {
		fail(w, http.StatusBadRequest, "只能收藏消息或动态")
		return
	}

	a.Store.Lock()

	count := 0
	for _, f := range a.Store.Favorites {
		if f.UserId == me {
			count++
		}
	}
	if count >= favoritesMaxPerUser {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "收藏已达上限")
		return
	}

	for _, f := range a.Store.Favorites {
		if f.UserId == me && f.TargetType == req.TargetType && f.TargetId == req.TargetId {
			a.Store.Favorites = removeFavorite(a.Store.Favorites, f)
			a.Store.Unlock()
			a.Store.MarkDirty()
			ok(w, map[string]any{"toggled": false})
			return
		}
	}

	if req.TargetType == "message" {
		msg := a.Store.GetMessageById(req.TargetId)
		if msg == nil || !a.Store.CanAccessConversation(msg.ConversationId, me) {
			a.Store.Unlock()
			http.NotFound(w, r)
			return
		}
	} else {
		var mom *Moment
		for _, m := range a.Store.Moments {
			if m.Id == req.TargetId {
				mom = m
				break
			}
		}
		if mom == nil {
			a.Store.Unlock()
			http.NotFound(w, r)
			return
		}
		if !favMomentVisibleLocked(a.Store, mom, me) {
			a.Store.Unlock()
			http.NotFound(w, r)
			return
		}
	}

	title := ""
	if v, ok := Clean(req.Title, 120); ok {
		title = v
	}
	preview := ""
	if v, ok := Clean(req.Preview, MaxSignature); ok {
		preview = v
	}
	var imageUrl *string
	if req.ImageUrl != "" && hasPrefix(req.ImageUrl, "/api/files/") {
		u := req.ImageUrl
		imageUrl = &u
	}

	fav := &Favorite{
		UserId:     me,
		TargetType: req.TargetType,
		TargetId:   req.TargetId,
		Title:      title,
		Preview:    preview,
		ImageUrl:   imageUrl,
		CreatedAt:  Now(),
	}
	fav.Id = newID()
	a.Store.Favorites = append(a.Store.Favorites, fav)
	a.Store.Unlock()
	a.Store.MarkDirty()
	ok(w, map[string]any{"toggled": true})
}

func (a *App) handleFavoriteDelete(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	var found *Favorite
	for _, f := range a.Store.Favorites {
		if f.Id == id && f.UserId == me {
			found = f
			break
		}
	}
	if found == nil {
		a.Store.Unlock()
		http.NotFound(w, r)
		return
	}
	a.Store.Favorites = removeFavorite(a.Store.Favorites, found)
	a.Store.Unlock()
	a.Store.MarkDirty()
	w.WriteHeader(http.StatusOK)
}

func removeFavorite(list []*Favorite, f *Favorite) []*Favorite {
	out := make([]*Favorite, 0, len(list))
	for _, x := range list {
		if x != f {
			out = append(out, x)
		}
	}
	return out
}

func favMomentVisibleLocked(store *DataStore, m *Moment, me string) bool {
	if m.AuthorId == me {
		return true
	}
	if m.Scope == "private" {
		return false
	}
	if m.Scope == "friends" {
		for _, c := range store.Contacts[me] {
			if c.OtherUserId == m.AuthorId {
				return true
			}
		}
		return false
	}

	if !contactExists(store, me, m.AuthorId) {
		author, ok := store.Users[m.AuthorId]
		if !ok {
			return false
		}
		if v, has := author.Privacy["strangerMoments"]; has && !v {
			return false
		}
		var recent []*Moment
		for _, x := range store.Moments {
			if x.AuthorId == m.AuthorId && x.Scope == "all" {
				recent = append(recent, x)
			}
		}
		sort.Slice(recent, func(i, j int) bool { return recent[i].CreatedAt.After(recent[j].CreatedAt.Time) })
		window := 10
		if len(recent) > window {
			recent = recent[:window]
		}
		found := false
		for _, x := range recent {
			if x.Id == m.Id {
				found = true
				break
			}
		}
		return found
	}
	return true
}

func contactExists(store *DataStore, me, other string) bool {
	for _, c := range store.Contacts[me] {
		if c.OtherUserId == other {
			return true
		}
	}
	return false
}

func hasPrefix(s, prefix string) bool {
	return len(s) >= len(prefix) && s[:len(prefix)] == prefix
}
