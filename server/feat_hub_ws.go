package main

import (
	"bufio"
	"bytes"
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
	"sync/atomic"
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
	// 入站帧的会话复核节流时间戳（Unix 秒），避免每帧都查一次会话表。
	lastCheck int64
	// writeMu 串行化所有写帧（writeLoop、readLoop 的 Pong/Close、踢下线事件可能并发写同一连接）。
	writeMu sync.Mutex
}

func (hc *hubConn) writeFrame(opcode int, payload []byte) error {
	hc.writeMu.Lock()
	defer hc.writeMu.Unlock()
	_ = hc.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	return writeWSFrame(hc.conn, payload, opcode)
}

// writeFrames 把一批已排队帧拼成一次 TCP 写，显著降低广播风暴下的系统调用与排队延迟。
func (hc *hubConn) writeFrames(opcode int, frames [][]byte) error {
	if len(frames) == 0 {
		return nil
	}
	hc.writeMu.Lock()
	defer hc.writeMu.Unlock()
	_ = hc.conn.SetWriteDeadline(time.Now().Add(wsWriteTimeout))
	var buf []byte
	for _, f := range frames {
		buf = appendWSFrame(buf, f, opcode)
	}
	return writeAllConn(hc.conn, buf)
}

// 连接会话复核间隔：即使客户端长期不发帧，后台守护也会在 30 秒内兜底断开。
func (hc *hubConn) sessionCheckDue() bool {
	now := time.Now().Unix()
	last := atomic.LoadInt64(&hc.lastCheck)
	if now-last < 30 {
		return false
	}
	return atomic.CompareAndSwapInt64(&hc.lastCheck, last, now)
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

	// 一次性连接令牌不得被浏览器或中间代理缓存复用。
	w.Header().Set("Cache-Control", "no-store")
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

	// 实时连接必须经 negotiate 签发一次性令牌：空 id 直接建连会绕过协商限流与令牌归属校验。
	// 同时复核令牌对应的登录会话仍然有效，避免用已被踢下线的会话挂上长期 WS。
	connID := strings.TrimSpace(r.URL.Query().Get("id"))
	if connID == "" {
		fail(w, http.StatusUnauthorized, "连接令牌无效或已过期")
		return
	}
	h.mu.Lock()
	p, pok := h.pending[connID]
	if !pok {
		h.mu.Unlock()
		fail(w, http.StatusUnauthorized, "连接令牌无效或已过期")
		return
	}
	consumePending := func() {
		delete(h.pending, connID)
		if h.pendingByUser[p.userID] > 0 {
			h.pendingByUser[p.userID]--
			if h.pendingByUser[p.userID] == 0 {
				delete(h.pendingByUser, p.userID)
			}
		}
		h.mu.Unlock()
	}
	if p.userID != userID {
		h.mu.Unlock()
		fail(w, http.StatusForbidden, "连接令牌不属于当前用户")
		return
	}
	expired := Now().Time.Sub(p.at.Time) > hubPendingTTL
	consumePending()
	if expired || p.sid == "" || !h.connSessionValid(userID, p.sid) {
		fail(w, http.StatusUnauthorized, "连接令牌无效或已过期")
		return
	}
	sid = p.sid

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
		id:        connID,
		userID:    userID,
		sid:       sid,
		conn:      conn,
		send:      make(chan []byte, 128),
		done:      make(chan struct{}),
		lastCheck: time.Now().Unix(),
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
			// 一次排空当前积压帧并合并为单次 TCP 写：群聊广播风暴时明显降低排队延迟。
			batch := [][]byte{frame}
			for len(batch) < 64 {
				select {
				case f := <-hc.send:
					batch = append(batch, f)
				default:
					goto flush
				}
			}
		flush:
			if err := hc.writeFrames(wsText, batch); err != nil {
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
	// 长连接不会重走 HTTP 鉴权：收到客户端帧时按间隔复核会话，失效立刻断开，
	// 避免过期令牌/被禁用账号继续收发实时事件。
	if hc.sessionCheckDue() && !h.connSessionValid(hc.userID, hc.sid) {
		hc.close()
		return
	}
	parsed := 0
	// 逐段扫描分隔符，不把整帧转成字符串再 Split 成海量切片（1MB 帧可放大出上百万个字符串）。
	for len(payload) > 0 {
		if parsed >= 64 {
			// 单帧最多处理 64 条 SignalR 消息，防止 1MB 帧内塞满分隔符做解析放大攻击。
			return
		}
		var raw []byte
		if i := bytes.IndexByte(payload, 0x1e); i >= 0 {
			raw = payload[:i]
			payload = payload[i+1:]
		} else {
			raw = payload
			payload = nil
		}
		raw = bytes.TrimSpace(raw)
		if len(raw) == 0 {
			continue
		}
		parsed++
		var msg struct {
			Type         int               `json:"type"`
			Target       string            `json:"target"`
			Arguments    []json.RawMessage `json:"arguments"`
			InvocationID string            `json:"invocationId"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil {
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
			deliverFrames([]*hubConn{hc}, hubCompletionErrorFrame(invocationID, "Unknown hub method '"+target+"'"))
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
	s.RLock()
	conv, ok := s.Conversations[convID]
	if !ok || !s.CanAccessConversation(convID, userID) {
		s.RUnlock()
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
	s.RUnlock()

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
	s.RLock()
	audience := s.presenceAudienceLocked(userID)
	u := s.Users[userID]
	visible := online && u != nil && privacyOn(u, "showOnline")
	s.RUnlock()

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
	s.RLock()
	audience := s.presenceAudienceLocked(userID)
	snap := make(map[string]bool, len(audience))
	for _, uid := range audience {
		u := s.Users[uid]
		snap[uid] = u != nil && privacyOn(u, "showOnline") && s.userOnlineLocked(uid)
	}
	s.RUnlock()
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
	return writeAllConn(conn, appendWSFrame(nil, payload, opcode))
}

// appendWSFrame 把一帧追加到缓冲区，供批处理一次写出多个帧。
func appendWSFrame(buf, payload []byte, opcode int) []byte {
	buf = append(buf, 0x80|byte(opcode))
	n := len(payload)
	switch {
	case n < 126:
		buf = append(buf, byte(n))
	case n < 1<<16:
		buf = append(buf, 126, byte(n>>8), byte(n))
	default:
		buf = append(buf, 127)
		var l [8]byte
		binary.BigEndian.PutUint64(l[:], uint64(n))
		buf = append(buf, l[:]...)
	}
	if n > 0 {
		buf = append(buf, payload...)
	}
	return buf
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
