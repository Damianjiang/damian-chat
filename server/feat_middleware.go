package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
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
				"connect-src 'self' blob: data: ws: wss:; "+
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
	mu               sync.Mutex
	hits             map[string]fwHit
	concurrent       map[string]int
	netHits          map[string]fwHit
	netConcurrent    map[string]int
	deny             map[string]fwDeny
	bannedUntil      map[string]time.Time
	lastActive       map[string]time.Time
	globalHit        fwHit
	globalConcurrent int

	blockedTotal int64
	banTotal     int64
	dailyBlocked map[string]int
	dailyBanned  map[string]int

	// 统计持久化：重启后累计拦截 / 封禁数据不归零
	statsPath  string
	statsDirty bool
	statsTimer *time.Timer

	// lastCleanup 清理节流（Unix 秒），避免每个请求结束后都抢一次锁做空清理。
	lastCleanup atomic.Int64
}

type fwStatsFile struct {
	BlockedTotal int64          `json:"blockedTotal"`
	BanTotal     int64          `json:"banTotal"`
	DailyBlocked map[string]int `json:"dailyBlocked"`
	DailyBanned  map[string]int `json:"dailyBanned"`
}

func (st *firewallState) loadStats() {
	if st.statsPath == "" {
		return
	}
	b, err := os.ReadFile(st.statsPath)
	if err != nil {
		return
	}
	var f fwStatsFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	st.mu.Lock()
	if f.BlockedTotal > st.blockedTotal {
		st.blockedTotal = f.BlockedTotal
	}
	if f.BanTotal > st.banTotal {
		st.banTotal = f.BanTotal
	}
	for k, v := range f.DailyBlocked {
		if v > st.dailyBlocked[k] {
			st.dailyBlocked[k] = v
		}
	}
	for k, v := range f.DailyBanned {
		if v > st.dailyBanned[k] {
			st.dailyBanned[k] = v
		}
	}
	st.mu.Unlock()
}

func (st *firewallState) scheduleStatsSaveLocked() {
	st.statsDirty = true
	if st.statsPath == "" || st.statsTimer != nil {
		return
	}
	st.statsTimer = time.AfterFunc(2*time.Second, func() {
		st.SaveNow()
	})
}

// SaveNow 把累计拦截 / 封禁统计写入磁盘（服务关闭、后台维护与定时落盘时调用）。
func (st *firewallState) SaveNow() {
	if st == nil {
		return
	}
	st.mu.Lock()
	if st.statsPath == "" {
		st.mu.Unlock()
		return
	}
	if st.statsTimer != nil {
		st.statsTimer.Stop()
		st.statsTimer = nil
	}
	if !st.statsDirty {
		st.mu.Unlock()
		return
	}
	st.statsDirty = false
	f := fwStatsFile{
		BlockedTotal: st.blockedTotal,
		BanTotal:     st.banTotal,
		DailyBlocked: make(map[string]int, len(st.dailyBlocked)),
		DailyBanned:  make(map[string]int, len(st.dailyBanned)),
	}
	for k, v := range st.dailyBlocked {
		f.DailyBlocked[k] = v
	}
	for k, v := range st.dailyBanned {
		f.DailyBanned[k] = v
	}
	st.mu.Unlock()
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomic(st.statsPath, b); err == nil {
		restrictToOwner(st.statsPath)
	}
}

// noteBan 记录一次由蜜罐等外部机制触发的封禁。
func (st *firewallState) noteBan(now time.Time) {
	if st == nil {
		return
	}
	st.mu.Lock()
	st.countBannedLocked(now)
	st.mu.Unlock()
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
	st.scheduleStatsSaveLocked()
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
	st.scheduleStatsSaveLocked()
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
		hits:          map[string]fwHit{},
		concurrent:    map[string]int{},
		netHits:       map[string]fwHit{},
		netConcurrent: map[string]int{},
		deny:          map[string]fwDeny{},
		bannedUntil:   map[string]time.Time{},
		lastActive:    map[string]time.Time{},
		dailyBlocked:  map[string]int{},
		dailyBanned:   map[string]int{},
		statsPath:     filepath.Join(dataDir(), "fw_stats.json"),
	}
	st.loadStats()
	app.FW = st
	envGlobalRPM := envInt("WX_GLOBAL_RPM", 0)
	envGlobalConc := envInt("WX_GLOBAL_MAX_CONCURRENT", 0)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := fwIPKey(r)
		subnet := ""
		if key != "" {
			subnet = ipSubnetKey(key)
		}
		now := time.Now().UTC()

		globalRPM := envGlobalRPM
		if globalRPM < 100 {
			globalRPM = max(12000, app.Sec.FwRequestsPerMinute*12)
		}
		globalConc := envGlobalConc
		if globalConc < 16 {
			globalConc = max(4096, app.Sec.FwMaxConcurrent*64)
		}

		st.mu.Lock()
		if key != "" {
			st.lastActive[key] = now
		}
		if st.globalHit.WindowStart.IsZero() || now.Sub(st.globalHit.WindowStart) >= time.Minute {
			st.globalHit = fwHit{Reqs: 1, WindowStart: now}
		} else {
			st.globalHit.Reqs++
		}
		st.globalConcurrent++
		overGlobalRate := st.globalHit.Reqs > globalRPM
		overGlobalConc := st.globalConcurrent > globalConc
		if overGlobalRate || overGlobalConc {
			st.globalConcurrent = max(0, st.globalConcurrent-1)
			st.countBlockedLocked(now)
			retry := int(math.Ceil(st.globalHit.WindowStart.Add(time.Minute).Sub(now).Seconds()))
			st.mu.Unlock()
			reason := "global-rate-limit"
			if overGlobalConc {
				reason = "global-max-concurrent"
				retry = 2
			}
			fwReject(w, app, retry, reason, "global")
			st.cleanup(now)
			return
		}
		defer func() {
			st.mu.Lock()
			st.globalConcurrent = max(0, st.globalConcurrent-1)
			st.mu.Unlock()
		}()

		if key == "" {
			st.mu.Unlock()
			next.ServeHTTP(w, r)
			return
		}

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
		nKey := ""
		if subnet != "" {
			nKey = "net:" + subnet
			if until, ok := st.bannedUntil[nKey]; ok {
				if now.Before(until) {
					st.countBlockedLocked(now)
					st.mu.Unlock()
					retry := int(math.Ceil(until.Sub(now).Seconds()))
					fwReject(w, app, retry, "subnet-banned", key)
					st.cleanup(now)
					return
				}
				delete(st.bannedUntil, nKey)
			}
		}

		if honeyFW.isBanned(key, now) || (nKey != "" && honeyFW.isBanned(nKey, now)) {
			st.countBlockedLocked(now)
			st.mu.Unlock()
			fwReject(w, app, 60, "honey-banned", key)
			st.cleanup(now)
			return
		}

		st.concurrent[key]++
		conc := st.concurrent[key]
		overConcurrent := conc > max(2, app.Sec.FwMaxConcurrent)
		if nKey != "" {
			st.netConcurrent[subnet]++
		}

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

		overNetRate, overNetBandwidth, overNetConc := false, false, false
		if nKey != "" {
			nh, nok := st.netHits[subnet]
			if !nok || now.Sub(nh.WindowStart) >= time.Minute {
				nh = fwHit{Reqs: 1, WindowStart: now}
			} else {
				nh.Reqs++
			}
			st.netHits[subnet] = nh
			overNetRate = nh.Reqs > max(300, app.Sec.FwRequestsPerMinute*3)
			overNetBandwidth = nh.Bytes > max(4<<20, app.Sec.FwBytesPerMinute*4)
			overNetConc = st.netConcurrent[subnet] > max(8, app.Sec.FwMaxConcurrent*3)
			if nr := int(math.Ceil(nh.WindowStart.Add(time.Minute).Sub(now).Seconds())); nr > retry {
				retry = nr
			}
		}

		if overConcurrent || overRate || overBandwidth || overNetRate || overNetBandwidth || overNetConc {
			st.concurrent[key] = max(0, st.concurrent[key]-1)
			if nKey != "" {
				st.netConcurrent[subnet] = max(0, st.netConcurrent[subnet]-1)
			}
			st.countBlockedLocked(now)
			reason := "rate-limit"
			switch {
			case overConcurrent:
				reason = "max-concurrent"
			case overBandwidth:
				reason = "bandwidth"
			case overNetConc:
				reason = "subnet-max-concurrent"
			case overNetRate || overNetBandwidth:
				reason = "subnet-rate-limit"
			}

			if overConcurrent || overRate || overBandwidth {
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
			}

			if nKey != "" && (overNetRate || overNetBandwidth || overNetConc) {
				nd, ok := st.deny[nKey]
				if !ok || now.Sub(nd.WindowStart) >= time.Minute {
					nd = fwDeny{Count: 1, WindowStart: now}
				} else {
					nd.Count++
				}
				st.deny[nKey] = nd
				if nd.Count >= max(2, app.Sec.FwBanThreshold*2) {
					banMin := max(1, app.Sec.FwBanMinutes/2)
					banEnd := now.Add(time.Duration(banMin) * time.Minute)
					if old, ok := st.bannedUntil[nKey]; !ok || old.Before(banEnd) {
						st.bannedUntil[nKey] = banEnd
					}
					st.countBannedLocked(now)
					delete(st.deny, nKey)
					app.Log.Write("firewall", map[string]any{
						"ts":      Now(),
						"ip":      key,
						"subnet":  subnet,
						"reason":  "subnet-ban",
						"minutes": banMin,
					})
				}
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
				if subnet != "" {
					nh, nok := st.netHits[subnet]
					if !nok || now.Sub(nh.WindowStart) >= time.Minute {
						nh = fwHit{Reqs: 0, Bytes: bytesOut, WindowStart: now}
					} else {
						nh.Bytes += bytesOut
					}
					st.netHits[subnet] = nh
				}
			}
			st.concurrent[key] = max(0, st.concurrent[key]-1)
			if subnet != "" {
				st.netConcurrent[subnet] = max(0, st.netConcurrent[subnet]-1)
			}
			st.mu.Unlock()
			st.cleanup(now)
		}()
		next.ServeHTTP(counter, r)
	})
}

func ipSubnetKey(ipStr string) string {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return ""
	}
	if v4 := ip.To4(); v4 != nil {
		return "v4:" + v4.Mask(net.CIDRMask(24, 32)).String() + "/24"
	}
	return "v6:" + ip.Mask(net.CIDRMask(64, 128)).String() + "/64"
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
	for k, v := range st.netHits {
		if now.Sub(v.WindowStart) > stale {
			delete(st.netHits, k)
		}
	}
	for k, v := range st.netConcurrent {
		if v <= 0 {
			delete(st.netConcurrent, k)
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

func (s *honeyFirewallState) recordHoneyHit(ip string, sec *SecuritySettings) bool {
	if ip == "" || sec == nil {
		return false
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
		newBan := false
		if old, ok := s.bannedUntil[ip]; !ok || old.Before(banEnd) {
			newBan = !ok || !old.After(now)
			s.bannedUntil[ip] = banEnd
		}
		delete(s.hits, ip)
		if newBan {
			return true
		}
	}
	if len(s.hits) > 10000 {
		for k, v := range s.hits {
			if now.Sub(v.WindowStart) > 5*time.Minute {
				delete(s.hits, k)
			}
		}
	}
	return false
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
	ipHits    map[string]rlEntry
	netHits   map[string]rlEntry
	lastClean int64
}

func mwAuthRateLimit(app *App, next http.Handler) http.Handler {
	st := &authRateState{ipHits: map[string]rlEntry{}, netHits: map[string]rlEntry{}}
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
		subnet := ipSubnetKey(ip)

		st.mu.Lock()
		e := apiBump(st.ipHits, ip, now)
		over := e.Count > limit
		retry := int(math.Ceil(e.WindowStart.Add(time.Minute).Sub(now).Seconds()))
		if subnet != "" {
			ne := apiBump(st.netHits, subnet, now)
			if ne.Count > max(30, limit*3) {
				over = true
			}
			if nr := int(math.Ceil(ne.WindowStart.Add(time.Minute).Sub(now).Seconds())); nr > retry {
				retry = nr
			}
		}
		if len(st.ipHits) > 5000 || len(st.netHits) > 5000 {
			if now.Unix()-st.lastClean >= 30 {
				st.lastClean = now.Unix()
				cleanupStaleRL(st.ipHits, now)
				cleanupStaleRL(st.netHits, now)
			}
		}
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
	netHits   map[string]rlEntry
	lastClean int64
}

func mwApiRateLimit(app *App, next http.Handler) http.Handler {
	st := &apiRateState{
		ipHits:   map[string]rlEntry{},
		userHits: map[string]rlEntry{},
		netHits:  map[string]rlEntry{},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if !pathHasPrefix(p, "/api") || pathHasPrefix(p, "/api/auth") || p == "/api/status" {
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
		subnet := ipSubnetKey(ip)
		var netEntry rlEntry
		if subnet != "" {
			netEntry = apiBump(st.netHits, subnet, now)
		}

		blockedIp, retryIp := apiOverLimit(ipEntry, max(10, app.Sec.ApiPerMinute), now)
		blockedUser := false
		retryUser := 0
		if sub != "" {
			blockedUser, retryUser = apiOverLimit(userEntry, max(10, app.Sec.ApiPerMinute), now)
		}
		blockedNet := false
		retryNet := 0
		if subnet != "" {
			blockedNet, retryNet = apiOverLimit(netEntry, max(60, app.Sec.ApiPerMinute*3), now)
		}

		if (len(st.ipHits) > 5000 || len(st.userHits) > 5000 || len(st.netHits) > 5000) && now.Unix()-st.lastClean >= 30 {
			st.lastClean = now.Unix()
			cleanupStaleRL(st.ipHits, now)
			cleanupStaleRL(st.userHits, now)
			cleanupStaleRL(st.netHits, now)
		}
		st.mu.Unlock()

		if blockedIp || blockedUser || blockedNet {
			retry := retryIp
			if retryUser > retry {
				retry = retryUser
			}
			if retryNet > retry {
				retry = retryNet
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

func cleanupStaleRL(m map[string]rlEntry, now time.Time) {
	for k, v := range m {
		if now.Sub(v.WindowStart) > 5*time.Minute {
			delete(m, k)
		}
	}
}

const (
	statusRateIPPerMin  = 40
	statusRateNetPerMin = 300
)

type statusRateState struct {
	mu        sync.Mutex
	ipHits    map[string]rlEntry
	netHits   map[string]rlEntry
	lastClean int64
}

func mwStatusRateLimit(app *App, next http.Handler) http.Handler {
	st := &statusRateState{ipHits: map[string]rlEntry{}, netHits: map[string]rlEntry{}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/status" {
			next.ServeHTTP(w, r)
			return
		}
		ip := clientIP(r)
		now := time.Now().UTC()
		st.mu.Lock()
		e := apiBump(st.ipHits, ip, now)
		over, retry := apiOverLimit(e, statusRateIPPerMin, now)
		if subnet := ipSubnetKey(ip); subnet != "" {
			ne := apiBump(st.netHits, subnet, now)
			netOver, netRetry := apiOverLimit(ne, statusRateNetPerMin, now)
			over = over || netOver
			if netRetry > retry {
				retry = netRetry
			}
		}
		if len(st.ipHits) > 5000 || len(st.netHits) > 5000 {
			if now.Unix()-st.lastClean >= 30 {
				st.lastClean = now.Unix()
				cleanupStaleRL(st.ipHits, now)
				cleanupStaleRL(st.netHits, now)
			}
		}
		st.mu.Unlock()

		if over {
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "刷新过于频繁，请稍后再试"})
			if app != nil && app.Log != nil {
				app.Log.Write("firewall", map[string]any{
					"ts": Now(), "result": "status-rate-limit", "ip": ip, "retry": retry,
				})
			}
			return
		}
		next.ServeHTTP(w, r)
	})
}

func mwUserInvalidation(app *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sub := currentUserID(r)
		if sub == "" {
			next.ServeHTTP(w, r)
			return
		}

		reject := false
		app.Store.RLock()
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
		app.Store.RUnlock()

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
	"/api/status",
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

var blockedBotUA = []string{
	"curl/", "wget/", "python-requests", "python-urllib", "aiohttp", "httpx/", "go-http-client",
	"java/", "okhttp", "apache-httpclient", "scrapy", "postmanruntime", "insomnia",
	"headlesschrome", "phantomjs", "selenium", "puppeteer", "playwright", "webdriver",
	"libwww-perl", "nmap", "masscan", "sqlmap", "nikto", "zgrab", "nuclei", "nessus",
	"axios/", "node-fetch", "undici", "got (", "http.rb", "ruby", "perl",
}

func looksLikeScriptUA(ua string) bool {
	lower := strings.ToLower(strings.TrimSpace(ua))
	for _, tok := range blockedBotUA {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	return false
}

func mwScriptGuard(app *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/health" || p == "/api/health" {
			next.ServeHTTP(w, r)
			return
		}
		if app != nil && app.Honey != nil && app.Honey.MatchLure(p) != nil {
			next.ServeHTTP(w, r)
			return
		}
		if len(r.URL.Path) > 2048 || len(r.URL.RawQuery) > 8192 {
			fail(w, http.StatusRequestURITooLong, "请求地址过长")
			return
		}
		ua := strings.TrimSpace(r.UserAgent())
		if ua == "" || len(ua) > 512 || looksLikeScriptUA(ua) {
			w.Header().Set("Retry-After", "30")
			fail(w, http.StatusForbidden, "仅允许浏览器访问")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type adminRateState struct {
	mu        sync.Mutex
	hits      map[string]rlEntry
	lastClean int64
}

func mwAdminRateLimit(next http.Handler) http.Handler {
	st := &adminRateState{hits: map[string]rlEntry{}}
	limit := envInt("WX_ADMIN_RPM", 600)
	if limit < 60 {
		limit = 60
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := clientIP(r)
		if ip == "" {
			ip = "local"
		}
		now := time.Now().UTC()
		st.mu.Lock()
		e := apiBump(st.hits, ip, now)
		over := e.Count > limit
		retry := int(math.Ceil(e.WindowStart.Add(time.Minute).Sub(now).Seconds()))
		if len(st.hits) > 500 && now.Unix()-st.lastClean >= 30 {
			st.lastClean = now.Unix()
			for k, v := range st.hits {
				if now.Sub(v.WindowStart) > 5*time.Minute {
					delete(st.hits, k)
				}
			}
		}
		st.mu.Unlock()
		if over {
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "管理端请求过于频繁，请稍后再试"})
			return
		}
		next.ServeHTTP(w, r)
	})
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
		if honeyFW.recordHoneyHit(ip, app.Sec) {
			app.FW.noteBan(time.Now().UTC())
			app.Log.Write("firewall", map[string]any{
				"ts":      Now(),
				"ip":      ip,
				"reason":  "honeypot-ban",
				"minutes": app.Sec.FwBanMinutes,
			})
		}
		if sk := ipSubnetKey(ip); sk != "" {
			if honeyFW.recordHoneyHit("net:"+sk, app.Sec) {
				app.FW.noteBan(time.Now().UTC())
			}
		}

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
