package main

import (
	"bufio"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	hubMsgInvocation       = 1
	hubMsgStreamItem       = 2
	hubMsgCompletion       = 3
	hubMsgStreamInvocation = 4
	hubMsgCancelInvocation = 5
	hubMsgPing             = 6
	hubMsgClose            = 7
	hubMsgAck              = 8
	hubMsgSequence         = 9
)

const (
	wsContinuation = 0
	wsText         = 1
	wsBinary       = 2
	wsClose        = 8
	wsPing         = 9
	wsPong         = 10
)

const (
	hubPingInterval   = 15 * time.Second
	hubPendingTTL     = 5 * time.Minute
	hubTypingInterval = 2 * time.Second
	hubMaxPending     = 20000
	hubMaxPendingUser = 64
)

const (
	wsMaxFrameBytes   = 1 << 20
	wsMaxMessageBytes = 1 << 20
	wsReadTimeout     = 5 * time.Minute
	wsWriteTimeout    = 10 * time.Second
)

type hubConn struct {
	id     string
	userID string
	sid    string
	conn   net.Conn
	send   chan []byte
	done   chan struct{}
	once   sync.Once
	// writeMu 串行化所有写帧（writeLoop、readLoop 的 Pong/Close、踢下线事件可能并发写同一连接）。
	writeMu sync.Mutex
}

func (hc *hubConn) writeFrame(opcode int, payload []byte) error {
	hc.writeMu.Lock()
	defer hc.writeMu.Unlock()
	_ = hc.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	return writeWSFrame(hc.conn, payload, opcode)
}

func (hc *hubConn) queue(frame []byte) {
	select {
	case hc.send <- frame:
	default:
	}
}

func (hc *hubConn) close() {
	hc.once.Do(func() {
		close(hc.done)
		_ = hc.conn.Close()
	})
}

func (h *Hub) connByID(id string) *hubConn {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.conns[id]
}

func (h *Hub) closeConnection(id string) {
	h.mu.Lock()
	hc, ok := h.conns[id]
	if ok {
		delete(h.conns, id)
	}
	h.mu.Unlock()
	if ok {
		hc.close()
	}
}

func registerHubRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /hubs/chat", func(w http.ResponseWriter, r *http.Request) {
		a.Hub.serveChat(w, r)
	})
	mux.HandleFunc("POST /hubs/chat/negotiate", func(w http.ResponseWriter, r *http.Request) {
		a.Hub.negotiate(w, r)
	})
	mux.HandleFunc("GET /hubs/chat/negotiate", func(w http.ResponseWriter, r *http.Request) {
		a.Hub.negotiate(w, r)
	})
}

func (h *Hub) negotiate(w http.ResponseWriter, r *http.Request) {
	userID := currentUserID(r)
	if userID == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	// 封禁/删号拦截：与 OnConnectedAsync 一致，被封用户不允许挂实时通道。
	rejected := false
	h.app.Store.Lock()
	if u, ok := h.app.Store.Users[userID]; !ok || u.Banned {
		rejected = true
	}
	h.app.Store.Unlock()
	if rejected {
		h.app.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "ws-banned-or-deleted",
			"user":   userID,
		})
		fail(w, http.StatusForbidden, "账号已被禁用或不存在")
		return
	}

	// 按用户限流：防止持有有效令牌后无限制签发待升级连接令牌。
	var nRetry int
	if h.app.ActionRL.IsOverLimit("hub-negotiate", userID, 60, time.Minute, &nRetry) {
		w.Header().Set("Retry-After", strconv.Itoa(nRetry))
		fail(w, http.StatusTooManyRequests, "实时连接请求过于频繁，请稍后重试")
		return
	}

	token := newID()
	now := Now()
	h.mu.Lock()
	if h.pendingByUser == nil {
		h.pendingByUser = map[string]int{}
	}
	// 每 30 秒清理一次过期令牌，避免每次 negotiate 都全表扫描 O(n)。
	if h.pendingCleanAt.IsZero() || now.Time.Sub(h.pendingCleanAt) >= 30*time.Second {
		for k, p := range h.pending {
			if now.Time.Sub(p.at.Time) > hubPendingTTL {
				delete(h.pending, k)
				if h.pendingByUser[p.userID] > 0 {
					h.pendingByUser[p.userID]--
					if h.pendingByUser[p.userID] == 0 {
						delete(h.pendingByUser, p.userID)
					}
				}
			}
		}
		h.pendingCleanAt = now.Time
	}
	userPending := h.pendingByUser[userID]
	if len(h.pending) >= hubMaxPending || userPending >= hubMaxPendingUser {
		h.mu.Unlock()
		fail(w, http.StatusTooManyRequests, "实时连接请求过多，请稍后重试")
		return
	}
	h.pending[token] = pendingConn{userID: userID, sid: currentSid(r), at: now}
	h.pendingByUser[userID] = userPending + 1
	h.mu.Unlock()

	ok(w, map[string]any{
		"negotiateVersion": 1,
		"connectionId":     token,
		"connectionToken":  token,
		"availableTransports": []map[string]any{
			{
				"transport":       "WebSockets",
				"transferFormats": []string{"Text"},
			},
		},
	})
}

func (h *Hub) serveChat(w http.ResponseWriter, r *http.Request) {
	a := h.app
	userID := currentUserID(r)
	sid := currentSid(r)
	if userID == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	// 封禁/删号拦截（HTTP 中间件管不到 WS 握手，这里按 sub 反查 DataStore）。
	rejected := false
	a.Store.Lock()
	if u, ok := a.Store.Users[userID]; !ok || u.Banned {
		rejected = true
	}
	a.Store.Unlock()
	if rejected {
		a.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "ws-banned-or-deleted",
			"user":   userID,
		})
		fail(w, http.StatusForbidden, "账号已被禁用或不存在")
		return
	}

	// 在升级握手之前校验 negotiate 签发的连接令牌归属，避免向未授权方下发 101，也避免他人令牌被恶意尝试提前消耗。
	connID := r.URL.Query().Get("id")
	if connID != "" {
		h.mu.Lock()
		p, pok := h.pending[connID]
		if !pok {
			h.mu.Unlock()
			fail(w, http.StatusUnauthorized, "连接令牌无效或已过期")
			return
		}
		if p.userID != userID {
			h.mu.Unlock()
			fail(w, http.StatusForbidden, "连接令牌不属于当前用户")
			return
		}
		if Now().Time.Sub(p.at.Time) > hubPendingTTL {
			delete(h.pending, connID)
			if h.pendingByUser[p.userID] > 0 {
				h.pendingByUser[p.userID]--
				if h.pendingByUser[p.userID] == 0 {
					delete(h.pendingByUser, p.userID)
				}
			}
			h.mu.Unlock()
			fail(w, http.StatusUnauthorized, "连接令牌无效或已过期")
			return
		}
		delete(h.pending, connID)
		if h.pendingByUser[p.userID] > 0 {
			h.pendingByUser[p.userID]--
			if h.pendingByUser[p.userID] == 0 {
				delete(h.pendingByUser, p.userID)
			}
		}
		h.mu.Unlock()
		sid = p.sid
	}

	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		fail(w, http.StatusBadRequest, "需要 WebSocket 升级")
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		fail(w, http.StatusBadRequest, "缺少 Sec-WebSocket-Key")
		return
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		fail(w, http.StatusInternalServerError, "不支持 WebSocket")
		return
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()

	_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	handshake := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + wsAcceptKey(key) + "\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := brw.WriteString(handshake); err != nil {
		return
	}
	if err := brw.Flush(); err != nil {
		return
	}

	_ = conn.SetReadDeadline(time.Now().Add(wsWriteTimeout))
	if err := readSignalRHandshake(brw.Reader); err != nil {
		return
	}
	_ = conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	if err := writeWSFrame(conn, []byte("{}\x1e"), wsText); err != nil {
		return
	}

	if connID == "" {
		connID = newID()
	}

	abort := func() { h.closeConnection(connID) }
	a.Store.MarkConnected(connID, userID, abort, sid)
	if !a.Store.RegisterConnectionWithinCaps(connID, userID, a.HubMaxConnections, a.HubMaxPerUser) {
		a.Log.Write("auth", map[string]any{
			"ts":     Now(),
			"result": "ws-cap-exceeded",
			"user":   userID,
		})
		a.Store.MarkDisconnected(connID)
		return
	}

	hc := &hubConn{
		id:     connID,
		userID: userID,
		sid:    sid,
		conn:   conn,
		send:   make(chan []byte, 32),
		done:   make(chan struct{}),
	}
	h.mu.Lock()
	h.conns[connID] = hc
	h.mu.Unlock()

	h.sendPresenceToRelated(userID, true)
	h.sendPresenceSnapshotToConnection(userID, connID)

	go h.writeLoop(hc)
	h.readLoop(hc, brw.Reader)
	hc.close()

	h.mu.Lock()
	delete(h.lastTyping, connID)
	if cur, ok := h.conns[connID]; ok && cur == hc {
		delete(h.conns, connID)
	}
	h.mu.Unlock()
	a.Store.MarkDisconnected(connID)

	stillOnline := false
	a.Store.Lock()
	for _, c := range a.Store.Connections {
		if c.UserId == userID {
			stillOnline = true
			break
		}
	}
	a.Store.Unlock()
	if !stillOnline {
		h.sendPresenceToRelated(userID, false)
	}
}

func readSignalRHandshake(br *bufio.Reader) error {
	op, fin, payload, err := readWSFrame(br)
	if err != nil {
		return err
	}
	if op != wsText || !fin {
		return errors.New("handshake must be a single text frame")
	}
	if len(payload) == 0 || len(payload) > 4096 {
		return errors.New("invalid handshake frame length")
	}
	body := strings.TrimSpace(strings.TrimSuffix(string(payload), "\x1e"))
	var hs struct {
		Protocol string `json:"protocol"`
		Version  int    `json:"version"`
	}
	if err := json.Unmarshal([]byte(body), &hs); err != nil {
		return err
	}
	if hs.Protocol == "" {
		hs.Protocol = "json"
	}
	if hs.Protocol != "json" {
		return errors.New("unsupported signalr protocol")
	}
	if hs.Version != 1 {
		return errors.New("unsupported signalr version")
	}
	return nil
}

func (h *Hub) writeLoop(hc *hubConn) {
	defer hc.close()
	ticker := time.NewTicker(hubPingInterval)
	defer ticker.Stop()
	pingFrame := []byte("{\"type\":6}\x1e")
	for {
		select {
		case frame := <-hc.send:
			if err := hc.writeFrame(wsText, frame); err != nil {
				return
			}
		case <-ticker.C:
			if err := hc.writeFrame(wsText, pingFrame); err != nil {
				return
			}
		case <-hc.done:
			return
		}
	}
}

func (h *Hub) readLoop(hc *hubConn, br *bufio.Reader) {
	defer hc.close()
	var frag []byte
	fragActive := false
	// 入站帧频控：单连接每秒最多 300 帧，超出直接断开（防止已认证连接刷帧耗尽 CPU）。
	frameWinStart := time.Now()
	frameCount := 0
	for {
		_ = hc.conn.SetReadDeadline(time.Now().Add(wsReadTimeout))
		op, fin, payload, err := readWSFrame(br)
		if err != nil {
			return
		}
		now := time.Now()
		if now.Sub(frameWinStart) >= time.Second {
			frameWinStart = now
			frameCount = 0
		}
		frameCount++
		if frameCount > 300 {
			return
		}
		switch op {
		case wsClose:
			if len(payload) > 125 || !fin {
				return
			}
			_ = hc.writeFrame(wsClose, payload)
			return
		case wsPing:
			if len(payload) > 125 || !fin {
				return
			}
			if err := hc.writeFrame(wsPong, payload); err != nil {
				return
			}
			continue
		case wsPong:
			if len(payload) > 125 || !fin {
				return
			}
			continue
		case wsContinuation:
			if !fragActive {
				return
			}
			if len(frag)+len(payload) > wsMaxMessageBytes {
				return
			}
			frag = append(frag, payload...)
			if !fin {
				continue
			}
			payload = frag
			frag = nil
			fragActive = false
		case wsText, wsBinary:
			if fragActive {
				return
			}
			if !fin {
				if len(payload) > wsMaxMessageBytes {
					return
				}
				frag = append(frag[:0], payload...)
				fragActive = true
				continue
			}
		default:
			return
		}
		h.handleInbound(hc, payload)
	}
}

func (h *Hub) handleInbound(hc *hubConn, payload []byte) {
	parsed := 0
	for _, raw := range strings.Split(string(payload), "\x1e") {
		if parsed >= 64 {
			// 单帧最多处理 64 条 SignalR 消息，防止 1MB 帧内塞满分隔符做解析放大攻击。
			return
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		parsed++
		var msg struct {
			Type         int               `json:"type"`
			Target       string            `json:"target"`
			Arguments    []json.RawMessage `json:"arguments"`
			InvocationID string            `json:"invocationId"`
		}
		if err := json.Unmarshal([]byte(raw), &msg); err != nil {
			continue
		}
		switch msg.Type {
		case hubMsgPing:
		case hubMsgInvocation, hubMsgStreamInvocation:
			h.handleInvocation(hc, msg.Target, msg.Arguments, msg.InvocationID)
		case hubMsgClose:
			hc.close()
			return
		default:
		}
	}
}

func (h *Hub) handleInvocation(hc *hubConn, target string, args []json.RawMessage, invocationID string) {
	switch target {
	case "SendTyping":
		h.handleSendTyping(hc, args)
	default:
		if invocationID != "" {
			hc.queue(hubCompletionErrorFrame(invocationID, "Unknown hub method '"+target+"'"))
		}
	}
}

func (h *Hub) handleSendTyping(hc *hubConn, args []json.RawMessage) {
	userID := hc.userID
	if userID == "" {
		return
	}
	var convID string
	if len(args) > 0 {
		_ = json.Unmarshal(args[0], &convID)
	}
	if convID == "" {
		return
	}

	h.mu.Lock()
	now := time.Now()
	if last, ok := h.lastTyping[hc.id]; ok && now.Sub(last) < hubTypingInterval {
		h.mu.Unlock()
		return
	}
	h.lastTyping[hc.id] = now
	h.mu.Unlock()

	s := h.app.Store
	s.Lock()
	conv, ok := s.Conversations[convID]
	if !ok || !s.CanAccessConversation(convID, userID) {
		s.Unlock()
		return
	}
	var memberIDs []string
	if conv.Kind == "private" {
		for _, m := range conv.Members {
			if m != userID {
				memberIDs = append(memberIDs, m)
			}
		}
	} else if g, ok := s.Groups[conv.MemberId]; ok {
		for _, m := range g.Members {
			if m.UserId != userID {
				memberIDs = append(memberIDs, m.UserId)
			}
		}
	}
	s.Unlock()

	var targets []string
	for _, uid := range memberIDs {
		targets = append(targets, s.ConnectionsOf(uid)...)
	}
	if len(targets) > 0 {
		h.SendToConnections(targets, "Typing", convID, userID, Now())
	}
}

func (h *Hub) sendPresenceToRelated(userID string, online bool) {
	s := h.app.Store
	s.Lock()
	audience := s.presenceAudienceLocked(userID)
	u := s.Users[userID]
	visible := online && u != nil && privacyOn(u, "showOnline")
	s.Unlock()

	var targets []string
	for _, uid := range audience {
		targets = append(targets, s.ConnectionsOf(uid)...)
	}
	if len(targets) > 0 {
		h.SendToConnections(targets, "Presence", userID, visible)
	}
}

func (h *Hub) sendPresenceSnapshotToConnection(userID, connID string) {
	s := h.app.Store
	s.Lock()
	audience := s.presenceAudienceLocked(userID)
	snap := make(map[string]bool, len(audience))
	for _, uid := range audience {
		u := s.Users[uid]
		snap[uid] = u != nil && privacyOn(u, "showOnline") && s.userOnlineLocked(uid)
	}
	s.Unlock()
	h.SendToConnections([]string{connID}, "PresenceSnapshot", snap)
}

// BroadcastPresence 在用户连接状态或“展示在线状态”隐私开关变化后，向可见联系人广播最新状态。
func (h *Hub) BroadcastPresence(userID string) {
	if h == nil || userID == "" {
		return
	}
	h.sendPresenceToRelated(userID, h.app.Store.IsUserOnline(userID))
}

// SendPresenceToUser 用于拉黑/解除好友后，精确纠正对端的在线状态，避免残留绿色在线标识。
func (h *Hub) SendPresenceToUser(recipientID, subjectID string, online bool) {
	if h == nil || recipientID == "" || subjectID == "" {
		return
	}
	conns := h.app.Store.ConnectionsOf(recipientID)
	if len(conns) > 0 {
		h.SendToConnections(conns, "Presence", subjectID, online)
	}
}

func hubInvocationFrame(target string, args []any) []byte {
	msg := map[string]any{
		"type":      hubMsgInvocation,
		"target":    target,
		"arguments": args,
	}
	data, _ := json.Marshal(msg)
	return append(data, 0x1e)
}

func hubCompletionErrorFrame(invocationID, errText string) []byte {
	msg := map[string]any{
		"type":         hubMsgCompletion,
		"invocationId": invocationID,
		"error":        errText,
	}
	data, _ := json.Marshal(msg)
	return append(data, 0x1e)
}

func readWSFrame(br *bufio.Reader) (op int, fin bool, payload []byte, err error) {
	b0, err := br.ReadByte()
	if err != nil {
		return 0, false, nil, err
	}
	b1, err := br.ReadByte()
	if err != nil {
		return 0, false, nil, err
	}
	if b0&0x70 != 0 {
		return 0, false, nil, errors.New("unsupported websocket rsv bits")
	}
	fin = b0&0x80 != 0
	op = int(b0 & 0x0f)
	masked := b1&0x80 != 0
	if !masked {
		return 0, false, nil, errors.New("client websocket frame must be masked")
	}
	length := int64(b1 & 0x7f)
	switch length {
	case 126:
		var b [2]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return 0, false, nil, err
		}
		length = int64(binary.BigEndian.Uint16(b[:]))
	case 127:
		var b [8]byte
		if _, err := io.ReadFull(br, b[:]); err != nil {
			return 0, false, nil, err
		}
		v := binary.BigEndian.Uint64(b[:])
		if v > wsMaxFrameBytes {
			return 0, false, nil, errors.New("websocket frame too large")
		}
		length = int64(v)
	}
	if length < 0 || length > wsMaxFrameBytes {
		return 0, false, nil, errors.New("websocket frame too large")
	}
	if (op == wsClose || op == wsPing || op == wsPong) && (length > 125 || !fin) {
		return 0, false, nil, errors.New("invalid websocket control frame")
	}
	var maskKey [4]byte
	if _, err := io.ReadFull(br, maskKey[:]); err != nil {
		return 0, false, nil, err
	}
	payload = make([]byte, int(length))
	if _, err := io.ReadFull(br, payload); err != nil {
		return 0, false, nil, err
	}
	for i := range payload {
		payload[i] ^= maskKey[i%4]
	}
	return op, fin, payload, nil
}

func writeWSFrame(conn net.Conn, payload []byte, opcode int) error {
	header := make([]byte, 0, 10)
	header = append(header, 0x80|byte(opcode))
	n := len(payload)
	switch {
	case n < 126:
		header = append(header, byte(n))
	case n < 1<<16:
		header = append(header, 126, byte(n>>8), byte(n))
	default:
		header = append(header, 127)
		var l [8]byte
		binary.BigEndian.PutUint64(l[:], uint64(n))
		header = append(header, l[:]...)
	}
	if err := writeAllConn(conn, header); err != nil {
		return err
	}
	if n > 0 {
		return writeAllConn(conn, payload)
	}
	return nil
}

func writeAllConn(conn net.Conn, b []byte) error {
	for len(b) > 0 {
		n, err := conn.Write(b)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	return nil
}

func wsAcceptKey(key string) string {
	h := sha1.New()
	h.Write([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}
