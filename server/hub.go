package main

import (
	"sync"
	"time"
)

type Hub struct {
	app *App

	mu    sync.RWMutex
	conns map[string]*hubConn

	lastTyping map[string]time.Time

	pending map[string]pendingConn

	pendingByUser  map[string]int
	pendingCleanAt time.Time
}

type pendingConn struct {
	userID string
	sid    string
	at     Time
}

func NewHub(a *App) *Hub {
	return &Hub{
		app:           a,
		conns:         map[string]*hubConn{},
		lastTyping:    map[string]time.Time{},
		pending:       map[string]pendingConn{},
		pendingByUser: map[string]int{},
	}
}

func (h *Hub) SendToConnections(connIDs []string, target string, args ...any) {
	if len(connIDs) == 0 {
		return
	}
	frame := hubInvocationFrame(target, args)
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, id := range connIDs {
		if hc, ok := h.conns[id]; ok {
			hc.queue(frame)
		}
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
