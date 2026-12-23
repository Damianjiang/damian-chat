package main

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func registerGroupRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/groups", a.listGroups)
	mux.HandleFunc("POST /api/groups", a.createGroup)
	mux.HandleFunc("GET /api/groups/lookup", a.lookupGroup)
	mux.HandleFunc("GET /api/groups/{id}", a.groupDetail)

	mux.HandleFunc("POST /api/groups/{id}/join", a.joinGroup)
	mux.HandleFunc("GET /api/groups/{id}/join-requests", a.listJoinRequests)
	mux.HandleFunc("POST /api/groups/{id}/join-requests/{userId}/accept", a.acceptJoinRequest)
	mux.HandleFunc("POST /api/groups/{id}/join-requests/{userId}/reject", a.rejectJoinRequest)
	mux.HandleFunc("POST /api/groups/{id}/notice/confirm", a.confirmNotice)
	mux.HandleFunc("PUT /api/groups/{id}", a.updateGroup)

	mux.HandleFunc("POST /api/groups/{id}/members", a.addMember)
	mux.HandleFunc("PUT /api/groups/{id}/members/{userId}", a.updateMember)
	mux.HandleFunc("DELETE /api/groups/{id}/members/{userId}", a.removeMember)
	mux.HandleFunc("POST /api/groups/{id}/leave", a.leaveGroup)
	mux.HandleFunc("POST /api/groups/{id}/transfer", a.transferOwner)
	mux.HandleFunc("DELETE /api/groups/{id}", a.dissolveGroup)

	mux.HandleFunc("POST /api/groups/{id}/polls", a.createPoll)
	mux.HandleFunc("GET /api/groups/{id}/polls", a.listPolls)
	mux.HandleFunc("POST /api/groups/{id}/polls/{pollId}/vote", a.votePoll)
	mux.HandleFunc("POST /api/groups/{id}/polls/{pollId}/close", a.closePoll)

	mux.HandleFunc("POST /api/groups/{id}/solitaires", a.createSolitaire)
	mux.HandleFunc("GET /api/groups/{id}/solitaires", a.listSolitaires)
	mux.HandleFunc("POST /api/groups/{id}/solitaires/{solitaireId}/join", a.joinSolitaire)
	mux.HandleFunc("POST /api/groups/{id}/solitaires/{solitaireId}/leave", a.leaveSolitaire)
	mux.HandleFunc("POST /api/groups/{id}/solitaires/{solitaireId}/close", a.closeSolitaire)
}

type groupMemberView struct {
	UserId     string
	Role       string
	Muted      bool
	MutedUntil *Time
	Title      string
	Nickname   string
	GroupNick  string
	Avatar     string
}

func findMember(g *Group, uid string) *GroupMember {
	for i := range g.Members {
		if g.Members[i].UserId == uid {
			return &g.Members[i]
		}
	}
	return nil
}

func groupHasMember(g *Group, uid string) bool { return findMember(g, uid) != nil }

func isGroupManager(m *GroupMember) bool {
	return m != nil && (m.Role == "owner" || m.Role == "admin")
}

func groupMemberIDs(g *Group) []string {
	out := make([]string, 0, len(g.Members))
	for _, m := range g.Members {
		out = append(out, m.UserId)
	}
	return out
}

func (a *App) groupNicknameOfLocked(userId string) string {
	if u, ok := a.Store.Users[userId]; ok && u.Nickname != "" {
		return u.Nickname
	}
	return "未知用户"
}

func (a *App) nicknameOf(userId string) string {
	a.Store.Lock()
	defer a.Store.Unlock()
	return a.groupNicknameOfLocked(userId)
}

func (a *App) projectMember(m GroupMember) groupMemberView {
	v := groupMemberView{
		UserId:     m.UserId,
		Role:       m.Role,
		Muted:      m.Muted,
		MutedUntil: m.MutedUntil,
		Title:      m.Title,
		GroupNick:  m.Nickname,
	}
	v.Nickname = m.Nickname
	if v.Nickname == "" {
		v.Nickname = a.groupNicknameOfLocked(m.UserId)
	}
	if u, ok := a.Store.Users[m.UserId]; ok {
		v.Avatar = u.Avatar
	}
	return v
}

func joinPolicyOf(g *Group) string {
	if g.JoinPolicy == "" {
		return "approve"
	}
	return g.JoinPolicy
}

func (a *App) postSystemMessage(convId, text string) {
	if convId == "" {
		return
	}
	msg := &Message{
		Id:             newGUID(),
		ConversationId: convId,
		SenderId:       "system",
		Type:           "system",
		Content:        text,
		CreatedAt:      Now(),
	}
	a.Store.Lock()
	if _, ok := a.Store.Conversations[convId]; !ok {
		a.Store.Unlock()
		return
	}
	a.Store.Messages = append(a.Store.Messages, msg)
	a.Store.MsgIndexAdd(msg)
	a.Store.markMsgUpsertLocked(msg)
	a.Store.OnNewMessage(msg)
	if conv, ok := a.Store.Conversations[convId]; ok {
		conv.LastAt = &msg.CreatedAt
	}
	a.Store.MarkDirty()
	a.Store.Unlock()
	a.Hub.BroadcastMessage(msg)
}

func notFoundPlain(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) }
func forbidPlain(w http.ResponseWriter)   { w.WriteHeader(http.StatusForbidden) }
func conflictErr(w http.ResponseWriter, msg string) {
	writeJSON(w, http.StatusConflict, map[string]any{"error": msg})
}

func (a *App) listGroups(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	a.Store.Lock()
	defer a.Store.Unlock()

	out := []any{}
	for _, g := range a.Store.Groups {
		if !groupHasMember(g, me) {
			continue
		}
		actor := findMember(g, me)
		isAdmin := isGroupManager(actor)

		members := make([]groupMemberView, 0, len(g.Members))
		for _, m := range g.Members {
			members = append(members, a.projectMember(m))
		}

		readByMe := false
		if rt, ok := g.NoticeReadAt[me]; ok && !rt.Before(g.NoticeUpdatedAt.Time) {
			readByMe = true
		}
		readCount := 0
		for _, t := range g.NoticeReadAt {
			if !t.Before(g.NoticeUpdatedAt.Time) {
				readCount++
			}
		}

		view := map[string]any{
			"id":              g.Id,
			"name":            g.Name,
			"avatar":          g.Avatar,
			"notice":          g.Notice,
			"ownerId":         g.OwnerId,
			"members":         members,
			"noticeReadByMe":  readByMe,
			"noticeReadCount": readCount,
			"noticeTotal":     len(g.Members),
			"joinPolicy":      joinPolicyOf(g),
			"joinQuestion":    nil,
			"joinAnswer":      nil,
			"joinPending":     0,
			"muteAll":         g.MuteAll,
			"createdFromMe":   g.OwnerId == me,
		}
		if isAdmin {
			view["joinQuestion"] = g.JoinQuestion
			view["joinAnswer"] = g.JoinAnswer
			view["joinPending"] = len(g.JoinRequests)
		}
		out = append(out, view)
	}
	ok(w, out)
}

type createGroupReq struct {
	Name      string
	MemberIds []string
	Notice    string
}

func (a *App) createGroup(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req createGroupReq
	_ = readJSON(r, &req)

	var gcRetry int
	if a.ActionRL.IsOverLimit("group-create", me, 10, time.Hour, &gcRetry) {
		w.Header().Set("Retry-After", strconv.Itoa(gcRetry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      fmt.Sprintf("建群过于频繁，%d 秒后再试", gcRetry),
			"retryAfter": gcRetry,
		})
		return
	}

	if len([]rune(req.Name)) > MaxGroupName {
		fail(w, http.StatusBadRequest, "群名称过长")
		return
	}
	if len([]rune(req.Notice)) > MaxGroupNotice {
		fail(w, http.StatusBadRequest, "群公告过长")
		return
	}
	limits := a.GroupCfg
	if req.MemberIds != nil && len(req.MemberIds) > limits.MaxSelectOnCreate {
		fail(w, http.StatusBadRequest, fmt.Sprintf("一次最多选择 %d 位好友", limits.MaxSelectOnCreate))
		return
	}
	if req.MemberIds == nil || len(req.MemberIds) < 2 {
		fail(w, http.StatusBadRequest, "发起群聊至少要选择 2 位好友")
		return
	}

	var created *Group
	a.Store.Lock()
	ownerCount := 0
	for _, g := range a.Store.Groups {
		if g.OwnerId == me {
			ownerCount++
		}
	}
	if ownerCount >= 200 {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "你创建的群已达上限（200 个）")
		return
	}

	cleanName, _ := Clean(req.Name, MaxGroupName)
	cleanNotice, _ := Clean(req.Notice, MaxGroupNotice)
	created = &Group{
		Id:         newGUID(),
		Name:       cleanName,
		Notice:     cleanNotice,
		OwnerId:    me,
		Members:    []GroupMember{{UserId: me, Role: "owner"}},
		JoinPolicy: "approve",
	}
	if created.Name == "" {
		created.Name = "群聊"
	}
	// 防骚扰：只能把自己的好友拉进群。
	seen := map[string]bool{}
	for _, id := range req.MemberIds {
		if id == me || seen[id] {
			continue
		}
		seen[id] = true
		if !a.Store.IsContact(me, id) {
			continue
		}
		if _, ok := a.Store.Users[id]; !ok {
			continue
		}
		created.Members = append(created.Members, GroupMember{UserId: id, Role: "member"})
		if len(created.Members) >= limits.MaxMembers {
			break
		}
	}
	if len(created.Members) < 3 {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "发起群聊至少要选择 2 位好友（对方需已与你互为好友）")
		return
	}
	if len(created.Members) > limits.MaxMembers {
		created.Members = created.Members[:limits.MaxMembers]
	}
	a.Store.Groups[created.Id] = created
	a.Store.Conversations[created.Id] = newGroupConversation(created.Id)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.postSystemMessage(created.Id, a.nicknameOf(me)+" 创建了「"+created.Name+"」")

	ok(w, map[string]any{
		"id":              created.Id,
		"name":            created.Name,
		"avatar":          created.Avatar,
		"notice":          created.Notice,
		"ownerId":         created.OwnerId,
		"members":         created.Members,
		"noticeReadByMe":  true,
		"noticeReadCount": 0,
		"noticeTotal":     len(created.Members),
		"joinPolicy":      created.JoinPolicy,
		"joinQuestion":    created.JoinQuestion,
		"joinAnswer":      created.JoinAnswer,
		"joinPending":     0,
		"muteAll":         created.MuteAll,
		"createdFromMe":   true,
	})
}

func (a *App) groupDetail(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	defer a.Store.Unlock()

	g, found := a.Store.Groups[id]
	if !found {
		notFoundPlain(w)
		return
	}
	if findMember(g, me) == nil {
		// 非成员不得读取群详情与成员名单（用 NotFound 避免群 id 可枚举）。
		notFoundPlain(w)
		return
	}
	isGroupAdmin := func() bool {
		return isGroupManager(findMember(g, me))
	}()

	members := make([]groupMemberView, 0, len(g.Members))
	for _, m := range g.Members {
		members = append(members, a.projectMember(m))
	}

	var readAt Time
	if t, ok := g.NoticeReadAt[me]; ok {
		readAt = t
	}
	noticeVersion := g.NoticeUpdatedAt
	readByMe := !readAt.IsZero() && !readAt.Before(noticeVersion.Time)
	confirmed := 0
	for _, t := range g.NoticeReadAt {
		if !t.Before(noticeVersion.Time) {
			confirmed++
		}
	}

	view := map[string]any{
		"id":              g.Id,
		"name":            g.Name,
		"avatar":          g.Avatar,
		"notice":          g.Notice,
		"ownerId":         g.OwnerId,
		"members":         members,
		"noticeVersion":   noticeVersion,
		"noticeReadByMe":  readByMe,
		"noticeReadAt":    readAt,
		"noticeReadCount": confirmed,
		"noticeTotal":     len(g.Members),
		"joinPolicy":      joinPolicyOf(g),
		"joinQuestion":    nil,
		"joinAnswer":      nil,
		"joinPending":     0,
		"muteAll":         g.MuteAll,
		"iAmMember":       true,
	}
	if isGroupAdmin {
		view["joinQuestion"] = g.JoinQuestion
		view["joinAnswer"] = g.JoinAnswer
		view["joinPending"] = len(g.JoinRequests)
	}
	ok(w, view)
}

func (a *App) lookupGroup(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	no := strings.TrimSpace(r.URL.Query().Get("no"))
	if no == "" {
		fail(w, http.StatusBadRequest, "群号不能为空")
		return
	}

	a.Store.Lock()
	defer a.Store.Unlock()

	g, found := a.Store.Groups[no]
	if !found {
		fail(w, http.StatusNotFound, "群不存在")
		return
	}
	policy := joinPolicyOf(g)
	resp := map[string]any{
		"id":           g.Id,
		"name":         g.Name,
		"avatar":       g.Avatar,
		"memberCount":  len(g.Members),
		"joinPolicy":   policy,
		"joinQuestion": nil,
		"iAmMember":    groupHasMember(g, me),
	}
	if policy == "question" {
		resp["joinQuestion"] = g.JoinQuestion
	}
	ok(w, resp)
}
