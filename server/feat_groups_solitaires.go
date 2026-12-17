package main

import "net/http"

type createSolitaireReq struct {
	Title string
	Note  string
}

func (a *App) createSolitaire(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var req createSolitaireReq
	_ = readJSON(r, &req)

	title, _ := Clean(req.Title, 60)
	note, _ := Clean(req.Note, 200)
	if title == "" {
		fail(w, http.StatusBadRequest, "接龙需要一个标题")
		return
	}

	var sol *Solitaire
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	if len(g.Solitaires) >= 200 {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "本群接龙已达上限（200 条），请先删除旧接龙")
		return
	}
	sol = &Solitaire{
		Id:        newGUID(),
		Title:     title,
		Note:      note,
		CreatedBy: me,
		CreatedAt: Now(),
	}
	g.Solitaires = append(g.Solitaires, *sol)
	sc := cloneSolitaire(sol)
	a.Store.MarkDirty()
	a.Store.Unlock()

	ok(w, sc)
}

func (a *App) listSolitaires(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	ok(w, g.Solitaires)
}

type solitaireJoinReq struct {
	Note string
}

func cloneSolitaire(s *Solitaire) Solitaire {
	out := *s
	if len(s.Entries) > 0 {
		out.Entries = append([]SolitaireEntry(nil), s.Entries...)
	} else {
		out.Entries = nil
	}
	return out
}

func (a *App) joinSolitaire(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	solitaireId := r.PathValue("solitaireId")
	var req solitaireJoinReq
	_ = readJSON(r, &req)

	var sol *Solitaire
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	for i := range g.Solitaires {
		if g.Solitaires[i].Id == solitaireId {
			sol = &g.Solitaires[i]
			break
		}
	}
	if sol == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "接龙不存在")
		return
	}
	if sol.Closed {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "接龙已截止")
		return
	}
	note, _ := Clean(req.Note, 80)
	nick := a.groupNicknameOfLocked(me)
	for i := range sol.Entries {
		if sol.Entries[i].UserId == me {
			sol.Entries[i].Note = note
			sol.Entries[i].Nickname = nick
			sol.Entries[i].At = Now()
			sc := cloneSolitaire(sol)
			a.Store.MarkDirty()
			a.Store.Unlock()
			a.Hub.BroadcastSolitaire(id, sc)
			ok(w, sc)
			return
		}
	}
	if len(sol.Entries) >= 1000 {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "接龙人数已达上限（1000 人）")
		return
	}
	sol.Entries = append(sol.Entries, SolitaireEntry{
		UserId:   me,
		Nickname: nick,
		Note:     note,
		At:       Now(),
	})
	sc := cloneSolitaire(sol)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Hub.BroadcastSolitaire(id, sc)
	ok(w, sc)
}

func (a *App) leaveSolitaire(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	solitaireId := r.PathValue("solitaireId")

	var sol *Solitaire
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	for i := range g.Solitaires {
		if g.Solitaires[i].Id == solitaireId {
			sol = &g.Solitaires[i]
			break
		}
	}
	if sol == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "接龙不存在")
		return
	}
	if sol.Closed {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "接龙已截止")
		return
	}
	out := sol.Entries[:0]
	for _, e := range sol.Entries {
		if e.UserId != me {
			out = append(out, e)
		}
	}
	sol.Entries = out
	sc := cloneSolitaire(sol)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Hub.BroadcastSolitaire(id, sc)
	ok(w, sc)
}

func (a *App) closeSolitaire(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	solitaireId := r.PathValue("solitaireId")

	var sol *Solitaire
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found || !groupHasMember(g, me) {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在或你不是群成员")
		return
	}
	for i := range g.Solitaires {
		if g.Solitaires[i].Id == solitaireId {
			sol = &g.Solitaires[i]
			break
		}
	}
	if sol == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "接龙不存在")
		return
	}
	member := findMember(g, me)
	canClose := sol.CreatedBy == me || g.OwnerId == me || (member != nil && member.Role == "admin")
	if !canClose {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	sol.Closed = true
	sc := cloneSolitaire(sol)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Hub.BroadcastSolitaire(id, sc)
	ok(w, sc)
}
