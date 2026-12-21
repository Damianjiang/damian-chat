package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type captchaEntry struct {
	Code      string
	Ip        string
	ExpiresAt time.Time
}

type CaptchaService struct {
	mu        sync.Mutex
	entries   map[string]*captchaEntry
	app       *App
	lastClean time.Time
}

func NewCaptchaService(a *App) *CaptchaService {
	return &CaptchaService{entries: map[string]*captchaEntry{}, app: a}
}

func (c *CaptchaService) Generate(ip string) (id, dataURL string) {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 5)
	for i := range buf {
		buf[i] = chars[randomInt(len(chars))]
	}
	code := string(buf)
	id = randomToken(16)

	c.mu.Lock()
	c.cleanupLocked()
	if len(c.entries) >= 20000 {
		n := 0
		for k := range c.entries {
			delete(c.entries, k)
			n++
			if n >= 5000 {
				break
			}
		}
	}
	c.entries[id] = &captchaEntry{Code: code, Ip: ip, ExpiresAt: time.Now().UTC().Add(5 * time.Minute)}
	c.mu.Unlock()

	dataURL = "data:image/png;base64," + base64.StdEncoding.EncodeToString(renderCaptcha(code))
	return id, dataURL
}

func (c *CaptchaService) Verify(id, code, ip string) bool {
	id = strings.TrimSpace(id)
	code = strings.TrimSpace(code)
	if id == "" || code == "" || len(id) > 64 || len(code) > 16 {
		return false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[id]
	if !ok {
		return false
	}
	delete(c.entries, id)
	if e.ExpiresAt.Before(time.Now().UTC()) {
		return false
	}
	if e.Ip != ip {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(strings.ToUpper(e.Code)), []byte(strings.ToUpper(code))) == 1
}

func (c *CaptchaService) cleanupLocked() {
	now := time.Now().UTC()
	if !c.lastClean.IsZero() && now.Sub(c.lastClean) < 10*time.Second {
		return
	}
	c.lastClean = now
	for k, v := range c.entries {
		if v.ExpiresAt.Before(now) {
			delete(c.entries, k)
		}
	}
}

var captchaPalette = [][3]byte{
	{0x07, 0xc1, 0x60}, {0x19, 0x76, 0xd2}, {0xe5, 0x39, 0x35},
	{0xfb, 0x8c, 0x00}, {0x8e, 0x24, 0xaa}, {0x00, 0x89, 0x7b},
}

func renderCaptcha(code string) []byte {
	const w, h = 168, 48
	canvas := newRaster(w, h)
	canvas.verticalGradient([3]byte{0xf2, 0xf3, 0xf5}, [3]byte{0xe4, 0xe7, 0xeb})

	// 5 条干扰线 + 更密的噪点，提高脚本模板匹配/OCR 难度（正常用户仍可辨认）。
	for i := 0; i < 5; i++ {
		col := captchaPalette[randomInt(len(captchaPalette))]
		canvas.line(
			float64(randomInt(w)), float64(randomInt(h)),
			float64(randomInt(w)), float64(randomInt(h)),
			1.2, col[0], col[1], col[2], 0.4)
	}

	for i := 0; i < len(code); i++ {
		col := captchaPalette[randomInt(len(captchaPalette))]
		strokeFontDraw(canvas, rune(code[i]),
			8+float64(i*31), 9+float64(randomIntRange(-4, 4)),
			1.02+float64(randomIntRange(-10, 12))/100.0,
			float64(randomIntRange(-26, 26)), 1.5,
			col[0], col[1], col[2], 0.94, 2.3)
	}

	// 叠在字符上的细干扰线与噪点
	for i := 0; i < 2; i++ {
		col := captchaPalette[randomInt(len(captchaPalette))]
		canvas.line(
			float64(randomInt(w)), float64(randomInt(h)),
			float64(randomInt(w)), float64(randomInt(h)),
			1.0, col[0], col[1], col[2], 0.28)
	}
	canvas.noise(70, 0xbd, 0xc1, 0xc7, 0.7)
	return canvas.toPng()
}

type SliderSample struct {
	X int
	T int64
}

type SliderPassResult int

const (
	SliderPassOK SliderPassResult = iota
	SliderPassNotReady
	SliderPassInvalid
)

type sliderChallenge struct {
	Ip        string
	ExpiresAt time.Time
	IssuedAt  time.Time
	SlotX     int
	SlotY     int
	// 服务端签发时记录的时间锚点，用于校验拖动节奏是否真人（脚本常整段匀速伪造）
	FirstMoveAt time.Time
	SampleGaps  []int64
}

type sliderPassGrant struct {
	Ip        string
	ExpiresAt time.Time
	GrantedAt time.Time
}

const (
	challengeTtl      = 2 * time.Minute
	passTtl           = 90 * time.Second
	failWindow        = 15 * time.Minute
	lockout           = 15 * time.Minute
	maxFails          = 5
	maxOpenChallenges = 5
	passRateWindow    = 10 * time.Minute
	maxPassPerWindow  = 15
	minHoldSeconds    = 1.2
	minDragMillis     = 600
	minSamples        = 8
	maxSamples        = 800
	minDragMs         = 500
	maxDragMs         = 15000
	maxStepPx         = 48
	maxSpeedPxPerMs   = 2.6
	maxBacktrackPx    = 20
	minDistinctSteps  = 6
	minGapVariety     = 4   // 相邻样本时间间隔的种类数，脚本常固定 16ms 步进
	minStutterCount   = 2   // 真人拖动会出现短暂停顿/微回退，脚本匀速少有
	maxStutterGapMs   = 90
	slotSize          = 40
	slotTolerance     = 14
	slotMinX          = 30
	slotMaxX          = 300 - slotSize - 6
	slotMinY          = 24
	slotMaxY          = 150 - slotSize - 22
	captchaRateLimit  = 30
	captchaRateWindow = time.Minute
)

var sliderSecret = func() []byte {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return b
}()

func sliderSign(payload string) string {
	h := hmac.New(sha256.New, sliderSecret)
	h.Write([]byte(payload))
	return hex.EncodeToString(h.Sum(nil))
}

type SliderService struct {
	mu          sync.Mutex
	app         *App
	challenges  map[string]*sliderChallenge
	passes      map[string]*sliderPassGrant
	verifyFails map[string][]time.Time
	passTimes   map[string][]time.Time
	openTimes   map[string][]time.Time
	lastClean   time.Time
}

func NewSliderService(a *App) *SliderService {
	return &SliderService{
		app:         a,
		challenges:  map[string]*sliderChallenge{},
		passes:      map[string]*sliderPassGrant{},
		verifyFails: map[string][]time.Time{},
		passTimes:   map[string][]time.Time{},
		openTimes:   map[string][]time.Time{},
	}
}

func (s *SliderService) Issue(ip string) (key, image, piece string) {
	s.mu.Lock()
	s.cleanupLocked()

	if s.isLockedOutLocked(ip) {
		s.mu.Unlock()
		return "", "", ""
	}
	if len(s.challenges) >= 20000 {
		s.mu.Unlock()
		return "", "", ""
	}

	now := time.Now().UTC()
	q := s.openTimes[ip]
	for len(q) > 0 && now.Sub(q[0]) > challengeTtl {
		q = q[1:]
	}
	if len(q) >= maxOpenChallenges {
		s.openTimes[ip] = q
		s.mu.Unlock()
		s.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-challenge-cap", "ip": ip})
		return "", "", ""
	}
	q = append(q, now)
	s.openTimes[ip] = q

	key = randomToken(24)
	slotX := randomIntRange(slotMinX, slotMaxX)
	slotY := randomIntRange(slotMinY, slotMaxY)
	s.challenges[key] = &sliderChallenge{
		Ip:        ip,
		ExpiresAt: now.Add(challengeTtl),
		IssuedAt:  now,
		SlotX:     slotX,
		SlotY:     slotY,
	}
	s.mu.Unlock()
	// 光栅化/PNG 编码/Base64 在锁外做，避免高并发签发时被全局锁串行化。
	image, piece = s.buildChallenge(slotX, slotY)
	return key, image, piece
}

func (s *SliderService) Complete(key, ip string, dragX int, trajectory []SliderSample) (token, reason string) {
	if strings.TrimSpace(key) == "" {
		return "", "invalid"
	}
	if ip == "" {
		ip = ""
	}
	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.isLockedOutLocked(ip) {
		return "", "locked"
	}
	c, ok := s.challenges[key]
	if !ok {
		return "", "invalid"
	}
	delete(s.challenges, key)
	if oq := s.openTimes[ip]; len(oq) > 0 {
		if len(oq) == 1 {
			delete(s.openTimes, ip)
		} else {
			s.openTimes[ip] = oq[1:]
		}
	}
	if c.ExpiresAt.Before(now) {
		return "", "invalid"
	}
	if c.Ip != ip {
		return "", "invalid"
	}

	dropX := dragX
	samples := trajectory
	if samples == nil {
		samples = []SliderSample{}
	}

	reject := s.trajectoryRejectReason(c, samples, dropX, now)
	if reject == "" {
		if math.Abs(float64(dropX-c.SlotX)) > slotTolerance {
			reject = "drop-miss"
		}
	}
	if reject != "" {
		s.recordFailLocked(ip)
		dragMs := int64(0)
		if len(samples) > 0 {
			dragMs = samples[len(samples)-1].T
		}
		s.app.Log.Write("auth", map[string]any{
			"ts":      Now(),
			"result":  "slider-rejected",
			"ip":      ip,
			"reason":  reject,
			"dragX":   dragX,
			"samples": len(samples),
			"dragMs":  dragMs,
		})
		return "", reject
	}

	q := s.passTimes[ip]
	for len(q) > 0 && now.Sub(q[0]) > passRateWindow {
		q = q[1:]
	}
	if len(q) >= maxPassPerWindow {
		s.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-pass-rate", "ip": ip})
		return "", "rate"
	}
	q = append(q, now)
	s.passTimes[ip] = q

	delete(s.verifyFails, ip)

	nonce := randomToken(16)
	expiresAt := now.Add(passTtl)
	expires := expiresAt.Unix()
	s.passes[nonce] = &sliderPassGrant{Ip: ip, ExpiresAt: expiresAt, GrantedAt: now}
	s.cleanupLocked()

	token = fmt.Sprintf("%d.%s.%s", expires, nonce, sliderSign(fmt.Sprintf("%s|%s|%d", nonce, ip, expires)))
	return token, ""
}

func (s *SliderService) trajectoryRejectReason(c *sliderChallenge, samples []SliderSample, dropX int, now time.Time) string {
	if now.Sub(c.IssuedAt).Milliseconds() < minDragMillis {
		return "too-fast-after-issue"
	}
	if len(samples) < minSamples || len(samples) > maxSamples {
		return "samples"
	}
	if samples[0].X < -2 || samples[0].X > 2 {
		return "start"
	}
	if math.Abs(float64(samples[len(samples)-1].X-dropX)) > 1 {
		return "end-mismatch"
	}

	duration := samples[len(samples)-1].T
	if duration < minDragMs || duration > maxDragMs {
		return "duration"
	}

	backtrack := 0
	last := samples[0]
	distinct := map[int]struct{}{}
	gapKinds := map[int64]struct{}{}
	stutters := 0
	for i := 1; i < len(samples); i++ {
		cur := samples[i]
		if cur.T < last.T {
			return "time-regress"
		}
		dx := cur.X - last.X
		dt := cur.T - last.T
		if intAbs(dx) > maxStepPx {
			return "teleport"
		}
		if dt == 0 && intAbs(dx) > 2 {
			return "teleport"
		}
		if dt > 0 && math.Abs(float64(dx)/float64(dt)) > maxSpeedPxPerMs {
			return "speed"
		}
		if dx < 0 {
			backtrack -= dx
		}
		// 真人拖动有停顿：相邻样本间隔会明显拉长；脚本多为固定 16ms 步进
		if dt > maxStutterGapMs {
			stutters++
		}
		if dt > 0 {
			gapKinds[dt/16] = struct{}{}
		}
		if i >= 2 && dt > 0 {
			distinct[dx] = struct{}{}
		}
		last = cur
	}
	if backtrack > maxBacktrackPx {
		return "backtrack"
	}
	// 恒速机器签名：步长与时间间隔都应有多样性；等距匀速 = 脚本
	if len(samples) >= 8 && len(distinct) < minDistinctSteps && backtrack == 0 {
		return "machine"
	}
	if len(gapKinds) < minGapVariety {
		return "uniform-gaps"
	}
	if stutters < minStutterCount && backtrack == 0 {
		return "no-human-pause"
	}
	return ""
}

func (s *SliderService) ConsumePass(token, ip string) SliderPassResult {
	if strings.TrimSpace(token) == "" {
		return SliderPassInvalid
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return SliderPassInvalid
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return SliderPassInvalid
	}
	now := time.Now().UTC()
	if expires < now.Unix() {
		return SliderPassInvalid
	}

	// 先验签（常量时间比较，防时序攻击）
	expected := sliderSign(fmt.Sprintf("%s|%s|%d", parts[1], ip, expires))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[2])) != 1 {
		return SliderPassInvalid
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	grant, ok := s.passes[parts[1]]
	if !ok {
		return SliderPassInvalid
	}
	// 延时门：签发后 ≥MinHoldSeconds 才可消费；token 不消费，真人稍后重试仍可用。
	if now.Sub(grant.GrantedAt).Seconds() < minHoldSeconds {
		return SliderPassNotReady
	}
	delete(s.passes, parts[1])
	if grant.ExpiresAt.Before(now) {
		return SliderPassInvalid
	}
	if grant.Ip != ip {
		return SliderPassInvalid
	}
	return SliderPassOK
}

func (s *SliderService) IsLockedOut(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked()
	return s.isLockedOutLocked(ip)
}

func (s *SliderService) Prune() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cleanupLocked()
}

func (s *SliderService) isLockedOutLocked(ip string) bool {
	q, ok := s.verifyFails[ip]
	if !ok {
		return false
	}
	now := time.Now().UTC()
	for len(q) > 0 && now.Sub(q[0]) > failWindow {
		q = q[1:]
	}
	s.verifyFails[ip] = q
	if len(q) < maxFails {
		return false
	}
	// 锁定到期判定：最早一次失败距现在超过锁定时长即解锁
	if now.Sub(q[0]) > lockout {
		delete(s.verifyFails, ip)
		return false
	}
	return true
}

func (s *SliderService) recordFailLocked(ip string) {
	q := s.verifyFails[ip]
	q = append(q, time.Now().UTC())
	s.verifyFails[ip] = q
	if len(q) >= maxFails {
		s.app.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-lockout", "ip": ip, "fails": len(q)})
	}
}

func (s *SliderService) cleanupLocked() {
	now := time.Now().UTC()
	if !s.lastClean.IsZero() && now.Sub(s.lastClean) < 5*time.Second {
		return
	}
	s.lastClean = now
	for k, v := range s.challenges {
		if v.ExpiresAt.Before(now) {
			delete(s.challenges, k)
		}
	}
	for k, v := range s.passes {
		if v.ExpiresAt.Before(now) {
			delete(s.passes, k)
		}
	}
	for k, q := range s.verifyFails {
		if len(q) == 0 {
			delete(s.verifyFails, k)
			continue
		}
		if now.Sub(q[0]).Minutes() > 20 {
			delete(s.verifyFails, k)
		}
	}
	for k, q := range s.passTimes {
		if len(q) == 0 || now.Sub(q[0]).Minutes() > 11 {
			delete(s.passTimes, k)
		}
	}
	for k, q := range s.openTimes {
		if len(q) == 0 || now.Sub(q[len(q)-1]) > challengeTtl {
			delete(s.openTimes, k)
		}
	}
}

func (s *SliderService) buildChallenge(slotX, slotY int) (image, piece string) {
	var canvas *raster
	if rgba := s.app.SliderBgs.PickRandomRGBA(); len(rgba) == 300*150*4 {
		canvas = newRasterRGBA(300, 150, rgba)
	}
	if canvas == nil {
		canvas = proceduralGradient()
	}

	// 拼块图取自真缺口区域的原始像素，真人靠图案拼合辨认；脚本只能通过图像匹配去找，无法靠独特色值定位。
	pieceCanvas := newRaster(slotSize, slotSize)
	for dy := 0; dy < slotSize; dy++ {
		for dx := 0; dx < slotSize; dx++ {
			src := ((slotY+dy)*300 + (slotX+dx)) * 4
			dst := (dy*slotSize + dx) * 4
			copy(pieceCanvas.px[dst:dst+4], canvas.px[src:src+4])
		}
	}
	// 拼块加白色描边，与背景缺口的内白边呼应
	pieceCanvas.strokeRoundRect(0, 0, slotSize, slotSize, 8, 2.0, 255, 255, 255, 0.9)

	// 缺口形状用暗色凹陷 + 白色内描边，不引入任何图中不会自然出现的颜色。
	// 同时画若干外观一致的假缺口（decoy），真人靠拼块图案拼合识别真缺口，脚本无法靠颜色/特征单点定位。
	slots := [][2]int{{slotX, slotY}}
	for attempt := 0; attempt < 24 && len(slots) < 3; attempt++ {
		dx := randomIntRange(slotMinX, slotMaxX)
		dy := randomIntRange(slotMinY, slotMaxY)
		// 矩形不重叠即可：x 或 y 方向任一拉开一个块宽，避免视觉混淆
		ok := true
		for _, p := range slots {
			if math.Abs(float64(dx-p[0])) < slotSize*1.4 && math.Abs(float64(dy-p[1])) < slotSize*1.4 {
				ok = false
				break
			}
		}
		if ok {
			slots = append(slots, [2]int{dx, dy})
		}
	}
	for _, p := range slots {
		x, y := p[0], p[1]
		canvas.fillRoundRect(float64(x), float64(y), slotSize, slotSize, 8, 12, 14, 20, 0.42)
		canvas.strokeRoundRect(float64(x), float64(y), slotSize, slotSize, 8, 2.0, 245, 246, 248, 0.85)
		canvas.strokeRoundRect(float64(x)+3, float64(y)+3, slotSize-6, slotSize-6, 5, 1.5, 90, 96, 104, 0.5)
	}

	image = "data:image/png;base64," + base64.StdEncoding.EncodeToString(canvas.toPng())
	piece = "data:image/png;base64," + base64.StdEncoding.EncodeToString(pieceCanvas.toPng())
	return image, piece
}

func proceduralGradient() *raster {
	canvas := newRaster(300, 150)
	top := [3]byte{byte(randomIntRange(150, 205)), byte(randomIntRange(150, 205)), byte(randomIntRange(150, 205))}
	bottom := [3]byte{byte(randomIntRange(120, 175)), byte(randomIntRange(120, 175)), byte(randomIntRange(120, 175))}
	canvas.verticalGradient(top, bottom)

	blobs := randomIntRange(2, 3)
	for i := 0; i < blobs; i++ {
		col := [3]byte{byte(randomIntRange(170, 230)), byte(randomIntRange(170, 230)), byte(randomIntRange(170, 230))}
		canvas.softBlob(
			float64(randomIntRange(30, 270)), float64(randomIntRange(20, 130)),
			float64(randomIntRange(45, 85)), col[0], col[1], col[2], 0.10)
	}
	canvas.noise(220, 255, 255, 255, 0.05)
	return canvas
}

func registerSliderRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("POST /api/captcha/init", func(w http.ResponseWriter, r *http.Request) {
		a.sliderInit(w, r)
	})
	mux.HandleFunc("POST /api/captcha/verify", func(w http.ResponseWriter, r *http.Request) {
		a.sliderVerify(w, r)
	})
}

func (a *App) captchaRateLimited(w http.ResponseWriter, ip string) bool {
	var retry int
	over := a.ActionRL.IsOverLimit("captcha", ip, captchaRateLimit, captchaRateWindow, &retry)
	if !over {
		if sk := ipSubnetKey(ip); sk != "" {
			over = a.ActionRL.IsOverLimit("captcha", "net:"+sk, 120, captchaRateWindow, &retry)
		}
	}
	if over {
		if retry < 1 {
			retry = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ret":  map[string]any{"code": 429, "msg": fmt.Sprintf("操作过于频繁，%d 秒后再试", retry)},
			"data": nil,
		})
		return true
	}
	return false
}

func (a *App) sliderInit(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if a.captchaRateLimited(w, ip) {
		return
	}
	key, image, piece := a.Slider.Issue(ip)
	if key == "" || image == "" || piece == "" {
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-issue-denied", "ip": ip})
		locked := a.Slider.IsLockedOut(ip)
		msg := "挑战获取过于频繁，请稍后再试"
		if locked {
			msg = "失败次数过多，请 15 分钟后再试"
		}
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ret":  map[string]any{"code": 429, "msg": msg},
			"data": nil,
		})
		return
	}
	ok(w, map[string]any{
		"ret":  map[string]any{"code": 200},
		"data": map[string]any{"key": key, "image": image, "piece": piece},
	})
}

func (a *App) sliderVerify(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if a.Slider.IsLockedOut(ip) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ret":  map[string]any{"code": 429, "msg": "失败次数过多，请 15 分钟后再试"},
			"data": nil,
		})
		return
	}
	if a.captchaRateLimited(w, ip) {
		return
	}

	var req struct {
		Key        *string        `json:"key"`
		DragX      *int           `json:"dragX"`
		Trajectory []SliderSample `json:"trajectory"`
	}
	_ = readJSON(r, &req)

	key := ""
	if req.Key != nil {
		key = *req.Key
	}
	dragX := 0
	if req.DragX != nil {
		dragX = *req.DragX
	}

	token, reason := a.Slider.Complete(key, ip, dragX, req.Trajectory)
	if token == "" {
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "slider-fail", "ip": ip})
		msg := "验证未通过，已换一张，请重试"
		if reason == "drop-miss" {
			msg = "没有对准缺口，把压块拖到缺口附近再松手"
		}
		ok(w, map[string]any{
			"ret":  map[string]any{"code": 400, "msg": msg},
			"data": nil,
		})
		return
	}
	ok(w, map[string]any{
		"ret":  map[string]any{"code": 200},
		"data": map[string]any{"passToken": token},
	})
}
