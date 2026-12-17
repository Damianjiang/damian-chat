package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var spaEntryPrefixes = []string{
	"/chat", "/contacts", "/discovery", "/me", "/settings", "/profile",
	"/moments", "/group", "/search", "/login", "/nearby",
}

func mwSecurityHeaders(next http.Handler, enableHsts bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		setIfEmpty := func(k, v string) {
			if h.Get(k) == "" {
				h.Set(k, v)
			}
		}
		setIfEmpty("X-Content-Type-Options", "nosniff")
		setIfEmpty("X-Frame-Options", "SAMEORIGIN")
		setIfEmpty("Referrer-Policy", "strict-origin-when-cross-origin")
		setIfEmpty("Permissions-Policy",
			"accelerometer=(), autoplay=(self), camera=(self), clipboard-read=(self), clipboard-write=(self), "+
				"display-capture=(self), encrypted-media=(self), fullscreen=(self), geolocation=(self), gyroscope=(), "+
				"magnetometer=(), microphone=(self), midi=(), payment=(), picture-in-picture=(self), "+
				"publickey-credentials-get=(), screen-wake-lock=(self), usb=(), xr-spatial-tracking=()")
		setIfEmpty("Cross-Origin-Opener-Policy", "same-origin")
		setIfEmpty("Cross-Origin-Resource-Policy", "same-origin")
		setIfEmpty("X-Permitted-Cross-Domain-Policies", "none")
		setIfEmpty("X-XSS-Protection", "0")
		setIfEmpty("X-Robots-Tag", "noindex, nofollow, noarchive, nosnippet, noimageindex")
		setIfEmpty("Content-Security-Policy",
			"default-src 'self'; "+
				"script-src 'self'; "+
				"script-src-elem 'self'; "+
				"script-src-attr 'none'; "+
				"style-src 'self' 'unsafe-inline'; "+
				"style-src-attr 'unsafe-inline'; "+
				"img-src 'self' data: blob:; "+
				"font-src 'self' data:; "+
				"media-src 'self' blob: data:; "+
				"connect-src 'self' blob: data:; "+
				"worker-src 'self' blob:; "+
				"child-src 'self' blob:; "+
				"frame-src 'self' blob:; "+
				"manifest-src 'self'; "+
				"object-src 'none'; "+
				"frame-ancestors 'self'; "+
				"base-uri 'self'; "+
				"form-action 'self'")

		p := r.URL.Path
		if enableHsts {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		setIfEmpty("X-DNS-Prefetch-Control", "off")
		setIfEmpty("Origin-Agent-Cluster", "?1")

		// 缓存策略：API 一律不缓存（含受保护文件，撤回/移出会话后不得被浏览器或代理缓存继续读取）；SPA 入口每次校验。
		switch {
		case pathHasPrefix(p, "/api"):
			if h.Get("Cache-Control") == "" {
				h.Set("Cache-Control", "no-store")
			}
		case p == "/" || isSPAEntry(p):
			if h.Get("Cache-Control") == "" {
				h.Set("Cache-Control", "no-cache, no-store, must-revalidate")
			}
		}

		next.ServeHTTP(w, r)
	})
}

func isSPAEntry(p string) bool {
	for _, pre := range spaEntryPrefixes {
		if pathHasPrefix(p, pre) {
			return true
		}
	}
	return false
}

type fwHit struct {
	Reqs        int
	Bytes       int64
	WindowStart time.Time
}

type fwDeny struct {
	Count       int
	WindowStart time.Time
}

type firewallState struct {
	mu          sync.Mutex
	hits        map[string]fwHit
	concurrent  map[string]int
	deny        map[string]fwDeny
	bannedUntil map[string]time.Time
	lastActive  map[string]time.Time

	blockedTotal int64
	banTotal     int64
	dailyBlocked map[string]int
	dailyBanned  map[string]int

	// lastCleanup 清理节流（Unix 秒），避免每个请求结束后都抢一次锁做空清理。
	lastCleanup atomic.Int64
}

func (st *firewallState) countBlockedLocked(now time.Time) {
	st.blockedTotal++
	if st.dailyBlocked == nil {
		st.dailyBlocked = map[string]int{}
	}
	st.dailyBlocked[now.Local().Format("2006-01-02")]++
	if len(st.dailyBlocked) > 60 {
		for k := range st.dailyBlocked {
			if k < now.Local().AddDate(0, 0, -30).Format("2006-01-02") {
				delete(st.dailyBlocked, k)
			}
		}
	}
}

func (st *firewallState) countBannedLocked(now time.Time) {
	st.banTotal++
	if st.dailyBanned == nil {
		st.dailyBanned = map[string]int{}
	}
	st.dailyBanned[now.Local().Format("2006-01-02")]++
	if len(st.dailyBanned) > 60 {
		for k := range st.dailyBanned {
			if k < now.Local().AddDate(0, 0, -30).Format("2006-01-02") {
				delete(st.dailyBanned, k)
			}
		}
	}
}

func (st *firewallState) snapshot(now time.Time) map[string]any {
	st.mu.Lock()
	defer st.mu.Unlock()
	active := 0
	for _, until := range st.bannedUntil {
		if until.After(now) {
			active++
		}
	}
	blocked := make(map[string]int, len(st.dailyBlocked))
	for k, v := range st.dailyBlocked {
		blocked[k] = v
	}
	banned := make(map[string]int, len(st.dailyBanned))
	for k, v := range st.dailyBanned {
		banned[k] = v
	}
	return map[string]any{
		"blockedTotal": st.blockedTotal,
		"banTotal":     st.banTotal,
		"activeBans":   active,
		"dailyBlocked": blocked,
		"dailyBanned":  banned,
	}
}

type fwCounter struct {
	http.ResponseWriter
	count atomic.Int64
}

func (c *fwCounter) Write(b []byte) (int, error) {
	n, err := c.ResponseWriter.Write(b)
	c.count.Add(int64(n))
	return n, err
}

func (c *fwCounter) Flush() {
	if f, ok := c.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (c *fwCounter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	hj, ok := c.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, http.ErrNotSupported
	}
	return hj.Hijack()
}

func (c *fwCounter) Unwrap() http.ResponseWriter {
	return c.ResponseWriter
}

func mwTrafficFirewall(app *App, next http.Handler) http.Handler {
	st := &firewallState{
		hits:         map[string]fwHit{},
		concurrent:   map[string]int{},
		deny:         map[string]fwDeny{},
		bannedUntil:  map[string]time.Time{},
		lastActive:   map[string]time.Time{},
		dailyBlocked: map[string]int{},
		dailyBanned:  map[string]int{},
	}
	app.FW = st
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := fwIPKey(r)
		if key == "" {
			next.ServeHTTP(w, r)
			return
		}

		now := time.Now().UTC()
		st.mu.Lock()
		st.lastActive[key] = now

		if until, ok := st.bannedUntil[key]; ok {
			if now.Before(until) {
				st.countBlockedLocked(now)
				st.mu.Unlock()
				retry := int(math.Ceil(until.Sub(now).Seconds()))
				fwReject(w, app, retry, "auto-banned", key)
				st.cleanup(now)
				return
			}
			delete(st.bannedUntil, key)
		}

		if honeyFW.isBanned(key, now) {
			st.countBlockedLocked(now)
			st.mu.Unlock()
			fwReject(w, app, 60, "honey-banned", key)
			st.cleanup(now)
			return
		}

		st.concurrent[key]++
		conc := st.concurrent[key]
		overConcurrent := conc > max(2, app.Sec.FwMaxConcurrent)

		h, ok := st.hits[key]
		if !ok || now.Sub(h.WindowStart) >= time.Minute {
			h = fwHit{Reqs: 1, Bytes: 0, WindowStart: now}
		} else {
			h.Reqs++
		}
		st.hits[key] = h
		overRate := h.Reqs > max(100, app.Sec.FwRequestsPerMinute)
		overBandwidth := h.Bytes > max(1<<20, app.Sec.FwBytesPerMinute)
		retry := int(math.Ceil(h.WindowStart.Add(time.Minute).Sub(now).Seconds()))

		if overConcurrent || overRate || overBandwidth {
			st.concurrent[key] = max(0, st.concurrent[key]-1)
			st.countBlockedLocked(now)
			reason := "rate-limit"
			if overConcurrent {
				reason = "max-concurrent"
			} else if overBandwidth {
				reason = "bandwidth"
			}

			d, ok := st.deny[key]
			if !ok || now.Sub(d.WindowStart) >= time.Minute {
				d = fwDeny{Count: 1, WindowStart: now}
			} else {
				d.Count++
			}
			st.deny[key] = d
			if d.Count >= max(1, app.Sec.FwBanThreshold) {
				banEnd := now.Add(time.Duration(max(1, app.Sec.FwBanMinutes)) * time.Minute)
				if old, ok := st.bannedUntil[key]; !ok || old.Before(banEnd) {
					st.bannedUntil[key] = banEnd
				}
				st.countBannedLocked(now)
				delete(st.deny, key)
				app.Log.Write("firewall", map[string]any{
					"ts":      Now(),
					"ip":      key,
					"reason":  "auto-ban",
					"minutes": app.Sec.FwBanMinutes,
				})
			}
			st.mu.Unlock()
			fwReject(w, app, retry, reason, key)
			st.cleanup(now)
			return
		}

		st.mu.Unlock()

		counter := &fwCounter{ResponseWriter: w}
		defer func() {
			bytesOut := counter.count.Load()
			st.mu.Lock()
			if bytesOut > 0 {
				h, ok := st.hits[key]
				if !ok || now.Sub(h.WindowStart) >= time.Minute {
					h = fwHit{Reqs: 0, Bytes: bytesOut, WindowStart: now}
				} else {
					h.Bytes += bytesOut
				}
				st.hits[key] = h
			}
			st.concurrent[key] = max(0, st.concurrent[key]-1)
			st.mu.Unlock()
			st.cleanup(now)
		}()
		next.ServeHTTP(counter, r)
	})
}

func fwIPKey(r *http.Request) string {
	host := clientIP(r)
	if host == "" || host == "unknown" {
		return ""
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	if ip.IsLoopback() {
		return ""
	}
	if host == "::1" || host == "0:0:0:0:0:0:0:1" {
		return ""
	}
	return host
}

// firewallLogLast 防火墙拦截日志节流：同一 IP+原因 5 秒内只写一条，避免洪泛攻击把磁盘打满。
var fwLogMu sync.Mutex
var fwLogLast = map[string]time.Time{}

func fwReject(w http.ResponseWriter, app *App, retry int, reason, ip string) {
	if retry < 1 {
		retry = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "访问过于频繁，请稍后再试"})
	if app != nil && app.Log != nil {
		key := ip + "|" + reason
		now := time.Now()
		fwLogMu.Lock()
		allow := true
		if last, ok := fwLogLast[key]; ok && now.Sub(last) < 5*time.Second {
			allow = false
		} else {
			fwLogLast[key] = now
			if len(fwLogLast) > 2000 {
				for k, t := range fwLogLast {
					if now.Sub(t) > time.Minute {
						delete(fwLogLast, k)
					}
				}
			}
		}
		fwLogMu.Unlock()
		if allow {
			app.Log.Write("firewall", map[string]any{"ts": Now(), "ip": ip, "reason": reason})
		}
	}
}

func (st *firewallState) cleanup(now time.Time) {
	sec := now.Unix()
	last := st.lastCleanup.Load()
	if sec-last < 30 {
		return
	}
	if !st.lastCleanup.CompareAndSwap(last, sec) {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	stale := 5 * time.Minute
	for k, v := range st.hits {
		if now.Sub(v.WindowStart) > stale {
			delete(st.hits, k)
		}
	}
	for k, v := range st.concurrent {
		if v <= 0 {
			delete(st.concurrent, k)
			continue
		}
		if la, ok := st.lastActive[k]; ok && now.Sub(la) > stale {
			delete(st.concurrent, k)
		}
	}
	for k, v := range st.deny {
		if now.Sub(v.WindowStart) > stale {
			delete(st.deny, k)
		}
	}
	for k, v := range st.bannedUntil {
		if !v.After(now) {
			delete(st.bannedUntil, k)
		}
	}
	for k, v := range st.lastActive {
		if now.Sub(v) > stale {
			delete(st.lastActive, k)
		}
	}
}

type honeyFwHit struct {
	Count       int
	WindowStart time.Time
}

type honeyFirewallState struct {
	mu          sync.Mutex
	hits        map[string]honeyFwHit
	bannedUntil map[string]time.Time
}

var honeyFW = &honeyFirewallState{
	hits:        map[string]honeyFwHit{},
	bannedUntil: map[string]time.Time{},
}

func (s *honeyFirewallState) recordHoneyHit(ip string, sec *SecuritySettings) {
	if ip == "" || sec == nil {
		return
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	h, ok := s.hits[ip]
	if !ok || now.Sub(h.WindowStart) >= time.Minute {
		h = honeyFwHit{Count: 1, WindowStart: now}
	} else {
		h.Count++
	}
	s.hits[ip] = h
	threshold := max(10, sec.FwBanThreshold)
	if h.Count >= threshold {
		banEnd := now.Add(time.Duration(max(1, sec.FwBanMinutes)) * time.Minute)
		if old, ok := s.bannedUntil[ip]; !ok || old.Before(banEnd) {
			s.bannedUntil[ip] = banEnd
		}
		delete(s.hits, ip)
	}
	if len(s.hits) > 10000 {
		for k, v := range s.hits {
			if now.Sub(v.WindowStart) > 5*time.Minute {
				delete(s.hits, k)
			}
		}
	}
}

func (s *honeyFirewallState) isBanned(ip string, now time.Time) bool {
	if ip == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	until, ok := s.bannedUntil[ip]
	if !ok {
		return false
	}
	if now.Before(until) {
		return true
	}
	delete(s.bannedUntil, ip)
	return false
}

var (
	replayOnce    sync.Once
	replaySeen    map[string]time.Time
	replayMu      sync.Mutex
	replayHmacKey []byte
)

const (
	replayWindow = 10 * time.Minute
	replaySkew   = 5 * time.Minute
)

func initReplay() {
	replaySeen = map[string]time.Time{}
	replayHmacKey = honeyRandBytes(32)
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for range t.C {
			now := time.Now().UTC()
			replayMu.Lock()
			for k, v := range replaySeen {
				if now.Sub(v) > replayWindow {
					delete(replaySeen, k)
				}
			}
			replayMu.Unlock()
		}
	}()
}

func mwReplayProtect(app *App, next http.Handler) http.Handler {
	replayOnce.Do(initReplay)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !pathHasPrefix(p, "/api") {
			next.ServeHTTP(w, r)
			return
		}

		// 只对写方法强制防重放；读方法忽略这两个头（避免误伤带旧缓存的请求）
		isWrite := r.Method == http.MethodPost || r.Method == http.MethodPut ||
			r.Method == http.MethodDelete || r.Method == http.MethodPatch
		if !isWrite {
			next.ServeHTTP(w, r)
			return
		}

		nonce := strings.TrimSpace(r.Header.Get("X-Request-Nonce"))
		tsStr := strings.TrimSpace(r.Header.Get("X-Request-Timestamp"))
		// Writes must include both replay headers; either one missing is rejected.
		if nonce == "" || tsStr == "" {
			replayReject(w, "缺少防重放请求头，请刷新页面后重试")
			return
		}
		if len(nonce) < 8 || len(nonce) > 128 {
			replayReject(w, "请求随机码格式无效")
			return
		}
		for i := 0; i < len(nonce); i++ {
			c := nonce[i]
			ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') ||
				c == '-' || c == '_' || c == '.' || c == '~'
			if !ok {
				replayReject(w, "请求随机码包含非法字符")
				return
			}
		}

		tsSec, err := strconv.ParseInt(tsStr, 10, 64)
		if err != nil {
			replayReject(w, "请求时间戳无效")
			return
		}
		dt := time.Unix(tsSec, 0).UTC()
		if math.Abs(dt.Sub(time.Now().UTC()).Seconds()) > replaySkew.Seconds() {
			app.Log.Write("firewall", map[string]any{
				"ts":     Now(),
				"result": "replay-timestamp",
				"path":   p,
				"method": r.Method,
			})
			replayReject(w, "请求时间戳超出允许范围")
			return
		}

		key := replayMakeKey(r, nonce)
		replayMu.Lock()
		_, exists := replaySeen[key]
		if !exists {
			replaySeen[key] = time.Now().UTC()
		}
		replayMu.Unlock()
		if exists {
			app.Log.Write("firewall", map[string]any{
				"ts":     Now(),
				"result": "replay-nonce",
				"method": r.Method,
				"path":   p,
			})
			replayReject(w, "检测到重复请求（重放）")
			return
		}

		next.ServeHTTP(w, r)
	})
}

func replayMakeKey(r *http.Request, nonce string) string {
	ip := clientIP(r)
	if ip == "" {
		ip = "0.0.0.0"
	}
	mac := hmac.New(sha256.New, replayHmacKey)
	mac.Write([]byte(ip + "|" + nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

func replayReject(w http.ResponseWriter, msg string) {
	w.Header().Set("Retry-After", "5")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": msg})
}

type authRateState struct {
	mu        sync.Mutex
	hits      map[string]rlEntry
	lastClean int64
}

func mwAuthRateLimit(app *App, next http.Handler) http.Handler {
	st := &authRateState{hits: map[string]rlEntry{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !pathHasPrefix(p, "/api/auth") {
			next.ServeHTTP(w, r)
			return
		}
		if pathHasPrefix(p, "/api/auth/login-theme") || pathHasPrefix(p, "/api/auth/login-bg") {
			next.ServeHTTP(w, r)
			return
		}

		ip := clientIP(r)
		limit := max(5, app.Sec.AuthPerMinute)
		now := time.Now().UTC()

		st.mu.Lock()
		e, ok := st.hits[ip]
		if !ok || now.Sub(e.WindowStart) >= time.Minute {
			e = rlEntry{Count: 1, WindowStart: now}
		} else {
			e.Count++
		}
		st.hits[ip] = e
		if len(st.hits) > 5000 && now.Unix()-st.lastClean >= 30 {
			st.lastClean = now.Unix()
			for k, v := range st.hits {
				if now.Sub(v.WindowStart) > 5*time.Minute {
					delete(st.hits, k)
				}
			}
		}
		over := e.Count > limit
		retry := int(math.Ceil(e.WindowStart.Add(time.Minute).Sub(now).Seconds()))
		st.mu.Unlock()

		if over {
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "请求过于频繁，请稍后再试"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

type apiRateState struct {
	mu        sync.Mutex
	ipHits    map[string]rlEntry
	userHits  map[string]rlEntry
	lastClean int64
}

func mwApiRateLimit(app *App, next http.Handler) http.Handler {
	st := &apiRateState{
		ipHits:   map[string]rlEntry{},
		userHits: map[string]rlEntry{},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !pathHasPrefix(p, "/api") || pathHasPrefix(p, "/api/auth") {
			next.ServeHTTP(w, r)
			return
		}

		now := time.Now().UTC()
		st.mu.Lock()

		ip := clientIP(r)
		ipEntry := apiBump(st.ipHits, ip, now)

		sub := currentUserID(r)
		var userEntry rlEntry
		if sub != "" {
			userEntry = apiBump(st.userHits, "u:"+sub, now)
		}

		blockedIp, retryIp := apiOverLimit(ipEntry, max(10, app.Sec.ApiPerMinute), now)
		blockedUser := false
		retryUser := 0
		if sub != "" {
			blockedUser, retryUser = apiOverLimit(userEntry, max(10, app.Sec.ApiPerMinute), now)
		}

		if (len(st.ipHits) > 5000 || len(st.userHits) > 5000) && now.Unix()-st.lastClean >= 30 {
			st.lastClean = now.Unix()
			for k, v := range st.ipHits {
				if now.Sub(v.WindowStart) > 5*time.Minute {
					delete(st.ipHits, k)
				}
			}
			for k, v := range st.userHits {
				if now.Sub(v.WindowStart) > 5*time.Minute {
					delete(st.userHits, k)
				}
			}
		}
		st.mu.Unlock()

		if blockedIp || blockedUser {
			retry := retryIp
			if retryUser > retry {
				retry = retryUser
			}
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "请求过于频繁，请稍后再试"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func apiBump(m map[string]rlEntry, key string, now time.Time) rlEntry {
	e, ok := m[key]
	if !ok || now.Sub(e.WindowStart) >= time.Minute {
		e = rlEntry{Count: 1, WindowStart: now}
	} else {
		e.Count++
	}
	m[key] = e
	return e
}

func apiOverLimit(e rlEntry, limit int, now time.Time) (bool, int) {
	retry := int(math.Ceil(e.WindowStart.Add(time.Minute).Sub(now).Seconds()))
	if retry < 1 {
		retry = 1
	}
	return e.Count > limit, retry
}

func mwUserInvalidation(app *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub := currentUserID(r)
		if sub == "" {
			next.ServeHTTP(w, r)
			return
		}

		reject := false
		app.Store.Lock()
		u, ok := app.Store.Users[sub]
		if !ok || u.Banned {
			reject = true
		} else {
			// 改密码即时失效：令牌携带签发时的 pwd 时间戳（早于最近一次改密 → 401）。没有 pwd claim 的是升级前签发的旧令牌，放行，避免上线即全员掉线。
			if !u.PasswordChangedAt.IsZero() {
				if c := currentClaims(r); c != nil && c.Pwd > 0 {
					if u.PasswordChangedAt.After(time.Unix(c.Pwd, 0).UTC()) {
						reject = true
					}
				}
			}
			// 登录设备管理：sid 不在活跃会话列表 = 该设备已被踢出，旧 access token 立即失效。
			if !reject && !app.Store.SessionActive(sub, currentSid(r)) {
				reject = true
			}
		}
		app.Store.Unlock()

		if reject {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "登录已失效，请重新登录"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

var requestLoggerSkippedPrefixes = []string{
	"/api/admin/",
	"/health",
	"/api/health",
	"/api/files/",
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(c int) {
	s.status = c
	s.ResponseWriter.WriteHeader(c)
}

func (s *statusRecorder) Unwrap() http.ResponseWriter {
	return s.ResponseWriter
}

func mwRequestLogger(app *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !pathHasPrefix(p, "/api") {
			next.ServeHTTP(w, r)
			return
		}
		if r.Method == http.MethodGet && isHighFrequencyPath(p) {
			next.ServeHTTP(w, r)
			return
		}

		rec := &statusRecorder{ResponseWriter: w}
		start := time.Now()
		next.ServeHTTP(rec, r)

		defer func() { _ = recover() }()
		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		app.Log.Write("requests", map[string]any{
			"ts":     Now(),
			"method": r.Method,
			"path":   p,
			"status": status,
			"ms":     time.Since(start).Milliseconds(),
			"ip":     clientIP(r),
			"user":   currentUserID(r),
		})
	})
}

func isHighFrequencyPath(p string) bool {
	for _, pre := range requestLoggerSkippedPrefixes {
		if strings.HasPrefix(strings.ToLower(p), pre) {
			return true
		}
	}
	return false
}

func mwHoneypot(app *App, next http.Handler) http.Handler {
	h := app.Honey
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lure := h.MatchLure(r.URL.Path)
		if lure == nil {
			next.ServeHTTP(w, r)
			return
		}

		ip := clientIP(r)
		ua := honeyTruncate(r.UserAgent(), 512)
		isPost := r.Method == http.MethodPost
		path := r.URL.Path

		// 蜜罐命中计入防火墙累计（达阈值自动封禁，避免"只回假响应不记罚"被平凡绕过）。
		honeyFW.recordHoneyHit(ip, app.Sec)

		// tarpit 拖延：服务内部按 IP 自维护「首击快、逐次 +2~6s、封顶 MaxDelaySec」。并发槽已满时跳过睡眠，快速回假响应，不占连接（防 tarpit 被当成 DoS 放大器）。
		delayMs := h.TarpitDelay(ip, false)
		entered := false
		if delayMs > 0 {
			entered = h.TryEnterTarpit()
			if !entered {
				delayMs = 0
			}
		}
		if delayMs > 0 && r.Context().Err() == nil {
			select {
			case <-time.After(time.Duration(delayMs) * time.Millisecond):
			case <-r.Context().Done():
			}
		}
		if entered {
			h.ExitTarpit()
		}

		body, canaries, ctype, status := composeHoney(h, lure, isPost, ip, path)

		if r.Context().Err() == nil {
			w.Header().Set("X-Robots-Tag", "noindex, nofollow")
			w.Header().Set("Content-Type", ctype+"; charset=utf-8")
			w.WriteHeader(status)
			if body != "" {
				_, _ = w.Write([]byte(body))
			}
		}

		action := "get"
		if isPost {
			action = "post"
		}
		h.LogEvent(ip, ua, r.Method, path, lure.Kind, delayMs, canaries, action)
	})
}

func composeHoney(h *HoneypotService, lure *honeypotLure, isPost bool, ip, path string) (string, []string, string, int) {
	switch lure.Kind {
	case "env":
		b, c := h.FakeEnv(ip)
		return b, c, "application/x-env", http.StatusOK
	case "git":
		b, c := h.FakeGit(path, ip)
		return b, c, "text/plain", http.StatusOK
	case "backup":
		b, c := h.FakeSql(path)
		return b, c, "application/sql", http.StatusOK
	case "actuator":
		b, c := h.FakeActuator(path)
		return b, c, "application/json", http.StatusOK
	case "wp", "dotfile":
		return "", []string{}, "text/plain", http.StatusNotFound
	default:
		if isPost {
			b, c := h.FakeAdminOk(ip)
			return b, c, "application/json", http.StatusOK
		}
		return h.FakeAdminLoginPage(honeyPathTitle(path)), []string{}, "text/html", http.StatusOK
	}
}

func honeyPathTitle(path string) string {
	seg := strings.Trim(path, "/")
	for _, s := range strings.Split(seg, "/") {
		if s != "" {
			return s
		}
	}
	return "系统"
}
