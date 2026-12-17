package main

import (
	"fmt"
	"net/http"
	"strconv"
	"time"
)

type addMemberReq struct {
	UserId string
	Role   string
}

func (a *App) addMember(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var req addMemberReq
	_ = readJSON(r, &req)

	var giRetry int
	if a.ActionRL.IsOverLimit("group-invite", me, 30, time.Hour, &giRetry) {
		w.Header().Set("Retry-After", strconv.Itoa(giRetry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      fmt.Sprintf("邀请过于频繁，%d 秒后再试", giRetry),
			"retryAfter": giRetry,
		})
		return
	}

	var added bool
	a.Store.Lock()
	g, ok := a.Store.Groups[id]
	if !ok {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	actor := findMember(g, me)
	if actor == nil || !isGroupManager(actor) {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	if _, ok := a.Store.Users[req.UserId]; !ok {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "用户不存在")
		return
	}
	if groupHasMember(g, req.UserId) {
		a.Store.Unlock()
		w.WriteHeader(http.StatusOK)
		return
	}
	if !a.Store.IsContact(me, req.UserId) {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "只能邀请自己的好友入群")
		return
	}
	if len(g.Members) >= a.GroupCfg.MaxMembers {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, fmt.Sprintf("群人数已达上限（%d 人）", a.GroupCfg.MaxMembers))
		return
	}
	role := "member"
	if req.Role == "admin" {
		role = "admin"
	}
	if role == "admin" {
		if actor.Role != "owner" {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		adminCount := 0
		for _, m := range g.Members {
			if m.Role == "admin" {
				adminCount++
			}
		}
		if adminCount >= a.GroupCfg.MaxAdmins {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, fmt.Sprintf("群管理员已达上限（%d 人）", a.GroupCfg.MaxAdmins))
			return
		}
	}
	g.Members = append(g.Members, GroupMember{UserId: req.UserId, Role: role})
	added = true
	a.Store.MarkDirty()
	a.Store.Unlock()

	if added {
		a.postSystemMessage(id, a.nicknameOf(me)+" 邀请了 "+a.nicknameOf(req.UserId)+" 入群")
	}
	w.WriteHeader(http.StatusOK)
}

type updateMemberReq struct {
	Role         *string
	Muted        *bool
	MutedMinutes *int
	Nickname     *string
	Title        *string
}

func (a *App) updateMember(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	target := r.PathValue("userId")
	var req updateMemberReq
	_ = readJSON(r, &req)

	if req.Nickname != nil && len([]rune(*req.Nickname)) > MaxNickname {
		fail(w, http.StatusBadRequest, "群昵称过长")
		return
	}
	if req.Title != nil && len([]rune(*req.Title)) > MaxNickname {
		fail(w, http.StatusBadRequest, "头衔过长")
		return
	}

	var changed bool
	a.Store.Lock()
	g, ok := a.Store.Groups[id]
	if !ok {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	actor := findMember(g, me)
	if actor == nil {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	m := findMember(g, target)
	if m == nil {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}

	if m.Role == "owner" && req.Role != nil {
		a.Store.Unlock()
		conflictErr(w, "群主不能被修改")
		return
	}

	if req.Role != nil {
		if actor.Role != "owner" {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		role := *req.Role
		if role != "admin" && role != "member" {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "角色只能是 admin 或 member")
			return
		}
		if role == "admin" && m.Role != "admin" {
			adminCount := 0
			for _, x := range g.Members {
				if x.Role == "admin" {
					adminCount++
				}
			}
			if adminCount >= a.GroupCfg.MaxAdmins {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, fmt.Sprintf("群管理员已达上限（%d 人）", a.GroupCfg.MaxAdmins))
				return
			}
		}
		m.Role = role
		changed = true
	}

	if req.Muted != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if m.Role == "owner" || (m.Role == "admin" && actor.Role != "owner") {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		m.Muted = *req.Muted
		changed = true
	}

	if req.MutedMinutes != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if m.Role == "owner" {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "不能禁言群主")
			return
		}
		if m.Role == "admin" && actor.Role != "owner" {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if *req.MutedMinutes > 0 {
			if *req.MutedMinutes > 60*24*30 {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, "禁言时长过长（最长 30 天）")
				return
			}
			until := Time{Time: Now().Add(time.Duration(*req.MutedMinutes) * time.Minute)}
			m.MutedUntil = &until
		} else {
			m.MutedUntil = nil
		}
		changed = true
	}

	if req.Nickname != nil {
		if target != me && !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if v, ok := Clean(*req.Nickname, MaxNickname); ok {
			m.Nickname = v
		} else {
			m.Nickname = ""
		}
		changed = true
	}

	if req.Title != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if v, ok := Clean(*req.Title, MaxNickname); ok {
			m.Title = v
		} else {
			m.Title = ""
		}
		changed = true
	}

	a.Store.MarkDirty()
	a.Store.Unlock()

	if changed && req.Role != nil {
		if *req.Role == "admin" {
			a.postSystemMessage(id, a.nicknameOf(me)+" 将 "+a.nicknameOf(target)+" 设为群管理员")
		} else {
			a.postSystemMessage(id, a.nicknameOf(me)+" 取消了 "+a.nicknameOf(target)+" 的管理员")
		}
	}
	w.WriteHeader(http.StatusOK)
}

func (a *App) removeMember(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	target := r.PathValue("userId")

	a.Store.Lock()
	g, ok := a.Store.Groups[id]
	if !ok {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	actor := findMember(g, me)
	if actor == nil {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	if !isGroupManager(actor) && target != me {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	t := findMember(g, target)
	if t == nil {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	if t.Role == "owner" {
		a.Store.Unlock()
		conflictErr(w, "群主不能被移除")
		return
	}
	if actor.Role == "admin" && t.Role == "admin" {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	idx := -1
	for i := range g.Members {
		if g.Members[i].UserId == target {
			idx = i
			break
		}
	}
	if idx >= 0 {
		g.Members = append(g.Members[:idx], g.Members[idx+1:]...)
	}
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.postSystemMessage(id, "已将 "+a.nicknameOf(target)+" 移出群聊")
	w.WriteHeader(http.StatusOK)
}

func (a *App) leaveGroup(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	var left bool
	a.Store.Lock()
	g, ok := a.Store.Groups[id]
	if !ok {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	m := findMember(g, me)
	if m == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusOK)
		return
	}
	if m.Role == "owner" {
		a.Store.Unlock()
		conflictErr(w, "群主需先转让或解散")
		return
	}
	idx := -1
	for i := range g.Members {
		if g.Members[i].UserId == me {
			idx = i
			break
		}
	}
	if idx >= 0 {
		g.Members = append(g.Members[:idx], g.Members[idx+1:]...)
	}
	a.Store.MarkDirty()
	left = true
	a.Store.Unlock()

	if left {
		a.postSystemMessage(id, a.nicknameOf(me)+" 退出了群聊")
	}
	w.WriteHeader(http.StatusOK)
}

type transferOwnerReq struct {
	UserId string
}

func (a *App) transferOwner(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var req transferOwnerReq
	_ = readJSON(r, &req)

	var done bool
	a.Store.Lock()
	g, ok := a.Store.Groups[id]
	if !ok {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	owner := findMember(g, me)
	if owner == nil || owner.Role != "owner" {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	target := findMember(g, req.UserId)
	if target == nil {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "该成员不在群内")
		return
	}
	owner.Role = "admin"
	target.Role = "owner"
	g.OwnerId = req.UserId
	a.Store.MarkDirty()
	done = true
	a.Store.Unlock()

	if done {
		a.postSystemMessage(id, "已将群主转让给 "+a.nicknameOf(req.UserId))
	}
	w.WriteHeader(http.StatusOK)
}

func (a *App) dissolveGroup(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	g, ok := a.Store.Groups[id]
	if !ok {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	if findMember(g, me) == nil || g.OwnerId != me {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	delete(a.Store.Groups, id)
	delete(a.Store.Conversations, id)
	a.Store.Unlock()

	a.Store.ClearConversationMessages(id)
	w.WriteHeader(http.StatusOK)
}
