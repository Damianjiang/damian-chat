package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const refreshCookieName = "wx_refresh"
const refreshTokenTTL = 7 * 24 * time.Hour

var dummyAuthHash = HashPassword("timing-equalizer")

type authLoginRequest struct {
	Account   string
	Password  string
	CaptchaId string
	Captcha   string
	PassToken string
}

type authRegisterRequest struct {
	Account     string
	Password    string
	RegisterKey string
	CaptchaId   string
	Captcha     string
	PassToken   string
	Email       string
	EmailCode   string
}

type authEmailCodeRequest struct {
	Email     string
	Purpose   string
	CaptchaId string
	Captcha   string
	PassToken string
}

type authEmailLoginRequest struct {
	Email     string
	Code      string
	CaptchaId string
	Captcha   string
	PassToken string
}

type authRefreshRequest struct {
	RefreshToken string
}

func setRefreshCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		Path:     "/api/auth",
		MaxAge:   7 * 24 * 3600,
	})
}

func clearRefreshCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		HttpOnly: true,
		Secure:   isHTTPSRequest(r),
		SameSite: http.SameSiteStrictMode,
		Path:     "/api/auth",
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func presentedRefreshToken(r *http.Request, bodyToken string) string {
	if c, err := r.Cookie(refreshCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	return bodyToken
}

func authSmtpReady(sec *SecuritySettings) bool {
	_, ok := resolveSMTP(sec)
	return ok
}

func (a *App) ensureCacheKeyLocked(u *User) string {
	if u.CacheKey != "" {
		return u.CacheKey
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	u.CacheKey = base64.StdEncoding.EncodeToString(b)
	a.Store.MarkDirty()
	return u.CacheKey
}

func (a *App) issueSessionTokens(userID, ip, ua string) (access, refresh, sid, cacheKey string) {
	a.Store.Lock()
	// 在锁内按 ID 重新取用户指针，避免调用方传入跨锁指针造成并发读写竞争。
	u := a.Store.Users[userID]
	if u == nil {
		a.Store.Unlock()
		return "", "", "", ""
	}
	sid = newGUID()
	access, refresh = CreateTokens(u, sid)
	kicked := a.Store.BindSession(u.Id, sid, refresh, ua, ip)
	a.Store.RefreshTokens[HashRefreshToken(refresh)] = &RefreshToken{
		Value:     HashRefreshToken(refresh),
		UserId:    u.Id,
		ExpiresAt: Time{Time: Now().Add(refreshTokenTTL)},
	}
	cacheKey = deriveCacheKey(a.ensureCacheKeyLocked(u), sid)
	a.Store.Unlock()
	a.forceLogoutSessions(u.Id, kicked)
	return
}

func (a *App) forceLogoutSessions(userID string, sids []string) {
	if len(sids) == 0 {
		return
	}
	for _, sid := range sids {
		a.Store.RLock()
		var conns []string
		for cid, c := range a.Store.Connections {
			if c.UserId == userID && c.Sid == sid {
				conns = append(conns, cid)
			}
		}
		a.Store.RUnlock()
		if len(conns) > 0 {
			a.Hub.AbortConnections(conns, "ForceLogout", sid)
		}
	}
}

// publicUserByID 在读锁内生成用户视图快照，供解锁后响应使用。
func (a *App) publicUserByID(userID string) map[string]any {
	a.Store.RLock()
	defer a.Store.RUnlock()
	u := a.Store.Users[userID]
	if u == nil {
		return map[string]any{}
	}
	return publicAuthUser(u)
}

func publicAuthUser(u *User) map[string]any {
	return map[string]any{
		"id":           u.Id,
		"phone":        u.Phone,
		"nickname":     u.Nickname,
		"avatar":       u.Avatar,
		"wxId":         u.WxId,
		"wxIdCustom":   u.WxIdCustom,
		"wxIdPrompted": u.WxIdPrompted,
		"email":        u.Email,
		"signature":    u.Signature,
		"region":       u.Region,
		"gender":       u.Gender,
		"banned":       u.Banned,
		"createdAt":    u.CreatedAt,
		"privacy":      privacySnapshot(u),
	}
}

func (a *App) notifyAccountSecurity(userId string, payload map[string]any) {
	defer func() { _ = recover() }()
	conns := a.Store.ConnectionsOf(userId)
	if len(conns) > 0 {
		a.Hub.SendToConnections(conns, "AccountSecurity", payload)
	}
}

func (a *App) handleLoginTheme(w http.ResponseWriter, r *http.Request) {
	c := a.LoginBg.Get()
	image := ""
	if c.Mode == "image" {
		image = "/api/auth/login-bg/" + c.Image
	}
	ok(w, map[string]any{
		"mode":        c.Mode,
		"rippleColor": c.RippleColor,
		"color":       c.Color,
		"image":       image,
	})
}

func authMimeByExt(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	default:
		return "application/octet-stream"
	}
}

func (a *App) handleLoginBg(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	data := a.LoginBg.Read(name)
	if data == nil {
		fail(w, http.StatusNotFound, "文件不存在")
		return
	}
	w.Header().Set("Content-Type", authMimeByExt(name))
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func (a *App) handleCaptcha(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	// 图形验证码签发同样限流（按 IP 与 /24 网段），防止批量刷图做离线识别或耗尽内存。
	var retry int
	if a.ActionRL != nil {
		over := a.ActionRL.IsOverLimit("captcha-gen", ip, captchaRateLimit, captchaRateWindow, &retry)
		if !over {
			if sk := ipSubnetKey(ip); sk != "" {
				over = a.ActionRL.IsOverLimit("captcha-gen", "net:"+sk, captchaRateLimit*4, captchaRateWindow, &retry)
			}
		}
		if over {
			if retry < 1 {
				retry = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			fail(w, http.StatusTooManyRequests, fmt.Sprintf("操作过于频繁，%d 秒后再试", retry))
			return
		}
	}
	id, dataURL := a.Captcha.Generate(ip)
	ok(w, map[string]any{"captchaId": id, "image": dataURL})
}

func (a *App) handlePolicy(w http.ResponseWriter, r *http.Request) {
	smtpReady := authSmtpReady(a.Sec)
	registerMode := a.Sec.RegisterMode
	if registerMode != "email" {
		registerMode = "direct"
	}
	registerOpen := strings.TrimSpace(a.Sec.RegisterKey) != ""
	if registerMode == "email" {
		registerOpen = smtpReady
	}
	if !a.Sec.Features().EnableRegistration {
		registerOpen = false
	}
	cfgMode := a.Sec.ChallengeMode
	if !isValidChallengeMode(cfgMode) {
		cfgMode = ChallengeModeBoth
	}
	challenge := a.challengeModeFor(r)
	humanOn := challenge != challengeNone
	resp := map[string]any{
		"slider":        humanOn && cfgMode != ChallengeModeCaptcha,
		"captcha":       humanOn && cfgMode != ChallengeModeSlider,
		"challenge":     challenge,
		"challengeMode": cfgMode,
		"registerOpen":  registerOpen,
		"registerMode":  registerMode,
		"smtpReady":     smtpReady,
		"siteName":      normalizeSiteName(a.Sec.SiteName),
		"statusEnabled": a.Sec.StatusVisibility().Public,
	}
	for k, v := range a.featuresBody() {
		resp[k] = v
	}
	ok(w, resp)
}

func (a *App) handleEmailCode(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	var req authEmailCodeRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	purpose := strings.ToLower(strings.TrimSpace(req.Purpose))
	if purpose == "" {
		purpose = "register"
	}
	if len(req.Email) > 254 || len(req.CaptchaId) > 64 || len(req.Captcha) > 16 || len(req.PassToken) > 512 || len(purpose) > 16 || !validEmailPurpose(purpose) {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	if !authSmtpReady(a.Sec) {
		fail(w, http.StatusBadRequest, "管理员尚未配置邮件服务（SMTP），请联系管理员")
		return
	}
	if purpose == "register" && a.Sec.RegisterMode != "email" {
		fail(w, http.StatusForbidden, "邮箱验证码注册未开启")
		return
	}
	me := currentUserID(r)
	if purpose == "bind" && me == "" {
		fail(w, http.StatusUnauthorized, "未认证")
		return
	}

	// 人机验证：所有用途（注册/登录/绑定邮箱）统一按服务端判定的环境选择验证方式，
	// 正常环境只认一次性滑块票据，异常环境只认一次性图形验证码，两种凭据不能互相替代。
	res := a.verifyHuman(r, req.CaptchaId, req.Captcha, req.PassToken, ip)
	if !res.Passed {
		a.Guard.RecordFailure(ip, "", a.Sec)
		failChallenge(w, http.StatusBadRequest, res.Msg, res.Mode)
		return
	}

	em := normalizeEmail(req.Email)
	if !validEmail(em) {
		fail(w, http.StatusBadRequest, "请输入正确的邮箱地址")
		return
	}
	if purpose != "login" && a.Sec.BlockTempEmail && isDisposableEmail(em) {
		fail(w, http.StatusBadRequest, "不支持临时邮箱或一次性邮箱，请使用常用邮箱")
		return
	}

	deliver := true
	switch purpose {
	case "login":
		// 仅向已注册且未停用的邮箱发送登录验证码；无论邮箱是否存在都返回相同结果，避免枚举账号。
		// 不存在的邮箱仍走同一套冷却/限额记账（只是不真正发信），保证响应、倒计时与后续重发限制完全一致。
		a.Store.RLock()
		u := a.Store.FindUserByEmail(em)
		exists, banned := u != nil, u != nil && u.Banned
		a.Store.RUnlock()
		if !exists || banned {
			deliver = false
		}
	case "register":
		// 注册前先确认邮箱没有被占用，避免收完验证码才提示冲突
		a.Store.Lock()
		conflict := a.Store.identifierConflictLocked("", em, "")
		a.Store.Unlock()
		if conflict != "" {
			fail(w, http.StatusConflict, conflict)
			return
		}
	case "bind":
		a.Store.Lock()
		conflict := a.Store.identifierConflictLocked("", em, me)
		a.Store.Unlock()
		if conflict != "" {
			fail(w, http.StatusConflict, conflict)
			return
		}
	}

	errMsg, retryAfter := a.EmailCodes.Send(em, ip, purpose, requestLang(r), deliver)
	if errMsg != "" {
		// SMTP 故障属服务端错误：只计 IP，不把用户输入的任意串计入账号防护
		a.Guard.RecordFailure(ip, "", a.Sec)
		if retryAfter > 0 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":      localizeMessage(writerLang(w), errMsg),
				"retryAfter": retryAfter,
				"cooldown":   retryAfter,
			})
			return
		}
		fail(w, http.StatusBadRequest, errMsg)
		return
	}
	ok(w, map[string]any{"ok": true, "cooldown": int(emailCodeCooldown.Seconds()), "expiresIn": int(emailCodeTTL.Seconds())})
}

// handleEmailCodeStatus 返回当前 IP 针对指定邮箱的剩余发送冷却秒数，供页面刷新后恢复倒计时。
func (a *App) handleEmailCodeStatus(w http.ResponseWriter, r *http.Request) {
	email := normalizeEmail(r.URL.Query().Get("email"))
	if len(email) > 254 || !validEmail(email) {
		ok(w, map[string]any{"cooldown": 0, "retryAfter": 0})
		return
	}
	remain := 0
	if a.EmailCodes != nil {
		remain = a.EmailCodes.Cooldown(email, clientIP(r))
	}
	ok(w, map[string]any{"cooldown": remain, "retryAfter": remain})
}

func (a *App) handleLogin(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	ua := userAgentHeader(r)
	var req authLoginRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	account := strings.TrimSpace(req.Account)
	if len(account) > 254 || len(req.Password) > 128 || len(req.CaptchaId) > 64 || len(req.Captcha) > 16 || len(req.PassToken) > 512 {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}

	if blocked := a.Guard.Check(ip, account, a.Sec); blocked != "" {
		fail(w, http.StatusTooManyRequests, blocked)
		return
	}

	human := a.verifyHuman(r, req.CaptchaId, req.Captcha, req.PassToken, ip)
	if !human.Passed {
		a.Guard.RecordFailure(ip, "", a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": human.Reason, "account": account, "ip": ip, "ua": ua})
		failChallenge(w, http.StatusBadRequest, human.Msg, human.Mode)
		return
	}

	var user *User
	var snapshot Time
	var storedHash string
	var banned bool
	a.Store.Lock()
	// 注册账号、绑定邮箱、大面号都可以用来登录（账号与邮箱不区分大小写）
	user = a.Store.findUserByLoginAccountLocked(account)
	if user != nil {
		snapshot = user.PasswordChangedAt
		storedHash = user.Password
		banned = user.Banned
	}
	a.Store.Unlock()

	if user == nil {
		// 假 Verify：账号不存在时也执行一次同成本哈希比较，抹平时序
		VerifyPassword(req.Password, dummyAuthHash)
	}
	if user == nil || !VerifyPassword(req.Password, storedHash) {
		a.Guard.RecordFailure(ip, account, a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "fail", "account": account, "ip": ip, "ua": ua})
		fail(w, http.StatusUnauthorized, "账号或密码错误，请重试")
		return
	}

	// 封禁检查在密码验证之后：无密码者探测不到账号状态
	if banned {
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "banned", "account": account, "ip": ip})
		fail(w, http.StatusForbidden, "该账号已被管理员停用")
		return
	}

	var upgradedHash string
	needsRehash := PasswordNeedsRehash(storedHash)
	if needsRehash {
		upgradedHash = HashPassword(req.Password)
	}

	// 改密 TOCTOU：密码验证期间用户改了密码 → 在途登录不得签发新会话
	userID := user.Id
	a.Store.Lock()
	user = a.Store.Users[userID]
	if user == nil || !user.PasswordChangedAt.Equal(snapshot.Time) {
		a.Store.Unlock()
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "fail-stale-password", "user": userID, "account": account, "ip": ip, "ua": ua})
		fail(w, http.StatusUnauthorized, "账号或密码错误，请重试")
		return
	}
	if needsRehash && PasswordNeedsRehash(user.Password) {
		user.Password = upgradedHash
		a.Store.MarkDirty()
	}
	sessions := a.Store.LoginSessions[userID]
	newDevice := len(sessions) > 0
	for _, s := range sessions {
		if s.Device == ua {
			newDevice = false
			break
		}
	}
	a.Store.Unlock()

	a.Guard.ResetAccount(account)
	a.EmailCodes.ResetIPDaily(ip)
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "ok", "user": userID, "account": account, "ip": ip, "ua": ua, "newDevice": newDevice})
	if newDevice {
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "new-device-login", "user": userID, "ip": ip, "ua": ua})
	}

	access, refresh, _, cacheKey := a.issueSessionTokens(userID, ip, ua)
	if newDevice {
		a.notifyAccountSecurity(userID, map[string]any{
			"type":   "new-device-login",
			"device": ua,
			"ip":     ip,
			"time":   Now(),
		})
	}
	setRefreshCookie(w, r, refresh)
	ok(w, map[string]any{
		"accessToken": access,
		"expiresIn":   7200,
		"cacheKey":    cacheKey,
		"user":        a.publicUserByID(userID),
	})
}

func (a *App) handleLoginEmail(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	ua := userAgentHeader(r)
	var req authEmailLoginRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	if len(req.Email) > 254 || len(req.Code) > 16 || len(req.CaptchaId) > 64 || len(req.Captcha) > 16 || len(req.PassToken) > 512 {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	email := normalizeEmail(req.Email)
	if !validEmail(email) {
		fail(w, http.StatusBadRequest, "请输入正确的邮箱地址")
		return
	}
	if !authSmtpReady(a.Sec) {
		fail(w, http.StatusBadRequest, "管理员尚未配置邮件服务（SMTP），请联系管理员")
		return
	}

	if blocked := a.Guard.Check(ip, email, a.Sec); blocked != "" {
		fail(w, http.StatusTooManyRequests, blocked)
		return
	}
	human := a.verifyHuman(r, req.CaptchaId, req.Captcha, req.PassToken, ip)
	if !human.Passed {
		a.Guard.RecordFailure(ip, "", a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "email-" + human.Reason, "account": email, "ip": ip, "ua": ua})
		failChallenge(w, http.StatusBadRequest, human.Msg, human.Mode)
		return
	}

	a.Store.RLock()
	user := a.Store.FindUserByEmail(email)
	userIDFound := ""
	if user != nil {
		userIDFound = user.Id
	}
	a.Store.RUnlock()
	if userIDFound == "" {
		a.Guard.RecordFailure(ip, email, a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "email-login-fail", "account": email, "ip": ip, "ua": ua})
		fail(w, http.StatusUnauthorized, "邮箱或验证码错误")
		return
	}
	if codeErr := a.EmailCodes.Verify(email, req.Code, "login"); codeErr != "" {
		a.Guard.RecordFailure(ip, email, a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "email-login-code-fail", "reason": codeErr, "account": email, "ip": ip, "ua": ua})
		fail(w, http.StatusUnauthorized, "邮箱或验证码错误")
		return
	}

	a.Store.Lock()
	user = a.Store.Users[userIDFound]
	if user == nil || !strings.EqualFold(user.Email, email) || user.Banned {
		banned := user != nil && user.Banned
		a.Store.Unlock()
		a.Guard.RecordFailure(ip, email, a.Sec)
		if banned {
			a.Log.Write("auth", map[string]any{"ts": Now(), "result": "banned", "user": userIDFound, "account": email, "ip": ip})
			fail(w, http.StatusForbidden, "该账号已被管理员停用")
			return
		}
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "email-login-fail", "account": email, "ip": ip, "ua": ua})
		fail(w, http.StatusUnauthorized, "邮箱或验证码错误")
		return
	}
	sessions := a.Store.LoginSessions[user.Id]
	newDevice := len(sessions) > 0
	for _, s := range sessions {
		if s.Device == ua {
			newDevice = false
			break
		}
	}
	userID := user.Id
	a.Store.Unlock()

	a.Guard.ResetAccount(email)
	a.EmailCodes.ResetIPDaily(ip)
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "ok", "method": "email-code", "user": userID, "account": email, "ip": ip, "ua": ua, "newDevice": newDevice})
	if newDevice {
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "new-device-login", "user": userID, "ip": ip, "ua": ua})
	}
	access, refresh, _, cacheKey := a.issueSessionTokens(userID, ip, ua)
	if newDevice {
		a.notifyAccountSecurity(userID, map[string]any{
			"type":   "new-device-login",
			"device": ua,
			"ip":     ip,
			"time":   Now(),
		})
	}
	setRefreshCookie(w, r, refresh)
	ok(w, map[string]any{
		"accessToken": access,
		"expiresIn":   7200,
		"cacheKey":    cacheKey,
		"user":        a.publicUserByID(userID),
	})
}

func (a *App) handleRegister(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	ua := userAgentHeader(r)
	var req authRegisterRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	account := strings.TrimSpace(req.Account)
	if len(account) > 128 || len(req.Password) > 128 || len(req.RegisterKey) > 128 || len(req.Email) > 254 || len(req.EmailCode) > 16 || len(req.CaptchaId) > 64 || len(req.Captcha) > 16 || len(req.PassToken) > 512 {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}

	if blocked := a.Guard.Check(ip, account, a.Sec); blocked != "" {
		fail(w, http.StatusTooManyRequests, blocked)
		return
	}

	emailMode := a.Sec.RegisterMode == "email"
	if emailMode {
		if !authSmtpReady(a.Sec) {
			fail(w, http.StatusForbidden, "管理员尚未配置邮件服务（SMTP），请联系管理员")
			return
		}
	} else if strings.TrimSpace(a.Sec.RegisterKey) == "" {
		fail(w, http.StatusForbidden, "注册未开放，请联系管理员获取注册密码")
		return
	}

	human := a.verifyHuman(r, req.CaptchaId, req.Captcha, req.PassToken, ip)
	if !human.Passed {
		a.Guard.RecordFailure(ip, "", a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": human.Reason, "account": account, "ip": ip, "ua": ua})
		failChallenge(w, http.StatusBadRequest, human.Msg, human.Mode)
		return
	}

	if !emailMode && !a.Sec.RegisterKeyMatches(req.RegisterKey) {
		a.Guard.RecordFailure(ip, "", a.Sec)
		a.Log.Write("auth", map[string]any{"ts": Now(), "result": "register-key-fail", "account": account, "ip": ip, "ua": ua})
		fail(w, http.StatusForbidden, "注册密码不正确（管理员可在后台修改）")
		return
	}

	email := ""
	if emailMode {
		email = strings.ToLower(strings.TrimSpace(req.Email))
		if !validEmail(email) {
			fail(w, http.StatusBadRequest, "请输入正确的邮箱地址")
			return
		}
		if a.Sec.BlockTempEmail && isDisposableEmail(email) {
			fail(w, http.StatusBadRequest, "不支持临时邮箱或一次性邮箱，请使用常用邮箱")
			return
		}
		account = email
	} else if !IsAccount(account) {
		fail(w, http.StatusBadRequest, "账号需为 11 位手机号、3-32 位字母/数字/下划线，或 2-16 位中文")
		return
	}

	if pwErr := ValidatePassword(req.Password); pwErr != "" {
		fail(w, http.StatusBadRequest, pwErr)
		return
	}
	// Argon2id 计算放到全局锁外，避免阻塞其它请求
	passwordHash := HashPassword(req.Password)

	var user *User
	checkAccount := account
	if emailMode {
		checkAccount = ""
	}
	// 先在读锁下做冲突检查，再在锁外校验邮箱验证码：避免独占锁内再套一层验证码锁，
	// 高注册并发时不会互相排队拖慢整个服务。
	a.Store.RLock()
	conflict := a.Store.identifierConflictLocked(checkAccount, email, "")
	a.Store.RUnlock()
	if conflict != "" {
		a.Guard.RecordFailure(ip, account, a.Sec)
		fail(w, http.StatusConflict, conflict)
		return
	}
	if emailMode {
		// 邮箱验证码必须属于本次注册的邮箱；放在冲突检查之后校验，失败时不会白白消耗验证码。
		if codeErr := a.EmailCodes.Verify(email, req.EmailCode, "register"); codeErr != "" {
			fail(w, http.StatusBadRequest, codeErr)
			return
		}
	}
	a.Store.Lock()
	// 唯一性复检（TOCTOU）：覆盖 注册账号 / 邮箱 / 大面号 三个字段，全部不区分大小写。
	conflict = a.Store.identifierConflictLocked(checkAccount, email, "")
	if conflict != "" {
		a.Store.Unlock()
		a.Guard.RecordFailure(ip, account, a.Sec)
		fail(w, http.StatusConflict, conflict)
		return
	}
	user = a.Store.RegisterUserHashed(account, passwordHash)
	if email != "" {
		user.Email = email
	}
	if emailMode {
		// RegisterUserHashed 已为邮箱账号生成唯一大面号，这里只补昵称
		user.WxIdCustom = false
		user.Nickname = "用户" + user.WxId[len(user.WxId)-4:]
	}
	// 新注册用户不再弹「设置大面号」引导；需要时可在设置里自行修改
	user.WxIdPrompted = true
	a.Store.Unlock()

	a.sendWelcomeNotice(user.Id)
	a.Guard.ResetAccount(account)
	a.EmailCodes.ResetIPDaily(ip)
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "register-ok", "user": user.Id, "account": account, "ip": ip, "ua": ua})

	access, refresh, _, cacheKey := a.issueSessionTokens(user.Id, ip, ua)
	setRefreshCookie(w, r, refresh)
	ok(w, map[string]any{
		"accessToken": access,
		"expiresIn":   7200,
		"cacheKey":    cacheKey,
		"user":        a.publicUserByID(user.Id),
	})
}

func (a *App) handleRefresh(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	ua := userAgentHeader(r)
	var req authRefreshRequest
	_ = readJSON(r, &req)
	presented := presentedRefreshToken(r, req.RefreshToken)
	if len(presented) > 512 {
		presented = ""
	}

	var refresh, sid, cacheKey, access, kickedUser string
	var kicked []string
	errMsg := ""

	a.Store.Lock()
	now := Now()
	for k, rt := range a.Store.RefreshTokens {
		if rt.ExpiresAt.Before(now.Time) {
			delete(a.Store.RefreshTokens, k)
		}
	}

	switch {
	case presented == "":
		errMsg = "refresh token 无效"
	default:
		if rt, exists := a.Store.RefreshTokens[HashRefreshToken(presented)]; !exists || rt.ExpiresAt.Before(now.Time) {
			errMsg = "refresh token 无效"
		} else if u, ok := a.Store.Users[rt.UserId]; !ok {
			errMsg = "用户不存在"
		} else if u.Banned {
			errMsg = "账号已停用"
		} else {
			delete(a.Store.RefreshTokens, HashRefreshToken(presented))
			// 解析旧 token 所属设备会话：sid 延续到新令牌；旧令牌没有会话则新建一条
			oldSid := a.Store.FindSessionIdByToken(presented)
			if oldSid != "" {
				sid = oldSid
			} else {
				sid = newGUID()
			}
			access, refresh = CreateTokens(u, sid)
			a.Store.RefreshTokens[HashRefreshToken(refresh)] = &RefreshToken{
				Value:     HashRefreshToken(refresh),
				UserId:    u.Id,
				ExpiresAt: Time{Time: now.Add(refreshTokenTTL)},
			}
			kicked = a.Store.BindSession(u.Id, sid, refresh, ua, ip)
			kickedUser = u.Id
			cacheKey = deriveCacheKey(a.ensureCacheKeyLocked(u), sid)
		}
	}
	a.Store.Unlock()
	a.forceLogoutSessions(kickedUser, kicked)

	if errMsg != "" {
		clearRefreshCookie(w, r)
		fail(w, http.StatusUnauthorized, errMsg)
		return
	}
	setRefreshCookie(w, r, refresh)
	ok(w, map[string]any{
		"accessToken": access,
		"expiresIn":   7200,
		"cacheKey":    cacheKey,
	})
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	var req authRefreshRequest
	_ = readJSON(r, &req)
	presented := presentedRefreshToken(r, req.RefreshToken)
	if len(presented) > 512 {
		presented = ""
	}
	me := currentUserID(r)
	mySid := currentSid(r)
	type sessTarget struct{ uid, sid string }
	targets := map[sessTarget]bool{}
	var conns []string

	a.Store.Lock()
	if presented != "" {
		delete(a.Store.RefreshTokens, HashRefreshToken(presented))
		if me != "" {
			if sid := a.Store.FindSessionIdByToken(presented); sid != "" {
				targets[sessTarget{me, sid}] = true
			}
			a.Store.EndSessionByToken(me, presented)
		} else if zuid, zsid, ok := a.Store.TryFindSessionByToken(presented); ok {
			targets[sessTarget{zuid, zsid}] = true
			a.Store.EndSession(zuid, zsid)
		}
	}
	// 即使没有 refresh cookie，也按 access token 的 sid 结束当前设备会话。
	if me != "" && mySid != "" {
		if a.Store.EndSession(me, mySid) {
			targets[sessTarget{me, mySid}] = true
		}
	}
	// 被结束会话的 WebSocket 连接必须同步断开，否则旧连接仍可继续接收实时消息。
	for cid, c := range a.Store.Connections {
		if c != nil && targets[sessTarget{c.UserId, c.Sid}] {
			conns = append(conns, cid)
		}
	}
	a.Store.Unlock()

	if len(conns) > 0 {
		a.Hub.AbortConnections(conns, "ForceLogout", "*")
	}

	clearRefreshCookie(w, r)
	ok(w, map[string]any{"ok": true})
}
