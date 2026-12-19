package main

import (
	"encoding/json"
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
	e.codes[key] = &emailCodeEntry{Code: "123456", Purpose: "register", ExpiresAt: time.Now().UTC().Add(time.Minute)}
	for i := 0; i < emailCodeMaxFails; i++ {
		if got := e.Verify("user@example.com", "000000", "register"); got != "验证码错误" {
			t.Fatalf("attempt %d: unexpected message %q", i+1, got)
		}
	}
	// 连续输错达到上限后，即使重新拿到新验证码也应处于锁定状态。
	e.codes[key] = &emailCodeEntry{Code: "654321", Purpose: "register", ExpiresAt: time.Now().UTC().Add(time.Minute)}
	if got := e.Verify("user@example.com", "654321", "register"); !strings.Contains(got, "次数过多") {
		t.Fatalf("locked account accepted a fresh code: %q", got)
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
