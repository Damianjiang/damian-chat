package main

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type honeypotConfig struct {
	Enabled     bool `json:"Enabled"`
	Tarpit      bool `json:"Tarpit"`
	MaxDelaySec int  `json:"MaxDelaySec"`
	MaxPadKb    int  `json:"MaxPadKb"`
}

type HoneypotService struct {
	app *App
	mu  sync.Mutex

	Enabled bool
	Tarpit  bool

	cfg honeypotConfig

	dir          string
	eventsPath   string
	canariesPath string

	canaries       map[string]*honeypotCanary
	canariesLoaded bool

	hits map[string]int

	tarpitActive int
}

type honeypotCanary struct {
	Id        string
	Type      string
	Value     string
	CreatedAt Time
	PlantedAt string
}

type honeypotLure struct {
	Prefix string
	Kind   string
}

func NewHoneypotService(a *App) *HoneypotService {
	h := &HoneypotService{
		app:      a,
		dir:      filepath.Join(dataDir(), "honey"),
		canaries: map[string]*honeypotCanary{},
		hits:     map[string]int{},
	}
	h.eventsPath = filepath.Join(h.dir, "events.jsonl")
	h.canariesPath = filepath.Join(h.dir, "canaries.json")
	h.cfg = honeypotConfig{Enabled: true, Tarpit: true, MaxDelaySec: 30, MaxPadKb: 64}
	if b, err := os.ReadFile(h.configPath()); err == nil {
		_ = json.Unmarshal(b, &h.cfg)
	}
	h.normalizeConfigLocked()
	h.Enabled = h.cfg.Enabled
	h.Tarpit = h.cfg.Tarpit
	_ = os.MkdirAll(h.dir, 0o700)
	h.SaveConfig()
	return h
}

func (h *HoneypotService) configPath() string { return filepath.Join(h.dir, "config.json") }

func (h *HoneypotService) normalizeConfigLocked() {
	h.cfg.MaxDelaySec = clampInt(h.cfg.MaxDelaySec, 0, 300)
	h.cfg.MaxPadKb = clampInt(h.cfg.MaxPadKb, 0, 512)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (h *HoneypotService) SetEnabled(v bool) {
	h.mu.Lock()
	h.cfg.Enabled = v
	h.Enabled = v
	h.mu.Unlock()
}

func (h *HoneypotService) SetTarpit(v bool) {
	h.mu.Lock()
	h.cfg.Tarpit = v
	h.Tarpit = v
	h.mu.Unlock()
}

func (h *HoneypotService) SaveConfig() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.normalizeConfigLocked()
	b, err := json.MarshalIndent(h.cfg, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomic(h.configPath(), b); err != nil {
		fmt.Fprintf(os.Stderr, "[蜜罐] 写入 %s 失败：%v（仅内存生效）\n", h.configPath(), err)
		return
	}
	restrictToOwner(h.configPath())
}

var honeyLures = []honeypotLure{
	{".env", "env"}, {".env.bak", "env"}, {".env.production", "env"},
	{".env.local", "env"}, {".git/", "git"}, {".git/config", "git"}, {".git/HEAD", "git"},
	{".DS_Store", "dotfile"}, {"config.json", "env"}, {"appsettings.json", "env"}, {"config/", "env"},
	{"backup", "backup"}, {"site.zip", "backup"}, {"db.sql", "backup"},
	{"dump.sql", "backup"}, {"database", "backup"}, {"data/backup", "backup"},
	{"admin/", "admin"}, {"admin", "admin"}, {"wp-login.php", "admin"},
	{"login.php", "admin"}, {"manager", "admin"}, {"console", "admin"}, {"test", "admin"},
	{"actuator", "actuator"}, {"xmlrpc.php", "wp"}, {"wp-admin", "wp"},
	{"phpmyadmin", "wp"}, {"druid", "actuator"},
	{".svn/", "git"}, {".svn", "git"}, {".hg/", "git"},
	{".ssh/", "env"}, {"id_rsa", "env"}, {"id_dsa", "env"},
	{"web.config", "env"}, {"config.php", "env"},
	{".htpasswd", "env"}, {"crossdomain.xml", "dotfile"},
	{"cgi-bin/", "dotfile"}, {"phpinfo.php", "dotfile"},
	{"server-status", "dotfile"}, {"server-info", "dotfile"},
}

var honeySecretSubs = []struct{ Sub, Kind string }{
	{".env", "env"}, {".git", "git"}, {".svn", "git"}, {".hg", "git"},
	{".DS_Store", "dotfile"}, {"id_rsa", "env"}, {"id_dsa", "env"}, {".ssh", "env"},
	{".htpasswd", "env"}, {"web.config", "env"}, {"config.php", "env"},
	{"appsettings.json", "env"}, {"config.json", "env"},
	{"crossdomain.xml", "dotfile"}, {"xmlrpc.php", "wp"}, {"wp-login.php", "admin"},
	{"phpinfo.php", "dotfile"}, {"server-status", "dotfile"}, {"server-info", "dotfile"},
	{"phpmyadmin", "wp"}, {"actuator", "actuator"}, {"druid", "actuator"},
}

var honeyBackupExts = []string{".sql", ".zip", ".tar.gz", ".bak", ".dmp", ".sqlite", ".dat"}

func normalizeHoneyPath(raw string) string {
	p := strings.ToLower(strings.ReplaceAll(raw, "\\", "/"))
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	p = strings.TrimPrefix(p, "/")
	return p
}

func (h *HoneypotService) MatchLure(path string) *honeypotLure {
	if !h.Enabled || path == "" {
		return nil
	}
	p := normalizeHoneyPath(path)
	if p == "" {
		return nil
	}
	for _, l := range honeyLures {
		prefix := strings.ToLower(l.Prefix)
		if p == prefix || (strings.HasPrefix(p, prefix) && (strings.HasSuffix(prefix, "/") || len(p) > len(prefix))) {
			lure := l
			return &lure
		}
	}
	for _, s := range honeySecretSubs {
		if strings.Contains(p, s.Sub) {
			return &honeypotLure{Prefix: s.Sub, Kind: s.Kind}
		}
	}
	for _, ext := range honeyBackupExts {
		if strings.HasSuffix(p, ext) {
			return &honeypotLure{Prefix: ext, Kind: "backup"}
		}
	}
	return nil
}

func honeyRandBytes(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return b
}

func honeyRandInt(max int) int {
	if max <= 0 {
		return 0
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	return int(binary.BigEndian.Uint64(b[:]) % uint64(max))
}

func (h *HoneypotService) registerCanary(typ, plantedAt, value string) string {
	c := &honeypotCanary{
		Id:        "hx-" + hex.EncodeToString(honeyRandBytes(6)),
		Type:      typ,
		Value:     value,
		CreatedAt: Now(),
		PlantedAt: plantedAt,
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureCanariesLoadedLocked()
	h.canaries[c.Id] = c
	// 注册表封顶：超 2000 枚只保留最新 1000 枚
	if len(h.canaries) > 2000 {
		list := make([]*honeypotCanary, 0, len(h.canaries))
		for _, v := range h.canaries {
			list = append(list, v)
		}
		sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt.Time) })
		h.canaries = make(map[string]*honeypotCanary)
		keep := 1000
		if len(list) < keep {
			keep = len(list)
		}
		for i := 0; i < keep; i++ {
			h.canaries[list[i].Id] = list[i]
		}
	}
	h.persistCanariesLocked()
	return value
}

func (h *HoneypotService) Canaries() []map[string]any {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureCanariesLoadedLocked()
	list := make([]*honeypotCanary, 0, len(h.canaries))
	for _, v := range h.canaries {
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt.Time) })
	if len(list) > 500 {
		list = list[:500]
	}
	out := make([]map[string]any, len(list))
	for i, c := range list {
		out[i] = map[string]any{
			"id":        c.Id,
			"type":      c.Type,
			"value":     c.Value,
			"createdAt": c.CreatedAt,
			"plantedAt": c.PlantedAt,
		}
	}
	return out
}

func (h *HoneypotService) ensureCanariesLoadedLocked() {
	if h.canariesLoaded {
		return
	}
	h.canariesLoaded = true
	b, err := os.ReadFile(h.canariesPath)
	if err != nil {
		return
	}
	var list []*honeypotCanary
	if json.Unmarshal(b, &list) != nil {
		return
	}
	for _, c := range list {
		if c != nil && c.Id != "" {
			h.canaries[c.Id] = c
		}
	}
}

func (h *HoneypotService) persistCanariesLocked() {
	_ = os.MkdirAll(h.dir, 0o700)
	list := make([]*honeypotCanary, 0, len(h.canaries))
	for _, v := range h.canaries {
		list = append(list, v)
	}
	raw, err := json.Marshal(list)
	if err != nil {
		return
	}
	if err := writeFileAtomic(h.canariesPath, raw); err != nil {
		return
	}
	restrictToOwner(h.canariesPath)
}

func (h *HoneypotService) TarpitDelay(ip string, firstHit bool) int {
	if !h.Tarpit || ip == "" {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	cur := h.hits[ip]
	if firstHit || cur == 0 {
		h.hits[ip] = 1
		if len(h.hits) > 50000 {
			clear(h.hits)
		}
		return 0
	}
	add := 2 + honeyRandInt(5)
	cur = min(cur+add, h.cfg.MaxDelaySec)
	h.hits[ip] = cur
	if len(h.hits) > 50000 {
		clear(h.hits)
	}
	return cur * 1000
}

const maxTarpitConcurrent = 32

func (h *HoneypotService) TryEnterTarpit() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tarpitActive >= maxTarpitConcurrent {
		return false
	}
	h.tarpitActive++
	return true
}

func (h *HoneypotService) ExitTarpit() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.tarpitActive > 0 {
		h.tarpitActive--
	}
}

func honeyTruncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}

type honeyEventRec struct {
	Ts       string   `json:"ts"`
	Ip       string   `json:"ip"`
	Ua       string   `json:"ua"`
	Method   string   `json:"method"`
	Path     string   `json:"path"`
	Lure     string   `json:"lure"`
	DelayMs  int      `json:"delayMs"`
	Canaries []string `json:"canaries"`
	Action   string   `json:"action"`
}

func (h *HoneypotService) LogEvent(ip, ua, method, path, lure string, delayMs int, canaries []string, action string) {
	defer func() { _ = recover() }()
	ua = honeyTruncate(ua, 512)
	path = honeyTruncate(path, 1024)
	_ = os.MkdirAll(h.dir, 0o700)

	if st, err := os.Stat(h.eventsPath); err == nil && st.Size() > 5*1024*1024 {
		archive := h.eventsPath + ".1"
		_ = os.Remove(archive)
		_ = os.Rename(h.eventsPath, archive)
	}
	if canaries == nil {
		canaries = []string{}
	}
	rec := map[string]any{
		"ts": Now(), "ip": ip, "ua": ua, "method": method, "path": path,
		"lure": lure, "delayMs": delayMs, "canaries": canaries, "action": action,
	}
	b, err := json.Marshal(rec)
	if err != nil {
		return
	}
	f, err := os.OpenFile(h.eventsPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return
	}
	_, _ = f.Write(append(b, '\n'))
	_ = f.Close()

	if h.app != nil && h.app.Log != nil {
		h.app.Log.Write("auth", map[string]any{
			"ts":          Now(),
			"result":      "honeypot-" + action,
			"ip":          ip,
			"path":        path,
			"lure":        lure,
			"delayMs":     delayMs,
			"canaryCount": len(canaries),
		})
	}
}

func (h *HoneypotService) Events(limit int) []map[string]any {
	type scored struct {
		rec honeyEventRec
		ts  time.Time
	}
	items := make([]scored, 0, 64)
	for _, p := range []string{h.eventsPath, h.eventsPath + ".1"} {
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			var o honeyEventRec
			if json.Unmarshal([]byte(line), &o) != nil {
				continue
			}
			ts, err := time.Parse(time.RFC3339Nano, o.Ts)
			if err != nil {
				ts = time.Time{}
			}
			items = append(items, scored{rec: o, ts: ts})
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].ts.After(items[j].ts) })
	if limit < 1 {
		limit = 1
	}
	if limit > 1000 {
		limit = 1000
	}
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]map[string]any, len(items))
	for i, it := range items {
		r := it.rec
		out[i] = map[string]any{
			"ts":       r.Ts,
			"ip":       r.Ip,
			"ua":       r.Ua,
			"method":   r.Method,
			"path":     r.Path,
			"lure":     r.Lure,
			"delayMs":  r.DelayMs,
			"canaries": r.Canaries,
			"action":   r.Action,
		}
	}
	return out
}

func (h *HoneypotService) NewAdminKey(plantedAt string) string {
	return h.registerCanary("admin-key", plantedAt, hex.EncodeToString(honeyRandBytes(32)))
}

func (h *HoneypotService) NewJwtSecret(plantedAt string) string {
	return h.registerCanary("jwt-secret", plantedAt, base64.StdEncoding.EncodeToString(honeyRandBytes(64)))
}

func (h *HoneypotService) NewAppPassword(plantedAt string) string {
	const abc = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789!@#$%^&*"
	b := honeyRandBytes(24)
	s := make([]byte, 24)
	for i := 0; i < 24; i++ {
		s[i] = abc[int(b[i])%len(abc)]
	}
	return h.registerCanary("db-password", plantedAt, string(s))
}

func (h *HoneypotService) NewGitToken(plantedAt string) string {
	return h.registerCanary("repo-token", plantedAt, "glpat-"+hex.EncodeToString(honeyRandBytes(10)))
}

func (h *HoneypotService) NewSessionToken(plantedAt string) string {
	return h.registerCanary("session-token", plantedAt, hex.EncodeToString(honeyRandBytes(32)))
}

func (h *HoneypotService) FakeEnv(ip string) (string, []string) {
	dbPass := h.NewAppPassword("/.env")
	jwt := h.NewJwtSecret("/.env")
	admin := h.NewAdminKey("/.env")
	smtp := h.NewAppPassword("/.env")
	redis := h.NewAppPassword("/.env")
	connStr := fmt.Sprintf("Host=10.0.0.8;Port=5432;Database=wxprod;Username=damian_app;Password=%s;Pooling=true;Maximum Pool Size=50", dbPass)
	var sb strings.Builder
	sb.WriteString("# damian-chat 生产环境配置（/opt/damian-chat/config/.env）\n")
	sb.WriteString("# 最近一次备份 2026-10-18 03:12 · 内部系统，请勿外传\n")
	sb.WriteString("APP__Env=Production\n")
	sb.WriteString("ASPNETCORE__Urls=http://0.0.0.0:30021\n")
	sb.WriteString("WX_DATA_DIR=/opt/damian-chat/data\n")
	sb.WriteString("WX_FILES_DIR=/opt/damian-chat/data/files\n")
	sb.WriteString("DB__Connection__String=")
	sb.WriteString(connStr)
	sb.WriteString("\nDB__EnableRetry=true\n")
	sb.WriteString("DB__RetryCount=3\n")
	sb.WriteString("JWT__Secret=")
	sb.WriteString(jwt)
	sb.WriteString("\nJWT__AccessMinutes=120\n")
	sb.WriteString("JWT__RefreshDays=7\n")
	sb.WriteString("ADMIN__Key=")
	sb.WriteString(admin)
	sb.WriteString("\nREDIS__Connection=10.0.0.11:6379,abortConnect=false\n")
	sb.WriteString("REDIS__Password=")
	sb.WriteString(redis)
	sb.WriteString("\nSMTP__Host=smtp.mxhichina.net\n")
	sb.WriteString("SMTP__Port=465\n")
	sb.WriteString("SMTP__Password=")
	sb.WriteString(smtp)
	sb.WriteString("\nSIGNALR__Hub=chat\n")
	sb.WriteString("LOG__Level=Information\n")
	h.padEnv(&sb)
	return sb.String(), []string{dbPass, jwt, admin, smtp, redis}
}

func (h *HoneypotService) FakeGit(path, ip string) (string, []string) {
	token := h.NewGitToken(path)
	var body string
	if strings.Contains(strings.ToLower(path), "/config") {
		body = "[core]\n\trepositoryformatversion = 0\n\tfileformat = git\n\tbare = false\n\tlogallrefupdates = true\n[remote \"origin\"]\n\turl = https://oauth2:" + token + "@git.internal-dev.net/team/damian-chat.git\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n[branch \"main\"]\n\tremote = origin\n\tmerge = refs/heads/main\n"
	} else {
		body = "ref: refs/heads/main\n"
	}
	return body, []string{token}
}

func (h *HoneypotService) FakeSql(path string) (string, []string) {
	can := h.NewAdminKey(path)
	created := honeyRandomCreatedDate()
	var sb strings.Builder
	sb.WriteString("--\n-- PostgreSQL database dump\n--\n")
	sb.WriteString("-- Dumped from database version 15.4\n-- Dumped by pg_dump version 15.4\n--\n\n")
	sb.WriteString("SET statement_timeout = 0;\nSET client_encoding = 'UTF8';\nSET standard_conforming_strings = on;\n")
	sb.WriteString("\nCREATE TABLE admin (id text NOT NULL, key text, created timestamptz);\n")
	sb.WriteString(fmt.Sprintf("INSERT INTO admin VALUES ('u-%s', '%s', '%s');\n", honeyUid(), can, strings.ReplaceAll(created, "T", " ")))
	for i := 0; i < 40; i++ {
		sb.WriteString(fmt.Sprintf("INSERT INTO admin VALUES ('u-%s', '%s', '%s');\n",
			honeyUid(), hex.EncodeToString(honeyRandBytes(32)),
			strings.ReplaceAll(honeyRandomCreatedDate(), "T", " ")))
	}
	sb.WriteString("\n-- Dump completed\n")
	return sb.String(), []string{can}
}

func (h *HoneypotService) FakeAdminOk(ip string) (string, []string) {
	token := h.NewSessionToken("/admin/login")
	body := map[string]any{
		"ok":    true,
		"token": token,
		"user": map[string]any{
			"id":        "u-" + honeyUid(),
			"nickname":  "夜风",
			"role":      "owner",
			"phone":     honeyMobilePhone(),
			"createdAt": honeyRandomCreatedDate(),
		},
		"expiresIn": 7200,
		"apiBase":   "/api/admin",
	}
	b, _ := json.Marshal(body)
	return string(b), []string{token}
}

func (h *HoneypotService) FakeUserExport(ip string) (string, []string) {
	nick := []string{"夜风", "KillerQ", "小旋风", "Luffy", "Coco酱", "星辰", "夜雨", "Momo", "大胃王", "Kite"}
	canaries := []string{}
	var sb strings.Builder
	sb.WriteString("[\n")
	for i := 0; i < 8; i++ {
		phone := honeyMobilePhone()
		hash := honeyRealisticArgon2Hash()
		tok := h.NewSessionToken("/admin/users")
		canaries = append(canaries, tok)
		sb.WriteString("  {\"id\":\"u-")
		sb.WriteString(honeyUid())
		sb.WriteString("\",\"phone\":\"")
		sb.WriteString(phone)
		sb.WriteString("\",\"nickname\":\"")
		sb.WriteString(nick[i])
		sb.WriteString("\",\"wxid\":\"wx")
		sb.WriteString(hex.EncodeToString(honeyRandBytes(5)))
		sb.WriteString("\",\"banned\":false")
		sb.WriteString(",\"token\":\"")
		sb.WriteString(tok)
		sb.WriteString("\",\"passwordHash\":\"")
		sb.WriteString(hash)
		sb.WriteString("\",\"lastLogin\":\"")
		sb.WriteString(strings.ReplaceAll(honeyRandomCreatedDate(), " ", "T"))
		sb.WriteString("\"},\n")
	}
	sb.WriteString("]")
	return sb.String(), canaries
}

func (h *HoneypotService) FakeActuator(path string) (string, []string) {
	if strings.Contains(strings.ToLower(path), "env") {
		jwt := h.NewJwtSecret("/actuator/env")
		admin := h.NewAdminKey("/actuator/env")
		body := map[string]any{
			"configProps": map[string]any{
				"db":         map[string]any{"server": "10.0.0.8:5432", "database": "wxprod"},
				"jwt_secret": jwt,
				"admin_key":  admin,
				"log_level":  "Debug",
			},
		}
		b, _ := json.Marshal(body)
		return string(b), []string{jwt, admin}
	}
	if strings.Contains(strings.ToLower(path), "health") {
		dbcan := h.NewAppPassword("/actuator/health")
		body := "{\"status\":\"UP\",\"name\":\"damian-chat\",\"version\":\"2.4.1\",\"components\":" +
			"{\"db\":{\"status\":\"UP\",\"details\":{\"database\":\"wxprod\",\"up\":true,\"password\":\"" + dbcan + "\"}}," +
			"\"redis\":{\"status\":\"UP\",\"details\":{\"connected\":true}}," +
			"\"diskSpace\":{\"status\":\"UP\",\"details\":{\"total\":\"512GB\",\"free\":\"203GB\"}}}}"
		return body, []string{dbcan}
	}
	body2 := "{\"_links\":{\"self\":{\"href\":\"/actuator\"},\"health\":{\"href\":\"/actuator/health\"},\"env\":{\"href\":\"/actuator/env\"},\"info\":{\"href\":\"/actuator/info\"}}}"
	return body2, []string{}
}

func (h *HoneypotService) FakeAdminLoginPage(title string) string {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "系统"
	}
	var sb strings.Builder
	sb.WriteString("<!DOCTYPE html>\n<html lang=\"zh-CN\"><head><meta charset=\"utf-8\" />")
	sb.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\" />")
	sb.WriteString("<title>")
	sb.WriteString(t)
	sb.WriteString(" - 管理控制台</title>\n<style>\n")
	sb.WriteString("body{font-family:system-ui,-apple-system,'Microsoft YaHei',sans-serif;background:#f5f6fa;color:#181818;margin:0}")
	sb.WriteString(".box{max-width:360px;margin:90px auto;background:#fff;border-radius:10px;padding:28px;box-shadow:0 2px 14px rgba(0,0,0,.08)}")
	sb.WriteString("h1{font-size:17px;margin:0 0 16px}label{display:block;font-size:13px;color:#666;margin:10px 0 4px}")
	sb.WriteString("input{width:100%;box-sizing:border-box;padding:9px;border:1px solid #ddd;border-radius:6px;font-size:14px}")
	sb.WriteString("input[type=checkbox]{width:auto}")
	sb.WriteString(".row{display:flex;justify-content:space-between;align-items:center;font-size:12px;color:#666}")
	sb.WriteString("a{color:#3371f5;text-decoration:none}")
	sb.WriteString("button{width:100%;margin-top:16px;padding:10px;background:#3371f5;color:#fff;border:0;border-radius:6px;font-size:14px;cursor:pointer}")
	sb.WriteString(".hint{font-size:11px;color:#999;margin-top:14px;text-align:center}")
	sb.WriteString("</style></head>\n<body><div class=\"box\">\n")
	sb.WriteString("<h1>")
	sb.WriteString(t)
	sb.WriteString(" 管理控制台</h1>\n")
	sb.WriteString("<form method=\"post\" action=\"/")
	sb.WriteString(t)
	sb.WriteString("/login\">")
	sb.WriteString("<label>管理员账号</label><input name=\"username\" autocomplete=\"username\" placeholder=\"请输入账号\" />")
	sb.WriteString("<label>密码</label><input name=\"password\" type=\"password\" autocomplete=\"current-password\" placeholder=\"请输入密码\" />")
	sb.WriteString("<div class=\"row\" style=\"margin:8px 0 0\"><label><input type=\"checkbox\" name=\"remember\" /> 记住登录</label>")
	sb.WriteString("<a href=\"/")
	sb.WriteString(t)
	sb.WriteString("/forgot\">忘记密码？</a></div>")
	sb.WriteString("<input type=\"hidden\" name=\"csrf\" value=\"")
	sb.WriteString(hex.EncodeToString(honeyRandBytes(16)))
	sb.WriteString("\" />")
	sb.WriteString("<button type=\"submit\">登 录</button></form>\n")
	sb.WriteString("<div class=\"hint\">v2.4.1 · 内部系统 · 请勿外传 · © 2024 大面科技</div>\n</div></body></html>")
	return sb.String()
}

func (h *HoneypotService) padEnv(sb *strings.Builder) {
	cap := h.cfg.MaxPadKb * 1024
	keys := []string{"FEATURE", "OPT", "POOL", "RETRY", "CACHE", "LIMIT", "TIMEOUT", "MAXCONN"}
	i := 0
	for sb.Len() < cap && i < 5000 {
		k := keys[i%len(keys)]
		i++
		r := honeyRandInt(4)
		var val string
		if r == 0 {
			val = "true"
		} else if r == 1 {
			val = "false"
		} else {
			val = fmt.Sprintf("%d", honeyRandInt(1000))
		}
		sb.WriteString(k)
		sb.WriteByte('_')
		sb.WriteString(fmt.Sprintf("%d", honeyRandInt(999)))
		sb.WriteByte('_')
		sb.WriteString(fmt.Sprintf("%d", i))
		sb.WriteByte('=')
		sb.WriteString(val)
		sb.WriteByte('\n')
	}
}

func honeyUid() string { return hex.EncodeToString(honeyRandBytes(6)) }

func honeyMobilePhone() string {
	prefixes := []int{13, 14, 15, 16, 17, 18, 19}
	p := prefixes[honeyRandInt(len(prefixes))]
	return fmt.Sprintf("%d%09d", p, honeyRandInt(100_000_000))
}

func honeyRealisticArgon2Hash() string {
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argonVersion,
		argonMemoryKiB, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(honeyRandBytes(argonSaltSize)),
		base64.RawStdEncoding.EncodeToString(honeyRandBytes(argonKeySize)))
}

func honeyRandomCreatedDate() string {
	base := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, honeyRandInt(75))
	base = base.Add(time.Duration(honeyRandInt(24)) * time.Hour)
	base = base.Add(time.Duration(honeyRandInt(60)) * time.Minute)
	base = base.Add(time.Duration(honeyRandInt(60)) * time.Second)
	frac := honeyRandInt(1_000_000)
	base = base.Add(time.Duration(frac/1000) * time.Millisecond)
	return base.Format("2006-01-02T15:04:05.0000000Z")
}
