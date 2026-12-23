package main

import (
	"net/http"
	"strings"
)

/*
 * 系统通知（全体用户的只读内置会话）
 *
 * 设计：
 *   - 会话 id 固定为 systemNoticeConvID，Kind = "system"；任何已登录用户都可访问，
 *     无需写入 Members（每个用户天然可见）。
 *   - 通知消息由管理员在后台发布，SenderId = "system"、Type = "text"，保存在普通消息表里，
 *     复用历史消息分页、已读、未读计数、清空水位、实时广播等现有链路。
 *   - 该会话只读：普通用户不能发消息、不能撤回/删除通知、不能设置免打扰（Muted）或折叠（Folded）；
 *     可从首页会话列表移除（UserFlags.Hidden，仅影响首页列表，通讯录入口永久保留），
 *     管理员发布新通知时自动恢复首页显示。
 *   - 清理旧消息（PruneOldMessages）不会清理系统通知。
 */

const (
	systemNoticeConvID   = "sys-notifications"
	systemNoticeSenderID = "system"
)

func (s *DataStore) EnsureSystemConversationLocked() *Conversation {
	conv := s.Conversations[systemNoticeConvID]
	changed := false
	if conv == nil {
		conv = newConversation(systemNoticeConvID)
		conv.Kind = "system"
		s.Conversations[systemNoticeConvID] = conv
		changed = true
	}
	if conv.Kind != "system" {
		conv.Kind = "system"
		changed = true
	}
	if conv.Muted {
		conv.Muted = false
		changed = true
	}
	if conv.Folded {
		conv.Folded = false
		changed = true
	}
	if conv.Pinned {
		conv.Pinned = false
		changed = true
	}
	if len(conv.Members) > 0 {
		conv.Members = []string{}
		changed = true
	}
	if conv.UserFlags == nil {
		conv.UserFlags = map[string]UserConvFlags{}
		changed = true
	}
	if conv.ReadMarks == nil {
		conv.ReadMarks = map[string]Time{}
		changed = true
	}
	if conv.UnreadCounts == nil {
		conv.UnreadCounts = map[string]int{}
		changed = true
	}
	if changed {
		s.MarkDirty()
	}
	return conv
}

func messageVisibleToUser(m *Message, userID string) bool {
	if m == nil {
		return false
	}
	if m.ConversationId == systemNoticeConvID && m.TargetUserId != "" && m.TargetUserId != userID {
		return false
	}
	return true
}

func (a *App) handleAdminNoticesList(w http.ResponseWriter, r *http.Request) {
	a.Store.Lock()
	msgs := append([]*Message(nil), a.Store.MessagesOf(systemNoticeConvID)...)
	a.Store.Unlock()

	limit := queryInt(r, "limit", 200)
	n := clampInt(limit, 1, 500)
	if n > len(msgs) {
		n = len(msgs)
	}
	rows := make([]map[string]any, 0, n)
	for i := len(msgs) - 1; i >= 0 && len(rows) < n; i-- {
		m := msgs[i]
		if m.TargetUserId != "" {
			continue
		}
		rows = append(rows, map[string]any{
			"id":        m.Id,
			"content":   m.Content,
			"publisher": m.Publisher,
			"recalled":  m.Recalled,
			"ts":        feedbackTS(m.CreatedAt),
			"createdAt": m.CreatedAt,
		})
	}
	ok(w, map[string]any{"count": len(rows), "items": rows})
}

func (a *App) handleAdminNoticeCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content string `json:"content"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	content, msgErr := normalizeNoticeContent(req.Content)
	if msgErr != "" {
		fail(w, http.StatusBadRequest, msgErr)
		return
	}

	publisher := ""
	if acc := currentAdmin(r); acc != nil {
		if strings.TrimSpace(acc.Nickname) != "" {
			publisher = acc.Nickname
		} else {
			publisher = acc.Username
		}
	}

	now := Now()
	msg := &Message{
		Id:             newID(),
		ConversationId: systemNoticeConvID,
		SenderId:       systemNoticeSenderID,
		Type:           "text",
		Content:        content,
		Publisher:      publisher,
		CreatedAt:      now,
	}

	a.Store.Lock()
	conv := a.Store.EnsureSystemConversationLocked()
	a.Store.Messages = append(a.Store.Messages, msg)
	a.Store.MsgIndexAdd(msg)
	a.Store.markMsgUpsertLocked(msg)
	a.Store.OnNewMessage(msg)
	conv.LastAt = &now
	for uid, f := range conv.UserFlags {
		f.Hidden = false
		f.Muted = false
		f.Folded = false
		conv.UserFlags[uid] = f
	}
	a.Store.MarkDirty()
	a.Store.Unlock()
	a.Store.SaveNow()

	a.Hub.BroadcastMessage(msg)
	ok(w, map[string]any{"ok": true, "message": copyMessage(msg)})
}

func refreshSystemNoticeLastAtLocked(conv *Conversation, msgs []*Message) {
	for i := len(msgs) - 1; i >= 0; i-- {
		if !msgs[i].Recalled {
			t := msgs[i].CreatedAt
			conv.LastAt = &t
			return
		}
	}
	conv.LastAt = nil
}

func normalizeNoticeContent(raw string) (string, string) {
	content := strings.TrimSpace(SanitizeMessage(raw))
	if content == "" {
		return "", "通知内容不能为空"
	}
	if len([]rune(content)) > MaxMessageText {
		return "", "通知内容过长（上限 2000 字）"
	}
	return content, ""
}

func (a *App) handleAdminNoticeUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Content string `json:"content"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	content, msgErr := normalizeNoticeContent(req.Content)
	if msgErr != "" {
		fail(w, http.StatusBadRequest, msgErr)
		return
	}

	a.Store.Lock()
	msg := a.Store.GetMessageById(id)
	if msg == nil || msg.ConversationId != systemNoticeConvID {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "通知不存在")
		return
	}
	if msg.Recalled {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "已撤回的通知不可修改")
		return
	}
	msg.Content = content
	if acc := currentAdmin(r); acc != nil {
		if strings.TrimSpace(acc.Nickname) != "" {
			msg.Publisher = acc.Nickname
		} else {
			msg.Publisher = acc.Username
		}
	}
	a.Store.markMsgUpsertLocked(msg)
	updated := copyMessage(msg)
	a.Store.MarkDirty()
	a.Store.Unlock()
	a.Store.SaveNow()

	if conns := a.memberConnections(systemNoticeConvID); len(conns) > 0 {
		a.Hub.SendToConnections(conns, "SystemNoticeUpdated", updated)
	}
	ok(w, map[string]any{"ok": true, "message": updated})
}

func (a *App) handleAdminNoticeRecall(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.Store.Lock()
	msg := a.Store.GetMessageById(id)
	if msg == nil || msg.ConversationId != systemNoticeConvID {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "通知不存在")
		return
	}
	if msg.Recalled {
		a.Store.Unlock()
		ok(w, map[string]any{"ok": true})
		return
	}
	a.Store.OnMessageUncounted(msg)
	msg.Recalled = true
	a.Store.markMsgUpsertLocked(msg)
	conv := a.Store.EnsureSystemConversationLocked()
	refreshSystemNoticeLastAtLocked(conv, a.Store.MessagesOf(systemNoticeConvID))
	a.Store.MarkDirty()
	a.Store.Unlock()
	a.Store.SaveNow()

	if conns := a.memberConnections(systemNoticeConvID); len(conns) > 0 {
		a.Hub.SendToConnections(conns, "MessageDeleted", systemNoticeConvID, id)
	}
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleAdminNoticeDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	a.Store.Lock()
	msg := a.Store.GetMessageById(id)
	if msg == nil || msg.ConversationId != systemNoticeConvID {
		a.Store.Unlock()
		fail(w, http.StatusNotFound, "通知不存在")
		return
	}
	if !msg.Recalled {
		a.Store.OnMessageUncounted(msg)
	}
	kept := a.Store.Messages[:0]
	for _, x := range a.Store.Messages {
		if x != msg {
			kept = append(kept, x)
		}
	}
	a.Store.Messages = kept
	a.Store.MsgIndexRemove(msg)
	a.Store.markMsgRemoveLocked(id)
	conv := a.Store.EnsureSystemConversationLocked()
	refreshSystemNoticeLastAtLocked(conv, a.Store.MessagesOf(systemNoticeConvID))
	a.Store.MarkDirty()
	a.Store.Unlock()
	a.Store.SaveNow()

	if conns := a.memberConnections(systemNoticeConvID); len(conns) > 0 {
		a.Hub.SendToConnections(conns, "MessageDeleted", systemNoticeConvID, id)
	}
	ok(w, map[string]any{"ok": true})
}
