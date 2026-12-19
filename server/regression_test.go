package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// 文件下载票据必须绑定真实会话（UUID sid 经 HMAC 标签写入），修复过把 UUID 当 32 位 fileId 校验导致所有票据失效的回归。
func TestFileTicketRoundTripBindsSession(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	s := NewDataStore()
	defer s.Close()
	sid := newGUID()
	s.Lock()
	s.Users["u1"] = &User{Id: "u1", WxId: "wxu1"}
	s.LoginSessions["u1"] = []*LoginSession{{Id: sid}}
	s.Unlock()
	app := &App{Store: s}

	const fileID = "0123456789abcdef0123456789abcdef"
	const ip = "203.0.113.9"

	ticket := app.signTicket(fileID, "u1", sid, ip)
	if strings.Contains(ticket, sid) {
		t.Fatal("ticket URL must not contain the raw session id")
	}
	if got := app.verifyTicket(fileID, ticket, ip); got != "u1" {
		t.Fatalf("valid ticket rejected: got %q", got)
	}
	if got := app.verifyTicket(fileID, ticket, "203.0.113.10"); got != "" {
		t.Fatalf("ticket accepted from a different IP: %q", got)
	}
	if got := app.verifyTicket("ffffffffffffffffffffffffffffffff", ticket, ip); got != "" {
		t.Fatalf("ticket accepted for a different file: %q", got)
	}
	if got := app.verifyTicket(fileID, ticket+".x", ip); got != "" {
		t.Fatalf("tampered ticket accepted: %q", got)
	}
	if got := app.signTicket(fileID, "u1", "", ip); got != "" {
		if uid := app.verifyTicket(fileID, got, ip); uid != "" {
			t.Fatalf("ticket without session accepted: %q", uid)
		}
	}

	// 设备被踢下线（会话被移除）后，已签发的票据应立即失效。
	s.Lock()
	s.LoginSessions["u1"] = nil
	s.Unlock()
	if got := app.verifyTicket(fileID, ticket, ip); got != "" {
		t.Fatalf("ticket accepted after session ended: %q", got)
	}
}

// 端到端验证：无 Authorization 头的 <img>/下载请求凭票据可读，会话结束后立即 401。
func TestFileDownloadWithSignedTicket(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	const fileID = "0123456789abcdef0123456789abcdef"
	const ip = "198.51.100.7"
	dir := filepath.Join(tmp, "data", "files")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(dir, fileID+".txt")
	if err := os.WriteFile(filePath, []byte("hello ticket"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewDataStore()
	defer s.Close()
	sid := newGUID()
	s.Lock()
	s.Users["u1"] = &User{Id: "u1", WxId: "wxu1"}
	s.LoginSessions["u1"] = []*LoginSession{{Id: sid}}
	s.Files[fileID] = &FileMeta{Id: fileID, FileName: "a.txt", Path: filePath, UploaderId: "u1", ContentType: "text/plain", Kind: "file"}
	s.Unlock()

	app := &App{Store: s, Files: &FileStore{Config: FileStorageConfig{}}, Log: NewLogService(tmp)}
	defer app.Log.Close()

	ticket := app.signTicket(fileID, "u1", sid, ip)
	doGet := func(tk string) *httptest.ResponseRecorder {
		target := "/api/files/" + fileID
		if tk != "" {
			target += "?t=" + url.QueryEscape(tk)
		}
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = ip + ":12345"
		req.SetPathValue("id", fileID)
		rec := httptest.NewRecorder()
		app.handleFileDownload(rec, req)
		return rec
	}
	if rec := doGet(ticket); rec.Code != http.StatusOK || rec.Body.String() != "hello ticket" {
		t.Fatalf("ticket download failed: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := doGet(""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("download without credentials should be 401, got %d", rec.Code)
	}
	s.Lock()
	s.LoginSessions["u1"] = nil
	s.Unlock()
	if rec := doGet(ticket); rec.Code != http.StatusUnauthorized {
		t.Fatalf("download after session ended should be 401, got %d", rec.Code)
	}
}

// 消息历史在读锁下取快照、锁外序列化：校验分页、越权与系统通知路径均正常。
func TestMessageHistoryReadLockSnapshot(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	s := NewDataStore()
	defer s.Close()
	s.Lock()
	s.Users["u1"] = &User{Id: "u1", WxId: "wxu1"}
	s.Users["u2"] = &User{Id: "u2", WxId: "wxu2"}
	s.Users["u3"] = &User{Id: "u3", WxId: "wxu3"}
	conv := newConversation("c1")
	conv.Kind = "private"
	conv.Members = []string{"u1", "u2"}
	s.Conversations["c1"] = conv
	for i := 0; i < 5; i++ {
		m := &Message{Id: "m" + string(rune('0'+i)), ConversationId: "c1", SenderId: "u2", Type: "text", Content: "hi", CreatedAt: Now()}
		s.Messages = append(s.Messages, m)
		s.MsgIndexAdd(m)
	}
	s.Unlock()

	app := &App{Store: s}
	get := func(user, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/api/conversations/c1/messages"+query, nil)
		req = setClaims(req, &Claims{Sub: user})
		req.SetPathValue("conversationId", "c1")
		rec := httptest.NewRecorder()
		app.handleMessageHistory(rec, req)
		return rec
	}

	var page []Message
	rec := get("u1", "?count=2")
	if rec.Code != http.StatusOK {
		t.Fatalf("history status = %d", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].Id != "m3" || page[1].Id != "m4" {
		t.Fatalf("latest page = %+v", page)
	}
	rec = get("u1", "?count=2&beforeId=m3")
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page) != 2 || page[0].Id != "m1" || page[1].Id != "m2" {
		t.Fatalf("cursor page = %+v", page)
	}
	if rec := get("u3", "?count=2"); rec.Code != http.StatusNotFound {
		t.Fatalf("non-member should get 404, got %d", rec.Code)
	}
}

func TestValidEmailRejectsMalformedDomains(t *testing.T) {
	good := []string{"user@qq.com", "a.b+tag@sub.example.co.uk", "x_y-z@mail.example.org"}
	for _, e := range good {
		if !validEmail(e) {
			t.Fatalf("valid email rejected: %q", e)
		}
	}
	bad := []string{
		"", "no-at", "@example.com", "a@", "a@b", "a@b..com", "a@.example.com", "a@example.com.",
		"a..b@example.com", ".a@example.com", "a.@example.com", "a@-example.com", "a@example-.com",
		"a b@example.com", "a@exa mple.com", "a@example.c",
	}
	for _, e := range bad {
		if validEmail(e) {
			t.Fatalf("malformed email accepted: %q", e)
		}
	}
}

func TestEmailCodeLockoutSurvivesResend(t *testing.T) {
	e := NewEmailCodeService(&App{Sec: &SecuritySettings{}})
	key := emailCodeKey("register", "user@example.com")
	e.codes[key] = &emailCodeEntry{Code: "12345678", Purpose: "register", ExpiresAt: time.Now().UTC().Add(time.Minute)}
	for i := 0; i < emailCodeMaxFails; i++ {
		if got := e.Verify("user@example.com", "00000000", "register"); got != "验证码错误" {
			t.Fatalf("attempt %d: unexpected message %q", i+1, got)
		}
	}
	// 连续输错达到上限后，即使重新拿到新验证码也应处于锁定状态。
	e.codes[key] = &emailCodeEntry{Code: "65432100", Purpose: "register", ExpiresAt: time.Now().UTC().Add(time.Minute)}
	if got := e.Verify("user@example.com", "65432100", "register"); !strings.Contains(got, "次数过多") {
		t.Fatalf("locked account accepted a fresh code: %q", got)
	}
}

func TestEmailCodeEightDigitsAndServerCooldown(t *testing.T) {
	tmp := t.TempDir()
	app := &App{
		Sec:   &SecuritySettings{SmtpUser: "sender@qq.com", SmtpPass: "auth-code", SmtpHost: "smtp.qq.com", SmtpPort: 465},
		Log:   NewLogService(tmp),
		Guard: NewLoginGuard(),
		Store: NewDataStore(),
	}
	defer app.Log.Close()
	defer app.Store.Close()
	app.EmailCodes = NewEmailCodeService(app)

	const ip = "192.0.2.77"
	if msg, retry := app.EmailCodes.Send("user@example.com", ip, "login", "zh-Hans", false); msg != "" || retry != 0 {
		t.Fatalf("first send failed: msg=%q retry=%d", msg, retry)
	}
	key := emailCodeKey("login", "user@example.com")
	app.EmailCodes.mu.Lock()
	entry := app.EmailCodes.codes[key]
	app.EmailCodes.mu.Unlock()
	if entry == nil || len(entry.Code) != 8 {
		t.Fatalf("email code should be 8 digits, got %+v", entry)
	}
	for _, c := range entry.Code {
		if c < '0' || c > '9' {
			t.Fatalf("non-digit code %q", entry.Code)
		}
	}
	if remain := app.EmailCodes.Cooldown("user@example.com", ip); remain <= 0 || remain > 60 {
		t.Fatalf("cooldown = %d, want 1..60", remain)
	}
	if remain := app.EmailCodes.Cooldown("user@example.com", "192.0.2.78"); remain != 0 {
		t.Fatalf("other IP should not see cooldown, got %d", remain)
	}
	msg, retry := app.EmailCodes.Send("user@example.com", ip, "login", "zh-Hans", false)
	if msg == "" || retry <= 0 || !strings.Contains(msg, "秒") {
		t.Fatalf("second send should be throttled with retryAfter: msg=%q retry=%d", msg, retry)
	}

	// status 端点返回当前 IP 的剩余冷却秒数（刷新页面后据此恢复倒计时）
	req := httptest.NewRequest(http.MethodGet, "/api/auth/email-code/status?email=user@example.com", nil)
	req.RemoteAddr = ip + ":4321"
	rec := httptest.NewRecorder()
	app.handleEmailCodeStatus(rec, req)
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if cd, _ := resp["cooldown"].(float64); cd <= 0 {
		t.Fatalf("status endpoint cooldown = %v body=%s", resp["cooldown"], rec.Body.String())
	}
}

func TestLogCompressRoundTripAndTail(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	l := NewLogService(tmp)
	defer l.Close()
	l.Write("auth", map[string]any{"ts": Now(), "result": "one"})
	l.Write("auth", map[string]any{"ts": Now(), "result": "two"})
	lines := l.Tail("auth", 10)
	if len(lines) != 2 || !strings.Contains(lines[1], `"two"`) {
		t.Fatalf("tail after async write = %v", lines)
	}

	// 归档压缩后仍能正常读取。
	path := filepath.Join(tmp, "logs", "demo.jsonl")
	if err := os.WriteFile(path, []byte("{\"n\":1}\n{\"n\":2}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	archive := path + ".1.gz"
	if err := compressLogFile(path, archive); err != nil {
		t.Fatalf("compressLogFile: %v", err)
	}
	if fileExists(path) {
		t.Fatal("source log should be removed after compression")
	}
	lines = readLogLines(archive)
	if len(lines) != 2 || !strings.Contains(lines[0], `"n":1`) || !strings.Contains(lines[1], `"n":2`) {
		t.Fatalf("read gzip archive = %v", lines)
	}
	if got := logArchiveNames(filepath.Base(archive)); !got {
		t.Fatal("gz archive should be recognized as a log file")
	}
}

func TestEmailCodeAcceptsSliderPassToken(t *testing.T) {
	tmp := t.TempDir()
	app := &App{
		Sec:   &SecuritySettings{SmtpUser: "sender@qq.com", SmtpPass: "auth-code", SmtpHost: "smtp.qq.com", SmtpPort: 465},
		Log:   NewLogService(tmp),
		Guard: NewLoginGuard(),
		Store: NewDataStore(),
	}
	defer app.Log.Close()
	defer app.Store.Close()
	app.Captcha = NewCaptchaService(app)
	app.Slider = NewSliderService(app)
	app.EmailCodes = NewEmailCodeService(app)

	const ip = "192.0.2.10"
	post := func(body map[string]any) *httptest.ResponseRecorder {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/auth/email-code", strings.NewReader(string(raw)))
		req.RemoteAddr = ip + ":4321"
		// 带正常浏览器指纹，走滑块模式（缺少这些头的请求会被判定为环境异常、要求图形验证码）
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36")
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		req.Header.Set("Sec-Fetch-Mode", "cors")
		req.Header.Set("Sec-Fetch-Dest", "empty")
		rec := httptest.NewRecorder()
		app.handleEmailCode(rec, req)
		return rec
	}
	errMsg := func(rec *httptest.ResponseRecorder) string {
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		s, _ := m["error"].(string)
		return s
	}

	// 既没有滑块票据也没有图形验证码：拒绝。
	if rec := post(map[string]any{"email": "user@example.com", "purpose": "login"}); rec.Code != http.StatusBadRequest || !strings.Contains(errMsg(rec), "滑块") {
		t.Fatalf("missing verification: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// 伪造滑块票据：拒绝。
	if rec := post(map[string]any{"email": "user@example.com", "purpose": "login", "passToken": "9999999999.fake.deadbeef"}); rec.Code != http.StatusBadRequest || !strings.Contains(errMsg(rec), "滑块") {
		t.Fatalf("forged passToken: code=%d body=%s", rec.Code, rec.Body.String())
	}

	// 合法滑块票据：通过人机验证并进入发送流程（login 用途对不存在邮箱静默成功，避免枚举账号）。
	token := grantSliderPass(app, ip)
	rec := post(map[string]any{"email": "user@example.com", "purpose": "login", "passToken": token})
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ok":true`) || !strings.Contains(rec.Body.String(), `"cooldown":60`) {
		t.Fatalf("valid passToken rejected: code=%d body=%s", rec.Code, rec.Body.String())
	}
	// passToken 一次性：重复使用应被拒绝。
	if rec := post(map[string]any{"email": "user@example.com", "purpose": "login", "passToken": token}); rec.Code != http.StatusBadRequest || !strings.Contains(errMsg(rec), "滑块") {
		t.Fatalf("reused passToken accepted: code=%d body=%s", rec.Code, rec.Body.String())
	}
}

func grantSliderPass(app *App, ip string) string {
	nonce := randomToken(12)
	now := time.Now().UTC()
	expiresAt := now.Add(passTtl)
	expires := expiresAt.Unix()
	app.Slider.mu.Lock()
	app.Slider.passes[nonce] = &sliderPassGrant{Ip: ip, ExpiresAt: expiresAt, GrantedAt: now.Add(-2 * time.Second)}
	app.Slider.mu.Unlock()
	return fmt.Sprintf("%d.%s.%s", expires, nonce, sliderSign(fmt.Sprintf("%s|%s|%d", nonce, ip, expires)))
}

func browserLikeRequest(ip string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	req.RemoteAddr = ip + ":5555"
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36")
	req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Sec-Fetch-Mode", "cors")
	req.Header.Set("Sec-Fetch-Dest", "empty")
	return req
}

// 正常浏览器环境走滑块，环境异常（脚本指纹 / 无头 UA / 多次失败 / 滑块锁定）改走图形验证码，且两种模式不能互相绕过。
func TestChallengeModeAndHumanVerification(t *testing.T) {
	tmp := t.TempDir()
	app := &App{
		Sec:   &SecuritySettings{AuthPerMinute: 20, MaxLoginAttempts: 5, LockoutMinutes: 15},
		Log:   NewLogService(tmp),
		Guard: NewLoginGuard(),
		Store: NewDataStore(),
	}
	defer app.Log.Close()
	defer app.Store.Close()
	app.Captcha = NewCaptchaService(app)
	app.Slider = NewSliderService(app)

	const ip = "198.51.100.20"
	if mode := app.challengeModeFor(browserLikeRequest(ip)); mode != challengeSlider {
		t.Fatalf("browser request should use slider, got %q", mode)
	}
	bare := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	bare.RemoteAddr = ip + ":5555"
	if mode := app.challengeModeFor(bare); mode != challengeCaptcha {
		t.Fatalf("script-like request should use captcha, got %q", mode)
	}
	headless := browserLikeRequest(ip)
	headless.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) HeadlessChrome/138.0.0.0 Safari/537.36")
	if mode := app.challengeModeFor(headless); mode != challengeCaptcha {
		t.Fatalf("headless UA should use captcha, got %q", mode)
	}

	mintCaptcha := func(ip, code string) string {
		id, _ := app.Captcha.Generate(ip)
		app.Captcha.mu.Lock()
		app.Captcha.entries[id].Code = code
		app.Captcha.mu.Unlock()
		return id
	}

	// 滑块模式：只交图形验证码不能通过；合法滑块票据通过。
	req := browserLikeRequest(ip)
	cid := mintCaptcha(ip, "ABCD")
	if res := app.verifyHuman(req, cid, "ABCD", "", ip); res.Passed || res.Reason != "slider-missing" {
		t.Fatalf("captcha alone must not pass in slider mode: %+v", res)
	}
	if res := app.verifyHuman(req, "", "", grantSliderPass(app, ip), ip); !res.Passed {
		t.Fatalf("valid slider pass rejected: %+v", res)
	}

	// 图形验证码模式（环境异常）：滑块票据无效；正确图形验证码通过（大小写不敏感）。
	ip2 := "198.51.100.21"
	bare2 := httptest.NewRequest(http.MethodPost, "/api/auth/login", nil)
	bare2.RemoteAddr = ip2 + ":5555"
	if res := app.verifyHuman(bare2, "", "", grantSliderPass(app, ip2), ip2); res.Passed || res.Reason != "captcha-missing" || res.Mode != challengeCaptcha {
		t.Fatalf("slider token must not bypass captcha mode: %+v", res)
	}
	cid2 := mintCaptcha(ip2, "WXYZ")
	if res := app.verifyHuman(bare2, cid2, "wxyz", "", ip2); !res.Passed {
		t.Fatalf("valid captcha rejected in captcha mode: %+v", res)
	}

	// 行为异常：同一 IP 近期失败达到 3 次 → 浏览器请求也切换为图形验证码。
	for i := 0; i < 3; i++ {
		app.Guard.RecordFailure(ip, "", app.Sec)
	}
	if mode := app.challengeModeFor(browserLikeRequest(ip)); mode != challengeCaptcha {
		t.Fatalf("repeated failures should switch to captcha, got %q", mode)
	}
	// 滑块被锁定后同样回退到图形验证码。
	ip3 := "198.51.100.22"
	app.Slider.mu.Lock()
	for i := 0; i < maxFails; i++ {
		app.Slider.recordFailLocked(ip3)
	}
	app.Slider.mu.Unlock()
	if mode := app.challengeModeFor(browserLikeRequest(ip3)); mode != challengeCaptcha {
		t.Fatalf("locked slider should fall back to captcha, got %q", mode)
	}
}

// 欢迎通知去重：已有同内容的全体系统通知或已给该用户发过时不再重复发送，避免「系统通知」出现两条相同欢迎消息。
func TestWelcomeNoticeDedupe(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	s := NewDataStore()
	defer s.Close()
	app := &App{Store: s, Welcome: &WelcomeNoticeStore{cfg: WelcomeNoticeConfig{Enabled: true, Content: "欢迎加入大面聊天"}}}
	s.Lock()
	s.Users["u1"] = &User{Id: "u1", WxId: "wxu1"}
	s.Users["u2"] = &User{Id: "u2", WxId: "wxu2"}
	conv := s.EnsureSystemConversationLocked()
	global := &Message{Id: "g1", ConversationId: systemNoticeConvID, SenderId: systemNoticeSenderID, Type: "text", Content: "欢迎加入大面聊天", Publisher: "admin", CreatedAt: Now()}
	s.Messages = append(s.Messages, global)
	s.MsgIndexAdd(global)
	conv.LastAt = &global.CreatedAt
	s.Unlock()

	countTargeted := func(userID string) int {
		s.RLock()
		defer s.RUnlock()
		n := 0
		for _, m := range s.MessagesOf(systemNoticeConvID) {
			if m != nil && !m.Recalled && m.TargetUserId == userID {
				n++
			}
		}
		return n
	}

	// 已存在同内容的全体系统通知：不再发定向欢迎消息，避免重复。
	app.sendWelcomeNotice("u1")
	if n := countTargeted("u1"); n != 0 {
		t.Fatalf("welcome notice duplicated an identical global notice: %d", n)
	}

	// 移除全体通知后：只发一次，重复调用不重复发送；其他用户仍能各自收到一次。
	s.Lock()
	kept := s.Messages[:0]
	for _, m := range s.Messages {
		if m != global {
			kept = append(kept, m)
		}
	}
	s.Messages = kept
	s.MsgIndexRemove(global)
	s.Unlock()
	app.sendWelcomeNotice("u1")
	app.sendWelcomeNotice("u1")
	if n := countTargeted("u1"); n != 1 {
		t.Fatalf("welcome notice should be sent exactly once, got %d", n)
	}
	app.sendWelcomeNotice("u2")
	if n := countTargeted("u2"); n != 1 {
		t.Fatalf("second user should receive one welcome notice, got %d", n)
	}
}

func TestSMTPValidationHelpers(t *testing.T) {
	if !validSMTPHost("smtp.qq.com") || !validSMTPHost("smtp-mail.outlook.com") {
		t.Fatal("valid SMTP host rejected")
	}
	for _, h := range []string{"", "smtp.qq.com:465", "bad host", "a@b.com", "smtp\r\n.evil"} {
		if validSMTPHost(h) {
			t.Fatalf("invalid SMTP host accepted: %q", h)
		}
	}
	if !validMailHeaderAddress("大面聊天 <noreply@example.com>") || !validMailHeaderAddress("a@b.com") {
		t.Fatal("valid From address rejected")
	}
	for _, v := range []string{"a@b.com\r\nBcc: x@y.com", "<a@b.com>", "Name <bad@>", "Name <a@b.com> extra"} {
		if validMailHeaderAddress(v) {
			t.Fatalf("invalid From address accepted: %q", v)
		}
	}
}

// 所有敏感操作（改密、改大面号、改资料、绑定邮箱验证码）都必须通过统一的人机验证：
// 正常环境只认滑块票据，异常环境只认图形验证码，二者不能互相替代，且响应必须带 challenge/needCaptcha。
func TestSensitiveActionsRequireUnifiedHumanCheck(t *testing.T) {
	tmp := t.TempDir()
	app := &App{
		Sec: &SecuritySettings{
			AuthPerMinute: 20, MaxLoginAttempts: 5, LockoutMinutes: 15,
			SmtpUser: "sender@qq.com", SmtpPass: "auth-code", SmtpHost: "smtp.qq.com", SmtpPort: 465,
		},
		Log:   NewLogService(tmp),
		Guard: NewLoginGuard(),
		Store: NewDataStore(),
	}
	defer app.Log.Close()
	defer app.Store.Close()
	app.Captcha = NewCaptchaService(app)
	app.Slider = NewSliderService(app)
	app.ActionRL = NewActionRateLimiter()
	app.Store.Users["u1"] = &User{Id: "u1", WxId: "wxu1", Password: HashPassword("oldpass123")}

	reqWithIP := func(ip string, browser bool, body map[string]any) *http.Request {
		raw, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/x", strings.NewReader(string(raw)))
		req.RemoteAddr = ip + ":4321"
		if browser {
			req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/138.0.0.0 Safari/537.36")
			req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			req.Header.Set("Sec-Fetch-Mode", "cors")
			req.Header.Set("Sec-Fetch-Dest", "empty")
		}
		return setClaims(req, &Claims{Sub: "u1"})
	}
	assertHumanRequired := func(name string, rec *httptest.ResponseRecorder, wantMode string) {
		t.Helper()
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: code=%d body=%s", name, rec.Code, rec.Body.String())
		}
		var m map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &m)
		if m["needCaptcha"] != true || m["challenge"] != wantMode {
			t.Fatalf("%s: want challenge=%s needCaptcha=true, got %s", name, wantMode, rec.Body.String())
		}
	}

	// 正常浏览器环境：缺少滑块票据一律拒绝，并提示 challenge=slider。
	cases := []struct {
		name    string
		ip      string
		handler http.HandlerFunc
		body    map[string]any
	}{
		{"change-password", "203.0.113.10", app.handleChangePassword, map[string]any{"oldPassword": "oldpass123", "newPassword": "newpass456"}},
		{"change-wxid", "203.0.113.11", app.handleChangeWxId, map[string]any{"wxId": "newid123"}},
		{"update-profile", "203.0.113.12", app.handleUpdateMe, map[string]any{"nickname": "新昵称"}},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		c.handler(rec, reqWithIP(c.ip, true, c.body))
		assertHumanRequired(c.name, rec, challengeSlider)
	}
	// 绑定邮箱验证码（已登录）同样必须通过人机验证。
	{
		rec := httptest.NewRecorder()
		app.handleEmailCode(rec, reqWithIP("203.0.113.13", true, map[string]any{"email": "a@b.com", "purpose": "bind"}))
		assertHumanRequired("bind-email-code", rec, challengeSlider)
	}

	// 滑块模式下只提交图形验证码不能通过（两种凭据不可互相替代）。
	{
		const ip = "203.0.113.14"
		cid, _ := app.Captcha.Generate(ip)
		app.Captcha.mu.Lock()
		app.Captcha.entries[cid].Code = "ABCDE"
		app.Captcha.mu.Unlock()
		rec := httptest.NewRecorder()
		app.handleChangePassword(rec, reqWithIP(ip, true, map[string]any{"oldPassword": "oldpass123", "newPassword": "newpass456", "captchaId": cid, "captcha": "ABCDE"}))
		assertHumanRequired("captcha-in-slider-mode", rec, challengeSlider)
	}

	// 合法滑块票据可以通过人机验证并进入后续校验（旧密码错误提示，而不是要求人机验证）。
	{
		const ip = "203.0.113.15"
		token := grantSliderPass(app, ip)
		rec := httptest.NewRecorder()
		app.handleChangePassword(rec, reqWithIP(ip, true, map[string]any{"oldPassword": "wrong-old-pass", "newPassword": "newpass456", "passToken": token}))
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "原密码不正确") {
			t.Fatalf("valid slider token should pass human check: code=%d body=%s", rec.Code, rec.Body.String())
		}
	}

	// 异常环境（无浏览器指纹）：滑块票据无效，必须图形验证码。
	{
		const ip = "203.0.113.16"
		token := grantSliderPass(app, ip)
		rec := httptest.NewRecorder()
		app.handleChangeWxId(rec, reqWithIP(ip, false, map[string]any{"wxId": "newid123", "passToken": token}))
		assertHumanRequired("slider-token-in-captcha-mode", rec, challengeCaptcha)

		// 正确图形验证码可以通过人机验证（后续进入大面号格式/冷却等业务校验）。
		cid, _ := app.Captcha.Generate(ip)
		app.Captcha.mu.Lock()
		app.Captcha.entries[cid].Code = "WXYZ9"
		app.Captcha.mu.Unlock()
		rec = httptest.NewRecorder()
		app.handleChangeWxId(rec, reqWithIP(ip, false, map[string]any{"wxId": "newid123", "captchaId": cid, "captcha": "wxyz9"}))
		if rec.Code == http.StatusBadRequest && strings.Contains(rec.Body.String(), `"needCaptcha":true`) {
			t.Fatalf("valid captcha should pass human check: code=%d body=%s", rec.Code, rec.Body.String())
		}
	}
}

// 图形验证码签发限流 + 验证码长度加强（5 位）。
func TestCaptchaGenerationRateLimitAndLength(t *testing.T) {
	tmp := t.TempDir()
	app := &App{
		Sec:      &SecuritySettings{},
		Log:      NewLogService(tmp),
		Guard:    NewLoginGuard(),
		Store:    NewDataStore(),
		ActionRL: NewActionRateLimiter(),
	}
	defer app.Log.Close()
	defer app.Store.Close()
	app.Captcha = NewCaptchaService(app)

	const ip = "203.0.113.50"
	req := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/api/auth/captcha", nil)
		r.RemoteAddr = ip + ":4321"
		rec := httptest.NewRecorder()
		app.handleCaptcha(rec, r)
		return rec
	}
	first := req()
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"captchaId"`) {
		t.Fatalf("captcha issue failed: code=%d body=%s", first.Code, first.Body.String())
	}
	app.Captcha.mu.Lock()
	for id, e := range app.Captcha.entries {
		if len(e.Code) != 5 {
			app.Captcha.mu.Unlock()
			t.Fatalf("captcha %s code length = %d, want 5", id, len(e.Code))
		}
	}
	app.Captcha.mu.Unlock()

	for i := 1; i < captchaRateLimit; i++ {
		if rec := req(); rec.Code != http.StatusOK {
			t.Fatalf("captcha request %d rejected: %d %s", i+1, rec.Code, rec.Body.String())
		}
	}
	if rec := req(); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("captcha request over limit should be 429, got %d", rec.Code)
	}
}
