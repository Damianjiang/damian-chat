package main

import (
	"sync"
	"time"
)

type hubBroadcast struct {
	connIDs []string
	frame   []byte
}

type Hub struct {
	app *App

	mu    sync.RWMutex
	conns map[string]*hubConn

	lastTyping map[string]time.Time

	pending map[string]pendingConn

	pendingByUser  map[string]int
	pendingCleanAt time.Time

	// 单个有序广播 worker：发送方 HTTP 响应不再等待所有接收端投递完成，
	// 同时保证同一进程内广播按提交顺序到达，避免并发 handler 造成消息乱序。
	broadcast chan hubBroadcast
}

type pendingConn struct {
	userID string
	sid    string
	at     Time
}

func NewHub(a *App) *Hub {
	h := &Hub{
		app:           a,
		conns:         map[string]*hubConn{},
		lastTyping:    map[string]time.Time{},
		pending:       map[string]pendingConn{},
		pendingByUser: map[string]int{},
		broadcast:     make(chan hubBroadcast, 512),
	}
	// 长连接不会重新走 HTTP 鉴权中间件：定期核对会话，令牌过期/被踢/封禁后立即断开，
	// 防止失效会话继续接收消息广播与在线状态。
	go h.sessionGuardLoop()
	go h.broadcastLoop()
	return h
}

func (h *Hub) broadcastLoop() {
	for job := range h.broadcast {
		h.deliverToConnections(job.connIDs, job.frame)
	}
}

// connSessionValid 校验一个实时连接背后的登录会话是否仍然有效。
func (h *Hub) connSessionValid(userID, sid string) bool {
	if userID == "" || sid == "" {
		return false
	}
	s := h.app.Store
	s.RLock()
	defer s.RUnlock()
	u, ok := s.Users[userID]
	if !ok || u == nil || u.Banned {
		return false
	}
	return s.SessionActive(userID, sid)
}

func (h *Hub) sessionGuardLoop() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		type item struct{ id, uid, sid string }
		h.mu.RLock()
		items := make([]item, 0, len(h.conns))
		for id, hc := range h.conns {
			items = append(items, item{id: id, uid: hc.userID, sid: hc.sid})
		}
		h.mu.RUnlock()
		var stale []string
		for _, it := range items {
			if !h.connSessionValid(it.uid, it.sid) {
				stale = append(stale, it.id)
			}
		}
		if len(stale) > 0 {
			h.AbortConnections(stale, "ForceLogout", "*")
		}
	}
}

// SendToConnections 提交有序广播任务后立即返回，发送方不必等接收端全部写完。
// 队列满时退化为同步投递：宁可让当前请求稍慢，也不丢失消息。
func (h *Hub) SendToConnections(connIDs []string, target string, args ...any) {
	if len(connIDs) == 0 {
		return
	}
	frame := hubInvocationFrame(target, args)
	job := hubBroadcast{connIDs: append([]string(nil), connIDs...), frame: frame}
	select {
	case h.broadcast <- job:
		return
	default:
	}
	h.deliverToConnections(job.connIDs, job.frame)
}

// deliverToConnections 先在锁内收集连接指针，再在锁外投递，避免慢连接阻塞 Hub 的其它操作。
func (h *Hub) deliverToConnections(connIDs []string, frame []byte) {
	h.mu.RLock()
	seen := make(map[string]bool, len(connIDs))
	targets := make([]*hubConn, 0, len(connIDs))
	for _, id := range connIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if hc, ok := h.conns[id]; ok {
			targets = append(targets, hc)
		}
	}
	h.mu.RUnlock()
	deliverFrames(targets, frame)
}

// deliverFrames 对整批连接设置统一截止时间：任一连接积压过久就断开它让客户端重连补拉，
// 绝不静默丢弃消息，也不让单条广播无限拖慢 HTTP 响应。
func deliverFrames(targets []*hubConn, frame []byte) {
	deadline := time.Now().Add(300 * time.Millisecond)
	for _, hc := range targets {
		wait := time.Until(deadline)
		if wait <= 0 {
			hc.close()
			continue
		}
		timer := time.NewTimer(wait)
		select {
		case hc.send <- frame:
		case <-hc.done:
		case <-timer.C:
			hc.close()
		}
		timer.Stop()
	}
}

func (h *Hub) SendToUserConnections(userID string, target string, args ...any) {
	if userID == "" {
		return
	}
	h.SendToConnections(h.app.Store.ConnectionsOf(userID), target, args...)
}

func (h *Hub) SendToUsers(userIDs []string, target string, args ...any) {
	if len(userIDs) == 0 {
		return
	}
	seen := map[string]bool{}
	var ids []string
	for _, uid := range userIDs {
		if uid == "" {
			continue
		}
		for _, id := range h.app.Store.ConnectionsOf(uid) {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	h.SendToConnections(ids, target, args...)
}

func (h *Hub) AbortConnections(connIDs []string, target string, args ...any) {
	frame := hubInvocationFrame(target, args)
	for _, id := range connIDs {
		if id == "" {
			continue
		}
		hc := h.connByID(id)
		if hc != nil {
			_ = hc.writeFrame(wsText, frame)
			h.closeConnection(id)
		}
		h.app.Store.MarkDisconnected(id)
	}
}

func (h *Hub) BroadcastMessage(msg *Message) {
	if msg == nil {
		return
	}
	h.SendToConnections(h.app.memberConnections(msg.ConversationId), "NewMessage", msg)
}

func (h *Hub) BroadcastPoll(conversationID string, poll any) {
	h.SendToConnections(h.app.memberConnections(conversationID), "PollUpdated", conversationID, poll)
}

func (h *Hub) BroadcastSolitaire(conversationID string, solitaire any) {
	h.SendToConnections(h.app.memberConnections(conversationID), "SolitaireUpdated", conversationID, solitaire)
}

func (h *Hub) BroadcastRead(conversationID, userID string) {
	h.SendToConnections(h.app.Store.ConnectionsOf(userID), "MarkRead", conversationID, userID)
}
