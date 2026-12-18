package main

import (
	"net/http"
	"sort"
	"strings"
)

type adminCreateUserReq struct {
	Phone    *string
	Nickname *string
	Password *string
}

type adminPasswordResetReq struct {
	Password *string
}

type adminBanUpdateReq struct {
	Banned bool
}

func strOr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (a *App) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req adminCreateUserReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}

	account := strings.TrimSpace(strOr(req.Phone))
	nickname, nickOk := Clean(strOr(req.Nickname), MaxNickname)
	if !IsAccount(account) {
		fail(w, http.StatusBadRequest, "账号需为 11 位手机号、3-32 位字母/数字/下划线，或 2-16 位中文")
		return
	}

	pwd := randomPassword()
	if req.Password != nil && strings.TrimSpace(*req.Password) != "" {
		pwd = strings.TrimSpace(*req.Password)
	}
	if pwErr := ValidatePassword(pwd); pwErr != "" {
		fail(w, http.StatusBadRequest, pwErr)
		return
	}
	passwordHash := HashPassword(pwd)

	a.Store.Lock()
	// 账号 / 大面号 / 邮箱 全字段不区分大小写查重，避免后台建号与现有身份撞车
	if msg := a.Store.identifierConflictLocked(account, "", ""); msg != "" {
		a.Store.Unlock()
		fail(w, http.StatusConflict, msg)
		return
	}
	user := &User{
		Id:           "u-" + randHex(12),
		Phone:        account,
		Password:     passwordHash,
		Nickname:     account,
		WxId:         a.Store.GenerateUniqueWxIdLocked(),
		WxIdCustom:   true,
		WxIdPrompted: true,
		Privacy:      map[string]bool{},
		Gender:       "unknown",
		CreatedAt:    Now(),
	}
	if nickOk {
		user.Nickname = nickname
	}
	a.Store.Users[user.Id] = user
	a.Store.Contacts[user.Id] = []*Contact{}
	a.Store.Unlock()

	// 立即落盘放到锁外：全库序列化不进全局锁
	a.Store.SaveNow()
	// 后台新建的新用户同样属于「新用户」：启用欢迎通知时一并发送系统欢迎消息
	a.sendWelcomeNotice(user.Id)
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-create-user", "account": account})
	ok(w, map[string]any{
		"id":       user.Id,
		"phone":    user.Phone,
		"nickname": user.Nickname,
		"wxId":     user.WxId,
		"password": pwd,
		"note":     "密码只返回这一次",
	})
}

func (a *App) handleAdminUsers(w http.ResponseWriter, r *http.Request) {
	a.Store.Lock()
	users := make([]*User, 0, len(a.Store.Users))
	for _, u := range a.Store.Users {
		users = append(users, u)
	}
	contactCount := make(map[string]int, len(a.Store.Contacts))
	for id, c := range a.Store.Contacts {
		contactCount[id] = len(c)
	}
	lastSeen := make(map[string]Time, len(a.Store.Users))
	for id, ss := range a.Store.LoginSessions {
		var newest Time
		for _, s := range ss {
			if s != nil && s.LastSeen.Time.After(newest.Time) {
				newest = s.LastSeen
			}
		}
		if !newest.IsZero() {
			lastSeen[id] = newest
		}
	}
	a.Store.Unlock()

	sort.Slice(users, func(i, j int) bool {
		return users[i].CreatedAt.After(users[j].CreatedAt.Time)
	})

	rows := make([]map[string]any, 0, len(users))
	for _, u := range users {
		rows = append(rows, map[string]any{
			"id":        u.Id,
			"account":   u.Phone,
			"nickname":  u.Nickname,
			"wxId":      u.WxId,
			"email":     u.Email,
			"banned":    u.Banned,
			"isBot":     u.IsBot,
			"createdAt": u.CreatedAt,
			"lastSeen":  lastSeen[u.Id],
			"contacts":  contactCount[u.Id],
		})
	}
	ok(w, map[string]any{"count": len(rows), "users": rows})
}

func (a *App) handleAdminUserDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.Store.Lock()
	u, found := a.Store.Users[id]
	if !found {
		a.Store.Unlock()
		http.NotFound(w, r)
		return
	}
	msgCount := 0
	for _, m := range a.Store.Messages {
		if m != nil && m.SenderId == id {
			msgCount++
		}
	}
	sessions := make([]map[string]any, 0, len(a.Store.LoginSessions[id]))
	for _, s := range a.Store.LoginSessions[id] {
		if s == nil {
			continue
		}
		sessions = append(sessions, map[string]any{
			"id":        s.Id,
			"device":    s.Device,
			"lastIp":    s.LastIp,
			"lastSeen":  s.LastSeen,
			"createdAt": s.CreatedAt,
		})
	}
	view := map[string]any{
		"id":                u.Id,
		"account":           u.Phone,
		"nickname":          u.Nickname,
		"wxId":              u.WxId,
		"email":             u.Email,
		"signature":         u.Signature,
		"region":            u.Region,
		"gender":            u.Gender,
		"banned":            u.Banned,
		"isBot":             u.IsBot,
		"createdAt":         u.CreatedAt,
		"passwordChangedAt": u.PasswordChangedAt,
		"contacts":          len(a.Store.Contacts[id]),
		"messages":          msgCount,
		"sessions":          sessions,
	}
	a.Store.Unlock()
	ok(w, view)
}

func (a *App) handleAdminResetPassword(w http.ResponseWriter, r *http.Request) {
	var req adminPasswordResetReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	pwd := strings.TrimSpace(strOr(req.Password))
	if pwErr := ValidatePassword(pwd); pwErr != "" {
		fail(w, http.StatusBadRequest, pwErr)
		return
	}

	id := r.PathValue("id")
	passwordHash := HashPassword(pwd)
	a.Store.Lock()
	u, found := a.Store.Users[id]
	if !found {
		a.Store.Unlock()
		http.NotFound(w, r)
		return
	}
	u.Password = passwordHash
	u.PasswordChangedAt = Now()
	a.Store.EndAllSessions(id)
	for k, rt := range a.Store.RefreshTokens {
		if rt.UserId == id {
			delete(a.Store.RefreshTokens, k)
		}
	}
	var conns []string
	for cid, c := range a.Store.Connections {
		if c != nil && c.UserId == id {
			conns = append(conns, cid)
		}
	}
	a.Store.Unlock()

	if len(conns) > 0 {
		a.Hub.AbortConnections(conns, "ForceLogout", "*")
	}
	a.Store.SaveNow()
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-reset-password", "user": id})
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleAdminSetBanned(w http.ResponseWriter, r *http.Request) {
	var req adminBanUpdateReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}

	id := r.PathValue("id")
	a.Store.Lock()
	u, found := a.Store.Users[id]
	if !found {
		a.Store.Unlock()
		http.NotFound(w, r)
		return
	}
	u.Banned = req.Banned
	a.Store.EndAllSessions(id)
	for k, rt := range a.Store.RefreshTokens {
		if rt.UserId == id {
			delete(a.Store.RefreshTokens, k)
		}
	}
	if !req.Banned {
		u.PasswordChangedAt = Now()
	}
	a.Store.Unlock()

	kicked := 0
	if req.Banned {
		kicked = a.Store.KickConnections(id)
	}
	a.Store.SaveNow()

	result := "admin-unban"
	if req.Banned {
		result = "admin-ban"
	}
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": result,
		"user":   id,
		"kicked": kicked,
	})
	ok(w, map[string]any{"ok": true, "banned": req.Banned})
}

func (a *App) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.Store.Lock()
	_, found := a.Store.Users[id]
	if !found {
		a.Store.Unlock()
		http.NotFound(w, r)
		return
	}
	summary := a.Store.RemoveUser(id)
	a.Store.Unlock()

	a.Store.SaveNow()
	a.Store.KickConnections(id)

	a.Log.Write("auth", map[string]any{
		"ts":               Now(),
		"result":           "admin-delete-user",
		"user":             id,
		"contacts":         summary.RemovedContacts,
		"conversations":    summary.RemovedConversations,
		"groupMemberships": summary.RemovedGroupMemberships,
		"groups":           summary.RemovedGroups,
		"moments":          summary.RemovedMoments,
		"friendRequests":   summary.RemovedFriendRequests,
		"favorites":        summary.RemovedFavorites,
		"refreshTokens":    summary.RemovedRefreshTokens,
		"files":            summary.RemovedFiles,
	})

	ok(w, map[string]any{
		"ok":   true,
		"user": id,
		"removed": map[string]any{
			"contacts":         summary.RemovedContacts,
			"conversations":    summary.RemovedConversations,
			"groupMemberships": summary.RemovedGroupMemberships,
			"groups":           summary.RemovedGroups,
			"moments":          summary.RemovedMoments,
			"friendRequests":   summary.RemovedFriendRequests,
			"favorites":        summary.RemovedFavorites,
			"files":            summary.RemovedFiles,
		},
	})
}
