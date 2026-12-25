package main

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

type sendMessageReq struct {
	ConversationId string
	Type           string
	Content        string
	ImageId        *string
	VoiceSeconds   *int
	FileName       *string
	FileSize       *int64
	StickerEmoji   *string
	QuoteJson      *string
	ForwardJson    *string
	PatTarget      *string
	ClientMsgId    *string
}

func registerMessageRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/messages/{conversationId}", a.handleMessageHistory)
	mux.HandleFunc("POST /api/messages", a.handleSendMessage)
	mux.HandleFunc("DELETE /api/messages/{id}", a.handleDeleteMessage)
	mux.HandleFunc("POST /api/messages/{id}/recall", a.handleRecallMessage)
}

func notFound(w http.ResponseWriter) { w.WriteHeader(http.StatusNotFound) }

func forbidden(w http.ResponseWriter) { w.WriteHeader(http.StatusForbidden) }

func copyMessage(m *Message) Message {
	return Message{
		Id:             m.Id,
		ConversationId: m.ConversationId,
		SenderId:       m.SenderId,
		Type:           m.Type,
		Content:        m.Content,
		ImageId:        m.ImageId,
		VoiceSeconds:   m.VoiceSeconds,
		FileName:       m.FileName,
		FileSize:       m.FileSize,
		StickerEmoji:   m.StickerEmoji,
		QuoteJson:      m.QuoteJson,
		ForwardJson:    m.ForwardJson,
		ForwardFileIds: m.ForwardFileIds,
		Pat:            m.Pat,
		PatTarget:      m.PatTarget,
		ClientMsgId:    m.ClientMsgId,
		Publisher:      m.Publisher,
		TargetUserId:   m.TargetUserId,
		Recalled:       m.Recalled,
		CreatedAt:      m.CreatedAt,
	}
}

func (a *App) handleMessageHistory(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	convId := r.PathValue("conversationId")
	beforeId := strings.TrimSpace(r.URL.Query().Get("beforeId"))
	count := 30
	if v := strings.TrimSpace(r.URL.Query().Get("count")); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			count = n
		}
	}
	take := count
	if take < 1 {
		take = 1
	}
	if take > 100 {
		take = 100
	}

	// 高频繁忙接口：只在锁内取快照，JSON 序列化与网络写放到锁外，避免慢客户端拖住全局存储锁。
	s := a.Store
	if convId == systemNoticeConvID {
		s.Lock()
	} else {
		s.RLock()
	}
	if !s.CanAccessConversation(convId, me) {
		if convId == systemNoticeConvID {
			s.Unlock()
		} else {
			s.RUnlock()
		}
		notFound(w)
		return
	}
	if convId == systemNoticeConvID {
		s.EnsureSystemConversationLocked()
	}
	list := s.MessagesOf(convId)
	if convId == systemNoticeConvID {
		visible := make([]*Message, 0, len(list))
		for _, m := range list {
			if !m.Recalled && messageVisibleToUser(m, me) {
				visible = append(visible, m)
			}
		}
		list = visible
	}

	var watermark Time
	if conv0, ok := s.Conversations[convId]; ok && (conv0.Kind == "private" || conv0.Kind == "system") {
		watermark = s.ConvFlagsFor(conv0, me).ClearBeforeAt
	}

	snapshot := func(src []*Message) []Message {
		out := make([]Message, 0, len(src))
		for _, m := range src {
			if convId == systemNoticeConvID && m.Recalled {
				continue
			}
			if !watermark.IsZero() && !m.CreatedAt.After(watermark.Time) {
				continue
			}
			out = append(out, copyMessage(m))
		}
		return out
	}

	var out []Message
	if beforeId == "" {
		tail := take
		if tail > len(list) {
			tail = len(list)
		}
		out = snapshot(list[len(list)-tail:])
	} else {
		// 游标定位：优先按消息指针/Id 精确定位（时间戳同精度重复时不至于分页错位），找不到再按时间兜底。
		before := s.GetMessageById(beforeId)
		if before == nil || before.ConversationId != convId || !messageVisibleToUser(before, me) {
			out = []Message{}
		} else {
			idx := -1
			for i := len(list) - 1; i >= 0; i-- {
				if list[i] == before {
					idx = i
					break
				}
			}
			if idx < 0 {
				for i := len(list) - 1; i >= 0; i-- {
					if list[i].CreatedAt.Time.Equal(before.CreatedAt.Time) {
						idx = i
						break
					}
				}
			}
			if idx < 0 {
				out = []Message{}
			} else {
				start := idx - take
				if start < 0 {
					start = 0
				}
				out = snapshot(list[start:idx])
			}
		}
	}
	if convId == systemNoticeConvID {
		s.Unlock()
	} else {
		s.RUnlock()
	}
	ok(w, out)
}

func (a *App) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req sendMessageReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}

	var floodRetry int
	if a.FloodRL.IsOverLimit(me, a.Sec.FloodMessagesPerMinute, &floodRetry) {
		a.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "flood-denied",
			"user":   me,
			"ip":     clientIP(r),
			"path":   req.ConversationId,
			"limit":  maxInt(1, a.Sec.FloodMessagesPerMinute),
		})
		w.Header().Set("Retry-After", strconv.Itoa(floodRetry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "消息过于频繁，请稍后再试"})
		return
	}

	msgType := strings.TrimSpace(req.Type)
	if msgType == "" {
		msgType = "text"
	}
	if !isMessageType(msgType) {
		fail(w, http.StatusBadRequest, fmt.Sprintf("不支持的消息类型 %s", msgType))
		return
	}
	f := a.Sec.Features()
	if (msgType == "image" || msgType == "file") && !f.EnableFileTransfer {
		fail(w, http.StatusForbidden, "管理员已关闭文件传输")
		return
	}
	if msgType == "voice" && (!f.EnableVoice || !f.EnableFileTransfer) {
		fail(w, http.StatusForbidden, "管理员已关闭语音消息")
		return
	}
	// system 消息只能由服务端 SystemMessages.Post 生成（Sender=system），客户端不得伪造系统提示。
	if msgType == "system" {
		fail(w, http.StatusBadRequest, "不支持的消息类型")
		return
	}

	var patRetry int
	if msgType == "pat" && a.ActionRL.IsOverLimit("pat-user", me, 6, time.Minute, &patRetry) {
		a.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "pat-flood-denied",
			"user":   me,
			"ip":     clientIP(r),
			"conv":   req.ConversationId,
		})
		w.Header().Set("Retry-After", strconv.Itoa(patRetry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      fmt.Sprintf("拍得太频繁了，%d 秒后再试", patRetry),
			"retryAfter": patRetry,
		})
		return
	}

	if len(req.Content) > MaxMessageText {
		fail(w, http.StatusBadRequest, fmt.Sprintf("消息过长（上限 %d 字）", MaxMessageText))
		return
	}
	if req.QuoteJson != nil && len(*req.QuoteJson) > MaxSignatureField {
		fail(w, http.StatusBadRequest, "引用内容过长")
		return
	}
	if req.StickerEmoji != nil && len(*req.StickerEmoji) > MaxSticker {
		fail(w, http.StatusBadRequest, "表情内容不合法")
		return
	}

	// 带附件的消息必须引用服务端已存的 fileId（不接受用户传路径）。附件 id 只对「带附件」的类型生效；非附件类型直接丢弃 imageId，避免越权登记文件引用。
	var imageId *string
	if msgType == "image" || msgType == "voice" || msgType == "file" {
		if req.ImageId == nil || !IsFileId(*req.ImageId) {
			fail(w, http.StatusBadRequest, "附件无效，请先上传")
			return
		}
		imageId = req.ImageId
	}
	if msgType == "voice" && req.VoiceSeconds != nil && (*req.VoiceSeconds < 0 || *req.VoiceSeconds > MaxVoiceSeconds) {
		fail(w, http.StatusBadRequest, "语音时长不合法")
		return
	}

	var fileName *string
	if msgType == "file" {
		rawName := ""
		if req.FileName != nil {
			rawName = *req.FileName
		}
		nf, ok := CleanFileName(rawName, MaxFileName)
		if !ok {
			fail(w, http.StatusBadRequest, "文件名不合法")
			return
		}
		fileName = &nf
	}

	var content string
	if msgType == "text" || msgType == "quote" {
		content = a.Sw.Filter(SanitizeMessage(req.Content))
	} else {
		content = StripHtml(req.Content)
	}

	// 引用 JSON 解析（重操作放全局锁外先做，锁内只保留轻量 keep 判定 + ToJson）。
	var parsedQuote *QuoteInfo
	if req.QuoteJson != nil && strings.TrimSpace(*req.QuoteJson) != "" {
		parsedQuote = ParseQuote(*req.QuoteJson)
	}

	var forwardJson, forwardFileIds *string
	if msgType == "forward" {
		raw, ok := ParseForwardJson(strOrDefault(req.ForwardJson))
		if !ok {
			fail(w, http.StatusBadRequest, "转发内容无效或超过上限（50 条）")
			return
		}
		forwardJson = &raw
		fids := map[string]bool{}
		var fdoc struct {
			Msgs []map[string]any `json:"msgs"`
		}
		if json.Unmarshal([]byte(raw), &fdoc) == nil {
			for _, m := range fdoc.Msgs {
				if v, ok := m["i"].(string); ok && v != "" {
					fids[v] = true
				}
			}
		}
		if len(fids) > 0 {
			ids := make([]string, 0, len(fids))
			for k := range fids {
				ids = append(ids, k)
			}
			sort.Strings(ids)
			joined := strings.Join(ids, ",")
			forwardFileIds = &joined
		}
	}

	a.Store.Lock()

	if !a.Store.CanAccessConversation(req.ConversationId, me) {
		a.Store.Unlock()
		notFound(w)
		return
	}
	conv, found := a.Store.Conversations[req.ConversationId]
	if !found {
		a.Store.Unlock()
		notFound(w)
		return
	}

	// 系统通知为只读会话（禁言中）：任何用户都不能向其发送消息（含文字/引用/拍一拍/转发等）
	if conv.Kind == "system" {
		a.Store.Unlock()
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "系统通知禁言中，无法发送消息"})
		return
	}
	if conv.Kind == "group" && !f.EnableGroups {
		a.Store.Unlock()
		fail(w, http.StatusForbidden, "管理员已关闭群聊功能")
		return
	}

	// 附件归属校验：引用的 fileId 必须真实存在，且是「自己上传的」或「已被自己可访问的会话引用过」。
	if msgType == "image" || msgType == "voice" || msgType == "file" {
		fmeta, ok := a.Store.Files[*imageId]
		if !ok {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "附件不存在，请重新上传")
			return
		}
		if !a.Store.CanReadFile(*imageId, fmeta.UploaderId, me) {
			a.Store.Unlock()
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "无权使用该附件"})
			return
		}
	}

	if forwardFileIds != nil {
		for _, fid := range strings.Split(*forwardFileIds, ",") {
			if fid == "" {
				continue
			}
			ffm, ok := a.Store.Files[fid]
			if !ok {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, "转发内容包含无效附件，请重新选择")
				return
			}
			if !a.Store.CanReadFile(fid, ffm.UploaderId, me) {
				a.Store.Unlock()
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "转发内容包含你无权访问的附件"})
				return
			}
		}
	}

	if conv.Kind == "private" {
		other := ""
		for _, m := range conv.Members {
			if m != me {
				other = m
				break
			}
		}
		if other != "" {
			if !a.Store.IsContact(me, other) {
				a.Store.Unlock()
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "对方已删除好友，无法发送消息。"})
				return
			}
			if a.Store.IsBlocked(me, other) {
				a.Store.Unlock()
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "你已拉黑对方，无法发送消息。"})
				return
			}
			if a.Store.IsBlocked(other, me) {
				a.Store.Unlock()
				writeJSON(w, http.StatusForbidden, map[string]any{"error": "消息已发出，但被对方拒收了。"})
				return
			}
		}
	}

	// 群禁言拦截（QQ 式）：全员禁言时普通成员不可发言（群主/管理员不受限）；个人禁言分「永久（Muted）」与「限时（MutedUntil，到期自动解除）」。
	if conv.Kind == "group" {
		if g, ok := a.Store.Groups[conv.MemberId]; ok {
			var actor *GroupMember
			for i := range g.Members {
				if g.Members[i].UserId == me {
					actor = &g.Members[i]
					break
				}
			}
			if actor != nil {
				if g.MuteAll && !isGroupManager(actor) {
					a.Store.Unlock()
					writeJSON(w, http.StatusForbidden, map[string]any{"error": "全员禁言中，仅群主/管理员可以发言"})
					return
				}
				if actor.Muted {
					a.Store.Unlock()
					writeJSON(w, http.StatusForbidden, map[string]any{"error": "你已被禁言"})
					return
				}
				if actor.MutedUntil != nil && actor.MutedUntil.After(Now().Time) {
					mins := int(math.Ceil(actor.MutedUntil.Sub(Now().Time).Minutes()))
					a.Store.Unlock()
					writeJSON(w, http.StatusForbidden, map[string]any{
						"error": fmt.Sprintf("你已被禁言，剩余 %d 分钟", mins),
					})
					return
				}
			}
		}
	}

	// 拍一拍（pat）：群聊对象必须是该群成员；私聊对象必须是会话对方。
	var patTarget *string
	if msgType == "pat" {
		target := strings.TrimSpace(strOrDefault(req.PatTarget))
		if target == "" || target == me {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "拍一拍对象不合法")
			return
		}
		if conv.Kind == "group" {
			g, ok := a.Store.Groups[conv.MemberId]
			if !ok || !groupHasMember(g, target) {
				a.Store.Unlock()
				fail(w, http.StatusBadRequest, "只能拍群成员")
				return
			}
		} else if !containsStr(conv.Members, target) {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "只能拍对方")
			return
		}
		patTarget = &target

		// 第二闸：同一对「发送者 → 目标」30 秒冷却（按双方关系计数，群聊连拍多个成员不会互相挤掉额度）。
		var pairRetry int
		if a.ActionRL.IsInCooldown("pat-pair", me+">"+target, 30*time.Second, &pairRetry) {
			a.Store.Unlock()
			w.Header().Set("Retry-After", strconv.Itoa(pairRetry))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error":      fmt.Sprintf("刚拍过 TA，%d 秒后再试", pairRetry),
				"retryAfter": pairRetry,
			})
			return
		}
	}

	if msgType == "poll" {
		if conv.Kind != "group" {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "投票仅在群聊中可用")
			return
		}
		if strings.TrimSpace(req.Content) == "" || len(req.Content) > 40 {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "投票不存在")
			return
		}
		g, ok := a.Store.Groups[conv.MemberId]
		if !ok || !pollExists(g, req.Content) {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "投票不存在")
			return
		}
		content = req.Content
	}

	if msgType == "forward" {
		content = "[聊天记录]"
	}

	// 引用（quoteJson）：允许引用自己发的消息以及任意类型的消息（图片/文件/语音/表情等），仅保留 ParseQuote 的 HTML 清理与长度截断，防止注入与超长文本。
	var quoteJson *string
	if parsedQuote != nil {
		qj := parsedQuote.ToJson()
		quoteJson = &qj
	}

	clientMsgId := ""
	if req.ClientMsgId != nil && *req.ClientMsgId != "" && len(*req.ClientMsgId) <= 40 {
		clientMsgId = *req.ClientMsgId
	}

	msg := &Message{
		Id:             newID(),
		ConversationId: req.ConversationId,
		SenderId:       me,
		Type:           msgType,
		Content:        content,
		ImageId:        imageId,
		VoiceSeconds:   voiceSecondsOf(msgType, req.VoiceSeconds),
		FileName:       fileName,
		FileSize:       fileSizeOf(req.FileSize),
		StickerEmoji:   stickerEmojiOf(msgType, req.StickerEmoji),
		Pat:            msgType == "pat",
		PatTarget:      patTarget,
		QuoteJson:      quoteJson,
		ForwardJson:    forwardJson,
		ForwardFileIds: forwardFileIds,
		ClientMsgId:    strPtrOrNil(clientMsgId),
		CreatedAt:      Now(),
	}

	if msg.ClientMsgId != nil && *msg.ClientMsgId != "" {
		var dup *Message
		list := a.Store.MessagesOf(msg.ConversationId)
		// 幂等去重只回看最近 300 条：弱网重试一定发生在最近消息里，避免大群每条消息都全量扫描整个会话历史（O(n²) 热点）。
		from := len(list) - 300
		if from < 0 {
			from = 0
		}
		for i := len(list) - 1; i >= from; i-- {
			m := list[i]
			if m.SenderId == me && m.ClientMsgId != nil && *m.ClientMsgId == *msg.ClientMsgId {
				dup = m
				break
			}
		}
		if dup != nil {
			a.Store.Unlock()
			ok(w, copyMessage(dup))
			return
		}
	}

	a.Store.Messages = append(a.Store.Messages, msg)
	a.Store.MsgIndexAdd(msg)
	a.Store.markMsgUpsertLocked(msg)
	a.Store.OnNewMessage(msg)
	conv.LastAt = &msg.CreatedAt
	msgCopy := copyMessage(msg) // 锁内快照，避免广播序列化与并发撤回/编辑竞争
	a.Store.MarkDirtyOf("messages", "conversations")
	a.Store.Unlock()

	// 广播必须在解锁后进行：Hub 回调会再取在线连接，Store 锁非重入，锁内广播会死锁。
	a.Hub.BroadcastMessage(&msgCopy)
	ok(w, msgCopy)
}

func (a *App) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()
	msg := a.Store.GetMessageById(id)
	if msg == nil {
		a.Store.Unlock()
		notFound(w)
		return
	}
	if msg.SenderId != me {
		a.Store.Unlock()
		forbidden(w)
		return
	}
	if !a.Store.CanAccessConversation(msg.ConversationId, me) {
		a.Store.Unlock()
		notFound(w)
		return
	}
	convId := msg.ConversationId
	// 已撤回的消息在撤回时已扣过未读；再删墓碑不能二次 -1。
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
	a.Store.Unlock()

	if conns := a.memberConnections(convId); len(conns) > 0 {
		a.Hub.SendToConnections(conns, "MessageDeleted", convId, id)
	}
	writeJSON(w, http.StatusOK, nil)
}

func (a *App) handleRecallMessage(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")

	a.Store.Lock()

	msg := a.Store.GetMessageById(id)
	if msg == nil {
		a.Store.Unlock()
		notFound(w)
		return
	}
	if msg.SenderId != me {
		a.Store.Unlock()
		forbidden(w)
		return
	}
	if !a.Store.CanAccessConversation(msg.ConversationId, me) {
		a.Store.Unlock()
		notFound(w)
		return
	}
	if Now().Sub(msg.CreatedAt.Time) > 2*time.Minute {
		a.Store.Unlock()
		fail(w, http.StatusConflict, "超过 2 分钟无法撤回")
		return
	}
	if msg.Recalled {
		a.Store.Unlock()
		ok(w, copyMessage(msg))
		return
	}
	a.Store.OnMessageUncounted(msg)
	msg.Recalled = true
	// 撤回必须彻底清空所有内容与元数据：正文、引用、转发、附件 id、文件名、语音时长、表情、拍一拍等。否则历史接口/实时广播仍会把引用内容、转发内容、附件 id 等泄露给会话成员。
	msg.Content = ""
	msg.ImageId = nil
	msg.VoiceSeconds = nil
	msg.FileName = nil
	msg.FileSize = nil
	msg.StickerEmoji = nil
	msg.QuoteJson = nil
	msg.ForwardJson = nil
	msg.ForwardFileIds = nil
	msg.Pat = false
	msg.PatTarget = nil
	msg.ClientMsgId = nil
	a.Store.RebuildFileRefsForConversationLocked(msg.ConversationId)
	a.Store.markMsgUpsertLocked(msg)
	msgCopy := copyMessage(msg) // 锁内快照，广播/响应序列化不再读共享指针
	a.Store.MarkDirtyOf("messages", "conversations") // 撤回/清空必须落盘：否则服务一重启，撤回的消息带着原文复活。
	a.Store.Unlock()

	a.Hub.BroadcastMessage(&msgCopy)
	ok(w, msgCopy)
}

func strOrDefault(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func strPtrOrNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func voiceSecondsOf(msgType string, v *int) *int {
	if msgType == "voice" {
		return v
	}
	return nil
}

func fileSizeOf(v *int64) *int64 {
	if v != nil && *v >= 0 {
		return v
	}
	return nil
}

func stickerEmojiOf(msgType string, v *string) *string {
	if msgType == "sticker" {
		return v
	}
	return nil
}

func pollExists(g *Group, pollId string) bool {
	if g == nil {
		return false
	}
	for _, p := range g.Polls {
		if p.Id == pollId {
			return true
		}
	}
	return false
}

func (a *App) memberConnections(convId string) []string {
	s := a.Store
	s.RLock()
	defer s.RUnlock()
	conv, ok := s.Conversations[convId]
	var memberIds []string
	isSystem := ok && conv.Kind == "system"
	if ok && !isSystem {
		if conv.Kind == "private" {
			memberIds = append(memberIds, conv.Members...)
		} else if g, gok := s.Groups[conv.MemberId]; gok {
			for _, m := range g.Members {
				memberIds = append(memberIds, m.UserId)
			}
		}
	}
	var conns []string
	if isSystem {
		conns = make([]string, 0, len(s.Connections))
		for id := range s.Connections {
			conns = append(conns, id)
		}
		return conns
	}
	for _, uid := range memberIds {
		for id := range s.connByUser[uid] {
			if _, alive := s.Connections[id]; alive {
				conns = append(conns, id)
			}
		}
	}
	return conns
}
