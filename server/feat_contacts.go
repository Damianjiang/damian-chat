package main

import (
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var contactPhoneRe = regexp.MustCompile(`^1[3-9]\d{9}$`)

func privacyOn(u *User, key string) bool {
	v, ok := u.Privacy[key]
	return !ok || v
}

func searchable(u *User, key string) bool {
	return privacyOn(u, "searchable") && privacyOn(u, key)
}

func contactsProfileMap(u *User, isFriend bool, online bool) map[string]any {
	allow := func(key string) bool {
		if !isFriend {
			return false
		}
		return privacyOn(u, key)
	}
	signature := u.Signature
	if !isFriend {
		if v, ok := u.Privacy["signatureVisible"]; ok && !v {
			signature = ""
		}
	}
	var phone, wxID any
	if allow("phone") {
		phone = u.Phone
	}
	if allow("wxId") {
		wxID = u.WxId
	}
	return map[string]any{
		"id":        u.Id,
		"nickname":  u.Nickname,
		"avatar":    u.Avatar,
		"phone":     phone,
		"wxId":      wxID,
		"signature": signature,
		"region":    u.Region,
		"gender":    u.Gender,
		"online":    isFriend && online,
	}
}

func findContactByID(store *DataStore, me, id string) *Contact {
	for _, c := range store.Contacts[me] {
		if c.Id == id {
			return c
		}
	}
	return nil
}

func findContactByOther(store *DataStore, me, otherID string) *Contact {
	for _, c := range store.Contacts[me] {
		if c.OtherUserId == otherID {
			return c
		}
	}
	return nil
}

func (a *App) handleContactsList(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}
	keyword := strings.TrimSpace(r.URL.Query().Get("keyword"))

	a.Store.Lock()
	defer a.Store.Unlock()

	result := []any{}
	for _, c := range a.Store.Contacts[me] {
		u, ok := a.Store.Users[c.OtherUserId]
		if !ok {
			continue
		}
		if keyword != "" {
			kw := strings.ToLower(keyword)
			remark := ""
			if c.Remark != nil {
				remark = strings.ToLower(*c.Remark)
			}
			if !strings.Contains(strings.ToLower(u.Nickname), kw) && !strings.Contains(remark, kw) {
				continue
			}
		}
		result = append(result, map[string]any{
			"id":          c.Id,
			"firstLetter": c.FirstLetter,
			"groups":      c.Groups,
			"remark":      c.Remark,
			"blocked":     c.Blocked,
			"user":        contactsProfileMap(u, true, a.Store.visibleOnlineLocked(me, c.OtherUserId)),
		})
	}
	ok(w, result)
}

func (a *App) handleContactsIndex(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	grouped := map[string][]any{}
	for _, c := range a.Store.Contacts[me] {
		u, ok := a.Store.Users[c.OtherUserId]
		if !ok {
			continue
		}
		letter := "#"
		if c.FirstLetter != "" {
			letter = strings.ToUpper(string([]rune(c.FirstLetter)[0]))
		}
		grouped[letter] = append(grouped[letter], map[string]any{
			"id":          c.Id,
			"nickname":    u.Nickname,
			"remark":      c.Remark,
			"firstLetter": c.FirstLetter,
			"avatar":      u.Avatar,
		})
	}
	ok(w, grouped)
}

func (a *App) handleContactRequests(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	result := []any{}
	for _, x := range a.Store.FriendRequests {
		if x.Status != "pending" || x.ReceiverId != me {
			continue
		}
		var profile any
		if u, ok := a.Store.Users[x.FromUserId]; ok {
			profile = contactsProfileMap(u, false, false)
		}
		result = append(result, map[string]any{
			"id":        x.Id,
			"message":   x.Message,
			"createdAt": x.CreatedAt,
			"from":      profile,
		})
	}
	ok(w, result)
}

func (a *App) handleFriendRequest(w http.ResponseWriter, r *http.Request, id string, accept bool) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	a.Store.Lock()

	var req *FriendRequest
	for _, x := range a.Store.FriendRequests {
		if x.Id == id && x.Status == "pending" && x.ReceiverId == me {
			req = x
			break
		}
	}
	if req == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}

	if accept {
		req.Status = "accepted"
	} else {
		req.Status = "rejected"
	}
	a.Store.MarkDirty()
	fromID := req.FromUserId
	if accept {
		a.Store.AddMutualContact(me, fromID)
	}
	a.Store.Unlock()
	if accept && a.Hub != nil {
		a.Hub.BroadcastPresence(me)
		a.Hub.BroadcastPresence(fromID)
	}
	ok(w, req)
}

type addContactRequest struct {
	Phone   string
	Message string
	UserId  string
	WxId    string
}

func (a *App) handleAddContact(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	// 加好友频控：长周期防批量（10 条/小时），短周期防瞬时爆发（3 条/分钟）。
	var retry int
	if a.ActionRL.IsOverLimit("friend-req", me, 10, time.Hour, &retry) ||
		a.ActionRL.IsOverLimit("friend-req-burst", me, 3, time.Minute, &retry) {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      fmt.Sprintf("添加好友过于频繁，%d 秒后再试", retry),
			"retryAfter": retry,
		})
		return
	}

	var req addContactRequest
	_ = readJSON(r, &req)

	var fr *FriendRequest
	myNickname := ""
	targetID := ""

	a.Store.Lock()

	phone := strings.TrimSpace(req.Phone)
	wxID := strings.TrimSpace(req.WxId)

	var target *User
	if req.UserId != "" {
		// 凭用户 Id 加人：对方把全部添加方式都关掉时同样不放行。
		t := a.Store.Users[req.UserId]
		if t != nil && !privacyOn(t, "searchable") &&
			!privacyOn(t, "searchByPhone") && !privacyOn(t, "searchByWxId") {
			t = nil
		}
		target = t
	} else {
		isPhoneQuery := contactPhoneRe.MatchString(phone)
		isAccountQuery := IsAccount(phone)
		for _, u := range a.Store.Users {
			byWx := wxID != "" && u.WxId != "" &&
				strings.EqualFold(u.WxId, wxID) && u.WxIdCustom && searchable(u, "searchByWxId")
			byPhone := (isPhoneQuery || isAccountQuery) && u.Phone == phone && searchable(u, "searchByPhone")
			if byWx || byPhone {
				target = u
				break
			}
		}
	}

	if target == nil {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "该手机号或大面号不存在")
		return
	}
	if target.Id == me {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "不能添加自己为好友")
		return
	}
	if a.Store.IsContact(me, target.Id) {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "对方已经是你的好友")
		return
	}

	message, _ := Clean(req.Message, 100)

	var existing *FriendRequest
	for _, x := range a.Store.FriendRequests {
		if x.FromUserId == me && x.ReceiverId == target.Id && x.Status == "pending" {
			existing = x
			break
		}
	}
	if existing != nil {
		existing.Message = message
		a.Store.MarkDirty()
		fr = existing
		targetID = target.Id
		a.Store.Unlock()
		ok(w, map[string]any{"status": "pending", "request": fr})
		return
	}

	fr = &FriendRequest{
		Id:         newID(),
		FromUserId: me,
		ReceiverId: target.Id,
		Message:    message,
		Status:     "pending",
		CreatedAt:  Now(),
	}
	a.Store.FriendRequests = append(a.Store.FriendRequests, fr)

	if target.IsBot {
		fr.Status = "accepted"
		a.Store.AddMutualContact(me, target.Id)
		a.Store.MarkDirty()
		a.Store.Unlock()
		ok(w, map[string]any{"status": "accepted", "request": fr})
		return
	}

	a.Store.MarkDirty()
	if fu, ok := a.Store.Users[me]; ok {
		myNickname = fu.Nickname
	}
	targetID = target.Id
	a.Store.Unlock()

	a.Hub.SendToUserConnections(targetID, "FriendRequested", map[string]any{
		"id":      fr.Id,
		"from":    map[string]any{"id": me, "nickname": myNickname},
		"message": fr.Message,
	})

	ok(w, map[string]any{"status": "pending", "request": fr})
}

func (a *App) handleSetRemark(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}
	id := r.PathValue("id")

	var req struct {
		Remark string
	}
	_ = readJSON(r, &req)

	a.Store.Lock()
	defer a.Store.Unlock()

	c := findContactByID(a.Store, me, id)
	if c == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if v, ok := Clean(req.Remark, MaxNickname); ok {
		c.Remark = &v
	} else {
		c.Remark = nil
	}
	a.Store.MarkDirty()
	ok(w, c)
}

func (a *App) handleSetBlock(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}
	id := r.PathValue("id")

	var req struct {
		Blocked bool
	}
	_ = readJSON(r, &req)

	a.Store.Lock()

	c := findContactByID(a.Store, me, id)
	if c == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	c.Blocked = req.Blocked
	other := c.OtherUserId
	locked := c.Blocked
	a.Store.MarkDirty()
	a.Store.Unlock()
	if a.Hub != nil {
		if locked {
			a.Hub.SendPresenceToUser(other, me, false)
			a.Hub.SendPresenceToUser(me, other, false)
		} else {
			a.Hub.BroadcastPresence(me)
			a.Hub.BroadcastPresence(other)
		}
	}
	ok(w, c)
}

func (a *App) handleBlockedList(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	result := []any{}
	for _, otherID := range a.Store.BlockedUserIds(me) {
		u, ok := a.Store.Users[otherID]
		if !ok {
			continue
		}
		isFriend := a.Store.IsContact(me, otherID)
		result = append(result, map[string]any{
			"id":       otherID,
			"blocked":  true,
			"isFriend": isFriend,
			"user":     contactsProfileMap(u, isFriend, false),
		})
	}
	ok(w, result)
}

func (a *App) handleUnblock(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	var req struct {
		UserId  string
		Blocked bool
	}
	_ = readJSON(r, &req)

	a.Store.Lock()

	c := findContactByOther(a.Store, me, req.UserId)
	if c == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	c.Blocked = req.Blocked
	other := c.OtherUserId
	locked := c.Blocked
	a.Store.MarkDirty()
	a.Store.Unlock()
	if a.Hub != nil {
		if locked {
			a.Hub.SendPresenceToUser(other, me, false)
			a.Hub.SendPresenceToUser(me, other, false)
		} else {
			a.Hub.BroadcastPresence(me)
			a.Hub.BroadcastPresence(other)
		}
	}
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleRemoveFriend(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()

	var other string
	if c := findContactByID(a.Store, me, id); c != nil {
		other = c.OtherUserId
	}
	if other == "" {
		rec := findContactByOther(a.Store, me, id)
		if rec == nil {
			a.Store.Unlock()
			w.WriteHeader(http.StatusNotFound)
			return
		}
		other = rec.OtherUserId
	}

	a.Store.RemoveFriend(me, other)
	a.Store.MarkDirty()
	a.Store.Unlock()
	if a.Hub != nil {
		a.Hub.SendPresenceToUser(other, me, false)
		a.Hub.SendPresenceToUser(me, other, false)
	}
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleConversationsList(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	a.Store.EnsureSystemConversationLocked()

	type convView struct {
		id       string
		kind     string
		pinned   bool
		muted    bool
		folded   bool
		hidden   bool
		unread   int
		lastAt   *Time
		memberID string
		title    string
		avatar   string
		lastMsg  *Message
	}

	views := []convView{}
	for _, c := range a.Store.Conversations {
		member := false
		if c.Kind == "system" {
			member = true
		} else if c.Kind == "private" {
			member = containsStr(c.Members, me)
		} else if g, ok := a.Store.Groups[c.MemberId]; ok {
			for _, m := range g.Members {
				if m.UserId == me {
					member = true
					break
				}
			}
		}
		if !member {
			continue
		}

		otherID := c.MemberId
		if c.Kind == "private" {
			for _, m := range c.Members {
				if m != me {
					otherID = m
					break
				}
			}
		} else if c.Kind == "system" {
			otherID = systemNoticeSenderID
		}
		isGroup := c.Kind == "group"
		uf := a.Store.ConvFlagsFor(c, me)

		title, avatar := "", ""
		if c.Kind == "system" {
			title = "系统通知"
			avatar = ""
		} else if !isGroup {
			if u, ok := a.Store.Users[otherID]; ok {
				title = u.Nickname
				avatar = u.Avatar
			}
		} else {
			if g, ok := a.Store.Groups[otherID]; ok {
				title = g.Name
				avatar = g.Avatar
			}
		}

		var lastMsg *Message
		if msgs := a.Store.MessagesOf(c.Id); len(msgs) > 0 {
			if c.Kind == "system" {
				for i := len(msgs) - 1; i >= 0; i-- {
					if msgs[i].Recalled || !messageVisibleToUser(msgs[i], me) {
						continue
					}
					if !uf.ClearBeforeAt.IsZero() && !msgs[i].CreatedAt.After(uf.ClearBeforeAt.Time) {
						continue
					}
					lastMsg = msgs[i]
					break
				}
			} else {
				lastMsg = msgs[len(msgs)-1]
			}
		}

		views = append(views, convView{
			id:       c.Id,
			kind:     c.Kind,
			pinned:   uf.Pinned,
			muted:    uf.Muted,
			folded:   uf.Folded,
			hidden:   uf.Hidden,
			unread:   a.Store.UnreadFor(c.Id, me),
			lastAt:   c.LastAt,
			memberID: otherID,
			title:    title,
			avatar:   avatar,
			lastMsg:  lastMsg,
		})
	}

	sort.Slice(views, func(i, j int) bool {
		if views[i].pinned != views[j].pinned {
			return views[i].pinned
		}
		li, lj := views[i].lastAt, views[j].lastAt
		iZero := li == nil || li.IsZero()
		jZero := lj == nil || lj.IsZero()
		if iZero && jZero {
			return false
		}
		if iZero {
			return false
		}
		if jZero {
			return true
		}
		return li.After(lj.Time)
	})

	result := make([]any, 0, len(views))
	for _, v := range views {
		result = append(result, map[string]any{
			"id":          v.id,
			"kind":        v.kind,
			"pinned":      v.pinned,
			"muted":       v.muted,
			"folded":      v.folded,
			"hidden":      v.hidden,
			"unread":      v.unread,
			"lastAt":      v.lastAt,
			"memberId":    v.memberID,
			"title":       v.title,
			"avatar":      v.avatar,
			"lastMessage": v.lastMsg,
		})
	}
	ok(w, result)
}

func (a *App) handleEnsureConversation(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	var req struct {
		MemberId string
	}
	_ = readJSON(r, &req)

	a.Store.Lock()
	defer a.Store.Unlock()

	if g, exists := a.Store.Groups[req.MemberId]; exists {
		in := false
		for _, m := range g.Members {
			if m.UserId == me {
				in = true
				break
			}
		}
		if !in {
			fail(w, http.StatusForbidden, "你不在该群聊中")
			return
		}
		if _, has := a.Store.Conversations[g.Id]; !has {
			a.Store.Conversations[g.Id] = newGroupConversation(g.Id)
		}
		ok(w, map[string]any{
			"id":       g.Id,
			"kind":     "group",
			"memberId": g.Id,
			"title":    g.Name,
		})
		return
	}

	if _, exists := a.Store.Users[req.MemberId]; !exists {
		fail(w, http.StatusNotFound, "用户不存在")
		return
	}
	if !a.Store.IsContact(me, req.MemberId) {
		fail(w, http.StatusForbidden, "请先添加该好友")
		return
	}

	conv := a.Store.GetOrCreatePairConversation(me, req.MemberId)
	ok(w, map[string]any{
		"id":       conv.Id,
		"kind":     conv.Kind,
		"memberId": req.MemberId,
		"title":    a.Store.Users[req.MemberId].Nickname,
	})
}

func (a *App) contactMemberConnections(convID string) []string {
	a.Store.Lock()
	conv, exists := a.Store.Conversations[convID]
	if !exists {
		a.Store.Unlock()
		return nil
	}
	var memberIDs []string
	if conv.Kind == "private" {
		memberIDs = append(memberIDs, conv.Members...)
	} else if conv.Kind == "system" {
		a.Store.Unlock()
		return a.Store.AllConnectionIDs()
	} else if g, ok := a.Store.Groups[conv.MemberId]; ok {
		for _, m := range g.Members {
			memberIDs = append(memberIDs, m.UserId)
		}
	}
	a.Store.Unlock()

	out := []string{}
	for _, uid := range memberIDs {
		out = append(out, a.Store.ConnectionsOf(uid)...)
	}
	return out
}

func (a *App) handleClearMessages(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}
	id := r.PathValue("id")

	isPrivate := false
	a.Store.Lock()

	if !a.Store.CanAccessConversation(id, me) {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if id == systemNoticeConvID {
		a.Store.EnsureSystemConversationLocked()
	}
	conv, exists := a.Store.Conversations[id]
	if !exists {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// 私聊与系统通知为「单人视角」清空：只设自己的水位，不影响其他人；群聊清空是共享数据，仅群主/管理员可操作。
	isPrivate = conv.Kind != "group"

	if conv.Kind == "group" {
		g, ok := a.Store.Groups[conv.MemberId]
		if !ok {
			a.Store.Unlock()
			w.WriteHeader(http.StatusNotFound)
			return
		}
		role := ""
		for _, m := range g.Members {
			if m.UserId == me {
				role = m.Role
				break
			}
		}
		if role != "owner" && role != "admin" {
			a.Store.Unlock()
			w.WriteHeader(http.StatusForbidden)
			return
		}
		// 群主/管理员可清空群聊真数据 + 共享视图（持锁，用 locked 变体）。
		a.Store.ClearConversationMessagesLocked(id)
		a.Store.ClearConversationViewState(id)
	} else {
		// 私聊：只隐藏「我」视角水位之前的历史，不删共享数据、不影响对方。
		a.Store.SetClearWatermark(id, me, Now())
	}
	a.Store.Unlock()

	var targets []string
	if isPrivate {
		targets = a.Store.ConnectionsOf(me)
	} else {
		targets = a.contactMemberConnections(id)
	}
	if len(targets) > 0 {
		a.Hub.SendToConnections(targets, "MessagesCleared", id)
	}

	ok(w, map[string]any{"ok": true})
}

func (a *App) handleUpdateConversation(w http.ResponseWriter, r *http.Request) {
	me := currentUserID(r)
	if me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}
	id := r.PathValue("id")

	var req struct {
		Pinned *bool
		Muted  *bool
		Folded *bool
		Read   *bool
		Hidden *bool
	}
	_ = readJSON(r, &req)

	broadcastRead := false
	a.Store.Lock()

	if !a.Store.CanAccessConversation(id, me) {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if id == systemNoticeConvID {
		a.Store.EnsureSystemConversationLocked()
	}
	conv := a.Store.Conversations[id]

	if conv.Kind == "system" {
		if (req.Muted != nil && *req.Muted) || (req.Folded != nil && *req.Folded) {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "系统通知不可设置免打扰或折叠")
			return
		}
		if req.Hidden != nil || req.Pinned != nil {
			uf := a.Store.ConvFlagsFor(conv, me)
			if req.Hidden != nil {
				uf.Hidden = *req.Hidden
			}
			if req.Pinned != nil {
				uf.Pinned = *req.Pinned
			}
			uf.Muted = false
			uf.Folded = false
			conv.UserFlags[me] = uf
		}
		if req.Read != nil && *req.Read {
			a.Store.MarkRead(id, me)
			broadcastRead = true
		}
		a.Store.MarkDirtyOf("conversations")
		uf2 := a.Store.ConvFlagsFor(conv, me)
		unread := a.Store.UnreadFor(id, me)
		a.Store.Unlock()
		if broadcastRead {
			a.Hub.BroadcastRead(id, me)
		}
		ok(w, map[string]any{
			"id":     id,
			"pinned": uf2.Pinned,
			"muted":  false,
			"folded": false,
			"hidden": uf2.Hidden,
			"unread": unread,
		})
		return
	}

	flagWrite := req.Pinned != nil || req.Muted != nil || req.Folded != nil
	if flagWrite && conv.Kind == "private" {
		// 私聊标志按用户隔离：一方置顶/免打扰/折叠不再覆盖另一方视图。
		uf := a.Store.ConvFlagsFor(conv, me)
		if req.Pinned != nil {
			uf.Pinned = *req.Pinned
		}
		if req.Muted != nil {
			uf.Muted = *req.Muted
		}
		if req.Folded != nil {
			uf.Folded = *req.Folded
		}
		conv.UserFlags[me] = uf
	} else if flagWrite && conv.Kind == "group" {
		// 群聊：免打扰是成员个人视图（任何成员可改自己的）；置顶/折叠是全群共享视图（仅群主/管理员）。
		if req.Muted != nil {
			umf := a.Store.ConvFlagsFor(conv, me)
			umf.Muted = *req.Muted
			conv.UserFlags[me] = umf
		}
		if req.Pinned != nil || req.Folded != nil {
			role := ""
			if g, ok := a.Store.Groups[conv.MemberId]; ok {
				for _, m := range g.Members {
					if m.UserId == me {
						role = m.Role
						break
					}
				}
			}
			if role != "owner" && role != "admin" {
				a.Store.Unlock()
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if req.Pinned != nil {
				conv.Pinned = *req.Pinned
			}
			if req.Folded != nil {
				conv.Folded = *req.Folded
			}
		}
	}

	if req.Read != nil && *req.Read {
		a.Store.MarkRead(id, me)
		broadcastRead = true
	}
	a.Store.MarkDirtyOf("conversations")

	uf2 := a.Store.ConvFlagsFor(conv, me)
	pinned, muted, folded := uf2.Pinned, uf2.Muted, uf2.Folded
	unread := a.Store.UnreadFor(id, me)
	a.Store.Unlock()

	if broadcastRead {
		a.Hub.BroadcastRead(id, me)
	}

	ok(w, map[string]any{
		"id":     id,
		"pinned": pinned,
		"muted":  muted,
		"folded": folded,
		"unread": unread,
	})
}
