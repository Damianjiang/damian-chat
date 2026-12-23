package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	adminRoleOwner     = "owner"
	adminRoleSub       = "sub"
	adminSessionCookie = "dm_admin_sid"
	adminSessionHeader = "X-Admin-Session"
	adminSessionIdle   = 2 * time.Hour
	adminSessionMax    = 12 * time.Hour
	adminAccountsFile  = "admin_accounts.json"
)

var adminPermissionKeys = []string{
	"overview", "users", "security", "limits", "assets", "feedback", "honeypot", "notices", "logs", "maintenance", "admins",
}

var adminAssignablePerms = []string{
	"overview", "users", "security", "limits", "assets", "feedback", "honeypot", "notices", "logs", "maintenance",
}

type AdminAccount struct {
	Id                string
	Username          string
	Nickname          string
	Password          string
	Role              string
	Permissions       []string
	Disabled          bool
	CreatedAt         Time
	CreatedBy         string
	LastLoginAt       Time
	LastLoginIp       string
	PasswordChangedAt Time
}

type adminSession struct {
	Token     string
	AccountId string
	Ip        string
	Ua        string
	CreatedAt time.Time
	LastSeen  time.Time
}

type adminAccountsDoc struct {
	Accounts []*AdminAccount `json:"Accounts"`
}

type AdminAuthService struct {
	app *App

	mu       sync.Mutex
	accounts []*AdminAccount
	sessions map[string]*adminSession
	file     string

	Guard    *LoginGuard
	GuardSec *SecuritySettings
	Captcha  *CaptchaService

	dummyHash string
}

func NewAdminAuthService(a *App) *AdminAuthService {
	s := &AdminAuthService{
		app:      a,
		sessions: map[string]*adminSession{},
		file:     configFile(adminAccountsFile),
		Guard:    NewLoginGuard(),
		// 固定独立策略：不跟随用户站安全设置（防止把用户站登录限制改宽后顺带削弱后台防护）
		GuardSec: &SecuritySettings{MaxLoginAttempts: 5, LockoutMinutes: 15, AuthPerMinute: 5},
		Captcha:  NewCaptchaService(a),
	}
	s.dummyHash = HashPassword("dummy-password-for-timing-0")
	s.load()
	return s
}

func (s *AdminAuthService) load() {
	b, err := os.ReadFile(s.file)
	if err != nil {
		return
	}
	var f adminAccountsDoc
	if json.Unmarshal(b, &f) != nil {
		return
	}
	now := Now()
	for _, acc := range f.Accounts {
		if acc == nil || strings.TrimSpace(acc.Id) == "" || strings.TrimSpace(acc.Username) == "" {
			continue
		}
		if acc.Role != adminRoleOwner && acc.Role != adminRoleSub {
			acc.Role = adminRoleSub
		}
		if acc.Role == adminRoleSub {
			acc.Permissions = normalizeAdminPermissions(acc.Permissions)
		} else {
			acc.Permissions = append([]string(nil), adminPermissionKeys...)
		}
		if acc.CreatedAt.IsZero() {
			acc.CreatedAt = now
		}
		s.accounts = append(s.accounts, acc)
	}
}

func (s *AdminAuthService) saveLocked() {
	b, err := json.MarshalIndent(adminAccountsDoc{Accounts: s.accounts}, "", "  ")
	if err != nil {
		return
	}
	if err := writeFileAtomic(s.file, b); err != nil {
		return
	}
	restrictToOwner(s.file)
}

func (s *AdminAuthService) NeedsSetup() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.accounts) == 0
}

func (s *AdminAuthService) countLocked() int { return len(s.accounts) }

func (s *AdminAuthService) findByIdLocked(id string) *AdminAccount {
	for _, a := range s.accounts {
		if a.Id == id {
			return a
		}
	}
	return nil
}

func (s *AdminAuthService) findByUsernameLocked(username string) *AdminAccount {
	for _, a := range s.accounts {
		if strings.EqualFold(a.Username, username) {
			return a
		}
	}
	return nil
}

func normalizeAdminPermissions(in []string) []string {
	set := map[string]bool{"overview": true}
	for _, raw := range in {
		p := strings.ToLower(strings.TrimSpace(raw))
		for _, k := range adminAssignablePerms {
			if p == k {
				set[k] = true
				break
			}
		}
	}
	out := make([]string, 0, len(set))
	for _, k := range adminAssignablePerms {
		if set[k] {
			out = append(out, k)
		}
	}
	return out
}

func adminHasPerm(acc *AdminAccount, perm string) bool {
	if acc == nil {
		return false
	}
	if acc.Role == adminRoleOwner {
		return true
	}
	if perm == "" || perm == "overview" {
		return true
	}
	for _, p := range acc.Permissions {
		if p == perm {
			return true
		}
	}
	return false
}

func adminAccountView(acc *AdminAccount) map[string]any {
	perms := acc.Permissions
	if acc.Role == adminRoleOwner {
		perms = append([]string(nil), adminPermissionKeys...)
	} else {
		perms = append([]string(nil), perms...)
	}
	if perms == nil {
		perms = []string{}
	}
	return map[string]any{
		"id":                acc.Id,
		"username":          acc.Username,
		"nickname":          acc.Nickname,
		"role":              acc.Role,
		"permissions":       perms,
		"disabled":          acc.Disabled,
		"createdAt":         acc.CreatedAt,
		"createdBy":         acc.CreatedBy,
		"lastLoginAt":       acc.LastLoginAt,
		"lastLoginIp":       acc.LastLoginIp,
		"passwordChangedAt": acc.PasswordChangedAt,
	}
}

func copyAdminAccount(acc *AdminAccount) *AdminAccount {
	c := *acc
	c.Permissions = append([]string(nil), acc.Permissions...)
	return &c
}

func validAdminUsername(u string) bool {
	if len(u) < 3 || len(u) > 32 {
		return false
	}
	for i := 0; i < len(u); i++ {
		c := u[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '.' || c == '-'
		if !ok {
			return false
		}
		if i == 0 && !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func adminCleanNickname(nickname, fallback string) string {
	nickname = strings.TrimSpace(nickname)
	if nickname == "" {
		return fallback
	}
	r := []rune(nickname)
	if len(r) > 24 {
		r = r[:24]
	}
	return strings.TrimSpace(string(r))
}

func (s *AdminAuthService) Authenticate(username, password string) (*AdminAccount, string) {
	username = strings.TrimSpace(username)
	s.mu.Lock()
	acc := s.findByUsernameLocked(username)
	var stored, id string
	var disabled bool
	if acc != nil {
		stored = acc.Password
		id = acc.Id
		disabled = acc.Disabled
	}
	s.mu.Unlock()

	hash := stored
	if acc == nil {
		hash = s.dummyHash
	}
	ok := VerifyPassword(password, hash)
	if acc == nil || !ok {
		return nil, "用户名或密码错误"
	}
	if disabled {
		return nil, "该账号已被停用，请联系超级管理员"
	}
	needsRehash := PasswordNeedsRehash(hash)
	var upgradedHash string
	if needsRehash {
		upgradedHash = HashPassword(password)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.findByIdLocked(id)
	if cur == nil || cur.Disabled {
		return nil, "该账号已被停用，请联系超级管理员"
	}
	if needsRehash && cur.Password == stored && PasswordNeedsRehash(cur.Password) {
		cur.Password = upgradedHash
	}
	cur.LastLoginAt = Now()
	cur.LastLoginIp = ""
	s.saveLocked()
	return copyAdminAccount(cur), ""
}

func (s *AdminAuthService) pruneSessionsLocked(now time.Time) {
	for k, v := range s.sessions {
		if now.Sub(v.LastSeen) > adminSessionIdle || now.Sub(v.CreatedAt) > adminSessionMax {
			delete(s.sessions, k)
		}
	}
	if len(s.sessions) > 200 {
		type kv struct {
			k string
			t time.Time
		}
		all := make([]kv, 0, len(s.sessions))
		for k, v := range s.sessions {
			all = append(all, kv{k, v.LastSeen})
		}
		sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
		for i := 0; i < len(all)-200; i++ {
			delete(s.sessions, all[i].k)
		}
	}
}

func (s *AdminAuthService) NewSession(accId, ip, ua string) string {
	now := time.Now().UTC()
	token := randomToken(32)
	if len(ua) > 200 {
		ua = ua[:200]
	}
	s.mu.Lock()
	s.pruneSessionsLocked(now)
	s.sessions[token] = &adminSession{
		Token: token, AccountId: accId, Ip: ip, Ua: ua, CreatedAt: now, LastSeen: now,
	}
	s.mu.Unlock()
	return token
}

func (s *AdminAuthService) Resolve(token string) (*AdminAccount, *adminSession) {
	if strings.TrimSpace(token) == "" {
		return nil, nil
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	sess := s.sessions[token]
	if sess == nil {
		return nil, nil
	}
	if now.Sub(sess.LastSeen) > adminSessionIdle || now.Sub(sess.CreatedAt) > adminSessionMax {
		delete(s.sessions, token)
		return nil, nil
	}
	acc := s.findByIdLocked(sess.AccountId)
	if acc == nil || acc.Disabled {
		delete(s.sessions, token)
		return nil, nil
	}
	sess.LastSeen = now
	sc := *sess
	return copyAdminAccount(acc), &sc
}

func (s *AdminAuthService) Revoke(token string) {
	if token == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

func (s *AdminAuthService) RevokeAccount(accId, keepToken string) {
	s.mu.Lock()
	for k, v := range s.sessions {
		if v.AccountId == accId && k != keepToken {
			delete(s.sessions, k)
		}
	}
	s.mu.Unlock()
}

func (s *AdminAuthService) UpdatePassword(accId, currentPassword, newPassword string) (string, string) {
	s.mu.Lock()
	cur := s.findByIdLocked(accId)
	if cur == nil {
		s.mu.Unlock()
		return "", "账号不存在"
	}
	stored := cur.Password
	s.mu.Unlock()

	if !VerifyPassword(currentPassword, stored) {
		return "", "当前密码不正确"
	}
	if msg := ValidatePassword(newPassword); msg != "" {
		return "", msg
	}
	newHash := HashPassword(newPassword)
	s.mu.Lock()
	defer s.mu.Unlock()
	cur = s.findByIdLocked(accId)
	if cur == nil {
		return "", "账号不存在"
	}
	if cur.Password != stored {
		return "", "当前密码不正确"
	}
	cur.Password = newHash
	cur.PasswordChangedAt = Now()
	s.saveLocked()
	return cur.Username, ""
}

func (s *AdminAuthService) CreateSub(creatorId, username, nickname, password string, perms []string) (*AdminAccount, string) {
	username = strings.TrimSpace(username)
	if !validAdminUsername(username) {
		return nil, "用户名需为 3-32 位字母开头，仅可包含字母、数字、下划线、点或短横线"
	}
	if msg := ValidatePassword(password); msg != "" {
		return nil, msg
	}
	newHash := HashPassword(password)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.findByUsernameLocked(username) != nil {
		return nil, "该用户名已存在"
	}
	acc := &AdminAccount{
		Id:                "adm-" + randHex(16),
		Username:          username,
		Nickname:          adminCleanNickname(nickname, username),
		Password:          newHash,
		Role:              adminRoleSub,
		Permissions:       normalizeAdminPermissions(perms),
		CreatedAt:         Now(),
		CreatedBy:         creatorId,
		PasswordChangedAt: Now(),
	}
	s.accounts = append(s.accounts, acc)
	s.saveLocked()
	return copyAdminAccount(acc), ""
}

func (s *AdminAuthService) UpdateSub(id, nickname string, perms []string, disabled bool) (*AdminAccount, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc := s.findByIdLocked(id)
	if acc == nil {
		return nil, "账号不存在"
	}
	if acc.Role == adminRoleOwner {
		return nil, "超级管理员账号不可修改"
	}
	acc.Nickname = adminCleanNickname(nickname, acc.Username)
	acc.Permissions = normalizeAdminPermissions(perms)
	acc.Disabled = disabled
	s.saveLocked()
	if disabled {
		for k, v := range s.sessions {
			if v.AccountId == acc.Id {
				delete(s.sessions, k)
			}
		}
	}
	return copyAdminAccount(acc), ""
}

func (s *AdminAuthService) ResetSubPassword(id, password string) string {
	if msg := ValidatePassword(password); msg != "" {
		return msg
	}
	newHash := HashPassword(password)
	s.mu.Lock()
	defer s.mu.Unlock()
	acc := s.findByIdLocked(id)
	if acc == nil {
		return "账号不存在"
	}
	if acc.Role == adminRoleOwner {
		return "超级管理员请在右上角账号菜单中修改自己的密码"
	}
	acc.Password = newHash
	acc.PasswordChangedAt = Now()
	s.saveLocked()
	for k, v := range s.sessions {
		if v.AccountId == acc.Id {
			delete(s.sessions, k)
		}
	}
	return ""
}

func (s *AdminAuthService) DeleteSub(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, a := range s.accounts {
		if a.Id == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return "账号不存在"
	}
	if s.accounts[idx].Role == adminRoleOwner {
		return "超级管理员账号不可删除"
	}
	s.accounts = append(s.accounts[:idx], s.accounts[idx+1:]...)
	s.saveLocked()
	for k, v := range s.sessions {
		if v.AccountId == id {
			delete(s.sessions, k)
		}
	}
	return ""
}

func (s *AdminAuthService) List() []*AdminAccount {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*AdminAccount, 0, len(s.accounts))
	for _, a := range s.accounts {
		out = append(out, copyAdminAccount(a))
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Role != out[j].Role {
			return out[i].Role == adminRoleOwner
		}
		return out[i].CreatedAt.Time.Before(out[j].CreatedAt.Time)
	})
	return out
}

type adminCtxKey string

const (
	adminAccKey  adminCtxKey = "adminAcc"
	adminSessKey adminCtxKey = "adminSess"
)

func currentAdmin(r *http.Request) *AdminAccount {
	if v, ok := r.Context().Value(adminAccKey).(*AdminAccount); ok {
		return v
	}
	return nil
}

func currentAdminSession(r *http.Request) *adminSession {
	if v, ok := r.Context().Value(adminSessKey).(*adminSession); ok {
		return v
	}
	return nil
}

func adminTokenFromRequest(r *http.Request) string {
	if c, err := r.Cookie(adminSessionCookie); err == nil && strings.TrimSpace(c.Value) != "" {
		return strings.TrimSpace(c.Value)
	}
	return strings.TrimSpace(r.Header.Get(adminSessionHeader))
}

func (a *App) adminPerm(perm string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if a.AdminAuth == nil || !isLoopbackIP(remoteIP(r)) {
			fail(w, http.StatusForbidden, "仅允许本机访问管理后台")
			return
		}
		token := adminTokenFromRequest(r)
		acc, sess := a.AdminAuth.Resolve(token)
		if acc == nil || sess == nil {
			fail(w, http.StatusUnauthorized, "请先登录管理后台")
			return
		}
		if perm != "" && !adminHasPerm(acc, perm) {
			fail(w, http.StatusForbidden, "当前账号无权访问该功能")
			return
		}
		ctx := context.WithValue(r.Context(), adminAccKey, acc)
		ctx = context.WithValue(ctx, adminSessKey, sess)
		next(w, r.WithContext(ctx))
	}
}

func setAdminSessionCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(adminSessionMax.Seconds()),
	})
}

func clearAdminSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
}

func (a *App) adminAuthRateLimited(w http.ResponseWriter, ip, scope string, limit int, window time.Duration) bool {
	var retry int
	if a.ActionRL.IsOverLimit("admin-"+scope, ip, limit, window, &retry) {
		if retry < 1 {
			retry = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		fail(w, http.StatusTooManyRequests, "操作过于频繁，请 "+strconv.Itoa(retry)+" 秒后再试")
		return true
	}
	return false
}

func (a *App) handleAdminAuthBootstrap(w http.ResponseWriter, r *http.Request) {
	if !isLoopbackIP(remoteIP(r)) {
		fail(w, http.StatusForbidden, "仅允许本机访问管理后台")
		return
	}
	ok(w, map[string]any{
		"needsSetup": a.AdminAuth.NeedsSetup(),
	})
}

func (a *App) handleAdminAuthCaptcha(w http.ResponseWriter, r *http.Request) {
	ip := remoteIP(r)
	if !isLoopbackIP(ip) {
		fail(w, http.StatusForbidden, "仅允许本机访问管理后台")
		return
	}
	if a.adminAuthRateLimited(w, ip, "captcha", 30, time.Minute) {
		return
	}
	id, img := a.AdminAuth.Captcha.Generate(ip)
	ok(w, map[string]any{"id": id, "image": img})
}

func (s *AdminAuthService) noteLogin(accId, ip string) {
	s.mu.Lock()
	if acc := s.findByIdLocked(accId); acc != nil {
		acc.LastLoginAt = Now()
		acc.LastLoginIp = ip
		s.saveLocked()
	}
	s.mu.Unlock()
}

type adminLoginReq struct {
	Username  string `json:"username"`
	Password  string `json:"password"`
	CaptchaId string `json:"captchaId"`
	Captcha   string `json:"captcha"`
}

func (a *App) handleAdminAuthLogin(w http.ResponseWriter, r *http.Request) {
	ip := remoteIP(r)
	if !isLoopbackIP(ip) {
		fail(w, http.StatusForbidden, "仅允许本机访问管理后台")
		return
	}
	if a.adminAuthRateLimited(w, ip, "login", 20, time.Minute) {
		return
	}
	var req adminLoginReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if req.Username == "" || req.Password == "" {
		fail(w, http.StatusBadRequest, "请输入用户名和密码")
		return
	}
	if len(req.Username) > 64 || len(req.Password) > 128 || len(req.CaptchaId) > 64 || len(req.Captcha) > 16 {
		fail(w, http.StatusBadRequest, "用户名或密码错误")
		return
	}
	acctKey := "admin:" + strings.ToLower(req.Username)

	// 锁定检查先于验证码校验，避免被用于无限试探
	if msg := a.AdminAuth.Guard.Check(ip, acctKey, a.AdminAuth.GuardSec); msg != "" {
		fail(w, http.StatusTooManyRequests, msg)
		return
	}
	if !a.AdminAuth.Captcha.Verify(req.CaptchaId, req.Captcha, ip) {
		a.AdminAuth.Guard.RecordFailure(ip, acctKey, a.AdminAuth.GuardSec)
		fail(w, http.StatusBadRequest, "验证码错误或已过期，请刷新后重试")
		return
	}

	acc, msg := a.AdminAuth.Authenticate(req.Username, req.Password)
	if msg != "" || acc == nil {
		a.AdminAuth.Guard.RecordFailure(ip, acctKey, a.AdminAuth.GuardSec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-login-fail", "admin": req.Username, "ip": ip})
		fail(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}
	a.AdminAuth.Guard.ResetAccount(acctKey)
	a.AdminAuth.noteLogin(acc.Id, ip)
	token := a.AdminAuth.NewSession(acc.Id, ip, r.UserAgent())
	setAdminSessionCookie(w, r, token)
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-login", "admin": acc.Username, "ip": ip})
	// 会话令牌只通过 httpOnly Cookie 下发，不在响应体返回
	ok(w, map[string]any{"account": adminAccountView(acc)})
}

func (a *App) handleAdminAuthMe(w http.ResponseWriter, r *http.Request) {
	acc := currentAdmin(r)
	if acc == nil {
		fail(w, http.StatusUnauthorized, "请先登录管理后台")
		return
	}
	ok(w, map[string]any{"account": adminAccountView(acc)})
}

func (a *App) handleAdminAuthLogout(w http.ResponseWriter, r *http.Request) {
	if sess := currentAdminSession(r); sess != nil {
		a.AdminAuth.Revoke(sess.Token)
	}
	clearAdminSessionCookie(w, r)
	ok(w, map[string]any{"ok": true})
}

type adminChangePasswordReq struct {
	CurrentPassword string `json:"currentPassword"`
	NewPassword     string `json:"newPassword"`
}

func (a *App) handleAdminAuthPassword(w http.ResponseWriter, r *http.Request) {
	acc := currentAdmin(r)
	sess := currentAdminSession(r)
	if acc == nil || sess == nil {
		fail(w, http.StatusUnauthorized, "请先登录管理后台")
		return
	}
	ip := clientIP(r)
	if a.adminAuthRateLimited(w, ip, "chpass", 15, time.Minute) {
		return
	}
	// 当前密码校验同样纳入失败锁定，防止持会话者无限制爆破当前密码
	acctKey := "admin-chpass:" + acc.Id
	if msg := a.AdminAuth.Guard.Check(ip, acctKey, a.AdminAuth.GuardSec); msg != "" {
		fail(w, http.StatusTooManyRequests, msg)
		return
	}
	var req adminChangePasswordReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	if len(req.CurrentPassword) > 128 || len(req.NewPassword) > 128 {
		fail(w, http.StatusBadRequest, "密码长度不正确")
		return
	}
	username, msg := a.AdminAuth.UpdatePassword(acc.Id, req.CurrentPassword, req.NewPassword)
	if msg != "" {
		if msg == "当前密码不正确" {
			a.AdminAuth.Guard.RecordFailure(ip, acctKey, a.AdminAuth.GuardSec)
		}
		fail(w, http.StatusBadRequest, msg)
		return
	}
	a.AdminAuth.Guard.ResetAccount(acctKey)
	// 旧会话全部吊销（包括当前旧令牌，防止旧 Cookie 继续可用）；随后换发全新会话。
	a.AdminAuth.RevokeAccount(acc.Id, "")
	token := a.AdminAuth.NewSession(acc.Id, ip, r.UserAgent())
	setAdminSessionCookie(w, r, token)
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-password-change", "admin": username, "ip": ip})
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleAdminAccountsList(w http.ResponseWriter, r *http.Request) {
	list := a.AdminAuth.List()
	rows := make([]map[string]any, 0, len(list))
	for _, acc := range list {
		rows = append(rows, adminAccountView(acc))
	}
	ok(w, map[string]any{"accounts": rows, "permissions": adminPermissionKeys})
}

type adminAccountCreateReq struct {
	Username    string   `json:"username"`
	Nickname    string   `json:"nickname"`
	Password    string   `json:"password"`
	Permissions []string `json:"permissions"`
}

func (a *App) handleAdminAccountsCreate(w http.ResponseWriter, r *http.Request) {
	me := currentAdmin(r)
	if me == nil {
		fail(w, http.StatusUnauthorized, "请先登录管理后台")
		return
	}
	var req adminAccountCreateReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	acc, msg := a.AdminAuth.CreateSub(me.Id, req.Username, req.Nickname, req.Password, req.Permissions)
	if msg != "" {
		if strings.Contains(msg, "已存在") {
			fail(w, http.StatusConflict, msg)
		} else {
			fail(w, http.StatusBadRequest, msg)
		}
		return
	}
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-create-sub", "admin": me.Username, "target": acc.Username})
	ok(w, map[string]any{"account": adminAccountView(acc)})
}

func (a *App) handleAdminAccountsUpdate(w http.ResponseWriter, r *http.Request) {
	me := currentAdmin(r)
	id := r.PathValue("id")
	var req struct {
		Nickname    string   `json:"nickname"`
		Permissions []string `json:"permissions"`
		Disabled    bool     `json:"disabled"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	acc, msg := a.AdminAuth.UpdateSub(id, req.Nickname, req.Permissions, req.Disabled)
	if msg != "" {
		status := http.StatusBadRequest
		if strings.Contains(msg, "不存在") {
			status = http.StatusNotFound
		}
		fail(w, status, msg)
		return
	}
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-update-sub", "admin": me.Username, "target": acc.Username, "disabled": acc.Disabled})
	ok(w, map[string]any{"account": adminAccountView(acc)})
}

func (a *App) handleAdminAccountsResetPassword(w http.ResponseWriter, r *http.Request) {
	me := currentAdmin(r)
	id := r.PathValue("id")
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	if msg := a.AdminAuth.ResetSubPassword(id, req.Password); msg != "" {
		status := http.StatusBadRequest
		if strings.Contains(msg, "不存在") {
			status = http.StatusNotFound
		}
		fail(w, status, msg)
		return
	}
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-reset-sub-password", "admin": me.Username, "target": id})
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleAdminAccountsDelete(w http.ResponseWriter, r *http.Request) {
	me := currentAdmin(r)
	id := r.PathValue("id")
	if me != nil && id == me.Id {
		fail(w, http.StatusBadRequest, "不能删除当前登录账号")
		return
	}
	if msg := a.AdminAuth.DeleteSub(id); msg != "" {
		status := http.StatusBadRequest
		if strings.Contains(msg, "不存在") {
			status = http.StatusNotFound
		}
		fail(w, status, msg)
		return
	}
	adminName := ""
	if me != nil {
		adminName = me.Username
	}
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-delete-sub", "admin": adminName, "target": id})
	ok(w, map[string]any{"ok": true})
}

func adminHostAllowed(host string) bool {
	host = strings.TrimSpace(host)
	if host == "" {
		return false
	}
	h := host
	if hh, _, err := net.SplitHostPort(host); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	h = strings.ToLower(h)
	return h == "127.0.0.1" || h == "localhost" || h == "::1"
}

func mwAdminHostGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !adminHostAllowed(r.Host) {
			fail(w, http.StatusForbidden, "forbidden host")
			return
		}
		if site := strings.ToLower(strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))); site == "cross-site" {
			fail(w, http.StatusForbidden, "forbidden cross-site request")
			return
		}
		origin := strings.TrimSpace(r.Header.Get("Origin"))
		if origin != "" && !adminOriginMatchesHost(origin, r.Host) {
			fail(w, http.StatusForbidden, "forbidden origin")
			return
		}
		if pathHasPrefix(r.URL.Path, "/api/admin") && isWriteMethod(r.Method) {
			if origin == "" {
				fail(w, http.StatusForbidden, "missing origin")
				return
			}
			if ref := strings.TrimSpace(r.Header.Get("Referer")); ref != "" && !refererTrusted(ref, r.Host, nil) {
				fail(w, http.StatusForbidden, "forbidden referer")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func adminOriginMatchesHost(origin, host string) bool {
	lower := strings.ToLower(origin)
	lower = strings.TrimPrefix(lower, "http://")
	lower = strings.TrimPrefix(lower, "https://")
	return adminHostEqual(lower, host)
}

func adminHostEqual(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == b {
		return true
	}
	pa, ha := splitHostPortLooseStr(a)
	pb, hb := splitHostPortLooseStr(b)
	if pa != pb {
		return false
	}
	loop := func(h string) bool { return h == "localhost" || h == "127.0.0.1" || h == "[::1]" || h == "::1" }
	return ha != "" && hb != "" && loop(ha) && loop(hb)
}

func splitHostPortLooseStr(s string) (port, host string) {
	if hh, pp, err := net.SplitHostPort(s); err == nil {
		return pp, strings.ToLower(hh)
	}
	return "", strings.ToLower(s)
}
