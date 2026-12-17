package main

import (
	"net/http"
	"strings"
	"time"
)

type joinHitEntry struct {
	Count       int
	WindowStart Time
}

var joinHits = map[string]joinHitEntry{}
var joinFailHits = map[string]joinHitEntry{}
var joinHitsLastClean Time
var joinFailHitsLastClean Time

func findJoinRequest(g *Group, uid string) *JoinRequest {
	for i := range g.JoinRequests {
		if g.JoinRequests[i].UserId == uid {
			return &g.JoinRequests[i]
		}
	}
	return nil
}

func removeJoinRequest(g *Group, uid string) {
	out := g.JoinRequests[:0]
	for _, r := range g.JoinRequests {
		if r.UserId != uid {
			out = append(out, r)
		}
	}
	g.JoinRequests = out
}

type joinGroupReq struct {
	Note   string
	Answer string
}

func (a *App) joinGroup(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var req joinGroupReq
	_ = readJSON(r, &req)

	a.Store.Lock()

	// 每用户每小时 10 次入群申请（窗口清扫：最多每 5 分钟一次，避免每次请求全表扫描）。
	now := Now()
	if joinHitsLastClean.IsZero() || now.Sub(joinHitsLastClean.Time) > 5*time.Minute {
		for k, e := range joinHits {
			if now.Sub(e.WindowStart.Time) > time.Hour {
				delete(joinHits, k)
			}
		}
		joinHitsLastClean = now
	}
	je, jok := joinHits[me]
	inWindow := jok && now.Sub(je.WindowStart.Time) < time.Hour
	if inWindow && je.Count >= 10 {
		a.Store.Unlock()
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "加群过于频繁，请一小时后再试"})
		return
	}
	if inWindow {
		joinHits[me] = joinHitEntry{Count: je.Count + 1, WindowStart: now}
	} else {
		joinHits[me] = joinHitEntry{Count: 1, WindowStart: now}
	}

	g, found := a.Store.Groups[id]
	if !found {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "群不存在")
		return
	}
	if groupHasMember(g, me) {
		a.Store.Unlock()
		ok(w, map[string]any{"ok": true, "message": "你已是群成员"})
		return
	}
	if findJoinRequest(g, me) != nil {
		a.Store.Unlock()
		ok(w, map[string]any{"ok": true, "message": "申请已提交，等待群主审批"})
		return
	}
	policy := joinPolicyOf(g)

	if policy == "none" {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "该群不允许任何人加入")
		return
	}

	directJoin := false
	if policy == "open" {
		directJoin = true
	} else if policy == "question" {
		answer := strings.TrimSpace(req.Answer)
		key := me + "|" + id
		if joinFailHitsLastClean.IsZero() || now.Sub(joinFailHitsLastClean.Time) > 5*time.Minute {
			for k, e := range joinFailHits {
				if now.Sub(e.WindowStart.Time) > time.Hour {
					delete(joinFailHits, k)
				}
			}
			joinFailHitsLastClean = now
		}
		fe, fok := joinFailHits[key]
		fInWindow := fok && now.Sub(fe.WindowStart.Time) < time.Hour
		if fInWindow && fe.Count >= 5 {
			a.Store.Unlock()
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "尝试过于频繁，请一小时后再试"})
			return
		}
		expected := strings.TrimSpace(g.JoinAnswer)
		if !strings.EqualFold(answer, expected) {
			if fInWindow {
				joinFailHits[key] = joinHitEntry{Count: fe.Count + 1, WindowStart: fe.WindowStart}
			} else {
				joinFailHits[key] = joinHitEntry{Count: 1, WindowStart: now}
			}
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "回答错误，请重试")
			return
		}
		delete(joinFailHits, key)
		directJoin = true
	}

	if directJoin {
		if len(g.Members) >= a.GroupCfg.MaxMembers {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "群人数已达上限")
			return
		}
		g.Members = append(g.Members, GroupMember{UserId: me, Role: "member"})
		removeJoinRequest(g, me)
		a.Store.MarkDirty()
	} else {
		nick := "未知用户"
		if u, ok := a.Store.Users[me]; ok {
			nick = u.Nickname
		}
		note, _ := Clean(req.Note, 64)
		g.JoinRequests = append(g.JoinRequests, JoinRequest{
			UserId:   me,
			Nickname: nick,
			Note:     note,
			At:       now,
		})
		a.Store.MarkDirty()
		a.Store.Unlock()
		ok(w, map[string]any{"ok": true, "message": "申请已提交，等待群主/管理员审批"})
		return
	}
	a.Store.Unlock()

	a.postSystemMessage(id, a.nicknameOf(me)+" 加入了群聊")
	ok(w, map[string]any{"ok": true, "message": "已加入群聊"})
}

func (a *App) listJoinRequests(w http.ResponseWriter, r *http.Request) {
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
	actor := findMember(g, me)
	if !isGroupManager(actor) {
		notFoundPlain(w)
		return
	}

	list := []any{}
	for _, rq := range g.JoinRequests {
		if u, ok := a.Store.Users[rq.UserId]; ok && u.Banned {
			continue
		}
		list = append(list, map[string]any{
			"userId":   rq.UserId,
			"nickname": rq.Nickname,
			"note":     rq.Note,
			"at":       rq.At,
		})
	}
	ok(w, list)
}

func (a *App) acceptJoinRequest(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	target := r.PathValue("userId")

	var joined bool
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	actor := findMember(g, me)
	if !isGroupManager(actor) {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	joinUser, userFound := a.Store.Users[target]
	if !userFound || joinUser.Banned {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "该用户不存在或已被停用")
		return
	}
	if groupHasMember(g, target) {
		removeJoinRequest(g, target)
		a.Store.MarkDirty()
		a.Store.Unlock()
		ok(w, map[string]any{"ok": true, "already": true})
		return
	}
	if findJoinRequest(g, target) == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "该用户没有待审批的入群申请")
		return
	}
	if len(g.Members) >= a.GroupCfg.MaxMembers {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "群人数已达上限")
		return
	}
	g.Members = append(g.Members, GroupMember{UserId: target, Role: "member"})
	removeJoinRequest(g, target)
	a.Store.MarkDirty()
	joined = true
	a.Store.Unlock()

	if joined {
		a.postSystemMessage(id, a.nicknameOf(target)+" 加入了群聊")
	}
	ok(w, map[string]any{"ok": true})
}

type rejectJoinReq struct {
	Reason string
}

func (a *App) rejectJoinRequest(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	target := r.PathValue("userId")
	var req rejectJoinReq
	_ = readJSON(r, &req)

	var groupName string
	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	actor := findMember(g, me)
	if !isGroupManager(actor) {
		a.Store.Unlock()
		forbidPlain(w)
		return
	}
	if findJoinRequest(g, target) == nil {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "该用户没有待审批的入群申请")
		return
	}
	removeJoinRequest(g, target)
	groupName = g.Name
	a.Store.MarkDirty()
	a.Store.Unlock()

	reason, _ := Clean(req.Reason, 64)
	if strings.TrimSpace(reason) != "" {
		a.Store.Lock()
		_, exists := a.Store.Users[target]
		var convId string
		if exists {
			conv := a.Store.GetOrCreatePairConversation(me, target)
			convId = conv.Id
		}
		a.Store.Unlock()
		if exists {
			a.postSystemMessage(convId, "你申请加入「"+groupName+"」被拒绝："+reason)
		}
	}
	ok(w, map[string]any{"ok": true})
}

func (a *App) confirmNotice(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	var confirmed, total int
	var owner string
	var noticeVersion Time
	var memberIDs []string
	confirmedAt := Now()

	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	if findMember(g, me) == nil {
		a.Store.Unlock()
		notFoundPlain(w)
		return
	}
	if g.NoticeReadAt == nil {
		g.NoticeReadAt = map[string]Time{}
	}
	noticeVersion = g.NoticeUpdatedAt
	g.NoticeReadAt[me] = confirmedAt
	confirmed = 0
	for _, t := range g.NoticeReadAt {
		if !t.Before(noticeVersion.Time) {
			confirmed++
		}
	}
	total = len(g.Members)
	owner = g.OwnerId
	memberIDs = groupMemberIDs(g)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Hub.SendToUsers(memberIDs, "NoticeConfirmed", id, map[string]any{
		"userId":      me,
		"nickname":    a.nicknameOf(me),
		"confirmedAt": confirmedAt,
		"confirmed":   confirmed,
		"total":       total,
		"owner":       owner,
	})

	ok(w, map[string]any{
		"confirmed":   confirmed,
		"total":       total,
		"confirmedAt": confirmedAt,
	})
}

type updateGroupReq struct {
	Name         *string
	Notice       *string
	Muted        *bool
	Avatar       *string
	JoinPolicy   *string
	JoinQuestion *string
	JoinAnswer   *string
	MuteAll      *bool
}

func (a *App) updateGroup(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var req updateGroupReq
	_ = readJSON(r, &req)

	if req.Name != nil && len([]rune(*req.Name)) > MaxGroupName {
		fail(w, http.StatusBadRequest, "群名称过长")
		return
	}
	if req.Notice != nil && len([]rune(*req.Notice)) > MaxGroupNotice {
		fail(w, http.StatusBadRequest, "群公告过长")
		return
	}

	noticeBumped := false
	muteAllChanged := false
	var noticeVersion Time
	var memberIDs []string

	a.Store.Lock()
	g, found := a.Store.Groups[id]
	if !found {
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

	if req.Name != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if cleaned, ok := Clean(*req.Name, MaxGroupName); ok {
			g.Name = cleaned
		}
	}
	// 公告：仅群主与管理员；改动/新增 → 提升版本，旧确认自动失效。
	if req.Notice != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		cleaned, _ := Clean(*req.Notice, MaxGroupNotice)
		if cleaned != g.Notice {
			g.Notice = cleaned
			g.NoticeUpdatedAt = Now()
			noticeBumped = true
		}
	}
	if req.Muted != nil {
		if conv0, ok := a.Store.Conversations[id]; ok && conv0.Kind == "group" {
			uf := a.Store.ConvFlagsFor(conv0, me)
			uf.Muted = *req.Muted
			conv0.UserFlags[me] = uf
		}
	}
	// 群头像：仅群主/管理员，必须是经上传得到的真实 fileId。
	if req.Avatar != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		av := strings.TrimSpace(*req.Avatar)
		if av != "" {
			if !IsAvatarUrl(av) {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, "群头像需通过上传图片设置")
				return
			}
			if !IsFileId(av) {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, "群头像无效，请重新上传")
				return
			}
			meta, fok := a.Store.Files[av]
			if !fok || meta.Kind != "avatar" || meta.UploaderId != me || !a.Store.CanReadFile(meta.Id, meta.UploaderId, me) {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, "群头像文件不可用，请重新上传")
				return
			}
		}
		g.Avatar = av
	}

	if actor.Role == "owner" || actor.Role == "admin" {
		effPolicy := g.JoinPolicy
		if req.JoinPolicy != nil {
			p := *req.JoinPolicy
			if p == "open" || p == "approve" || p == "question" || p == "none" {
				effPolicy = p
			}
		}
		effQuestion := g.JoinQuestion
		if req.JoinQuestion != nil {
			if v, ok := Clean(*req.JoinQuestion, 64); ok {
				effQuestion = v
			} else {
				effQuestion = ""
			}
		}
		effAnswer := g.JoinAnswer
		if req.JoinAnswer != nil {
			if v, ok := Clean(*req.JoinAnswer, 64); ok {
				effAnswer = v
			} else {
				effAnswer = ""
			}
		}
		if effPolicy == "question" && (strings.TrimSpace(effQuestion) == "" || strings.TrimSpace(effAnswer) == "") {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "问题验证需要同时填写入群问题和标准答案")
			return
		}
	}

	if req.JoinPolicy != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		p := *req.JoinPolicy
		if p == "open" || p == "approve" || p == "question" || p == "none" {
			g.JoinPolicy = p
		} else {
			g.JoinPolicy = "approve"
		}
	}
	if req.JoinQuestion != nil || req.JoinAnswer != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if req.JoinQuestion != nil {
			v, _ := Clean(*req.JoinQuestion, 64)
			g.JoinQuestion = v
		}
		if req.JoinAnswer != nil {
			v, _ := Clean(*req.JoinAnswer, 64)
			g.JoinAnswer = v
		}
	}
	if req.MuteAll != nil {
		if !isGroupManager(actor) {
			a.Store.Unlock()
			forbidPlain(w)
			return
		}
		if g.MuteAll != *req.MuteAll {
			g.MuteAll = *req.MuteAll
			muteAllChanged = true
		}
	}

	noticeVersion = g.NoticeUpdatedAt
	memberIDs = groupMemberIDs(g)
	a.Store.MarkDirty()
	a.Store.Unlock()

	if muteAllChanged {
		text := a.nicknameOf(me) + " 关闭了全员禁言"
		if *req.MuteAll {
			text = a.nicknameOf(me) + " 开启了全员禁言"
		}
		a.postSystemMessage(id, text)
	}
	if noticeBumped {
		a.Hub.SendToUsers(memberIDs, "NoticeUpdated", id, map[string]any{
			"version": noticeVersion,
			"editor":  a.nicknameOf(me),
		})
	}

	ok(w, map[string]any{
		"gId":           id,
		"noticeVersion": noticeVersion,
		"noticeBumped":  noticeBumped,
	})
}
