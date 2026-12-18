package main

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

type changeWxIdRequest struct {
	WxId      string
	PassToken *string
}

type bindEmailRequest struct {
	Email    string
	Code     string
	Password string
}

type updateProfileRequest struct {
	Nickname  *string
	Signature *string
	Region    *string
	Gender    *string
	Avatar    *string
	Privacy   map[string]bool
	PassToken *string
}

type changePasswordRequest struct {
	OldPassword string
	NewPassword string
	CaptchaId   *string
	Captcha     *string
	PassToken   *string
}

func privacySnapshot(u *User) map[string]bool {
	out := make(map[string]bool, len(knownPrivacyKeys))
	for k := range knownPrivacyKeys {
		out[k] = privacyOn(u, k)
	}
	return out
}

func publicProfile(u *User, isFriend bool) map[string]any {
	allow := func(key string) bool {
		v, ok := u.Privacy[key]
		return isFriend && (!ok || v)
	}
	sigVisible := isFriend
	if v, ok := u.Privacy["signatureVisible"]; !ok || v {
		sigVisible = true
	}
	phone := ""
	if allow("phone") {
		phone = u.Phone
	}
	wxId := ""
	if allow("wxId") {
		wxId = u.WxId
	}
	signature := ""
	if sigVisible {
		signature = u.Signature
	}
	return map[string]any{
		"id":        u.Id,
		"nickname":  u.Nickname,
		"avatar":    u.Avatar,
		"phone":     phone,
		"wxId":      wxId,
		"signature": signature,
		"region":    u.Region,
		"gender":    u.Gender,
		"online":    false,
	}
}

func selfProfile(u *User) map[string]any {
	p := publicProfile(u, true)
	p["wxIdCustom"] = u.WxIdCustom
	p["wxIdChangedAt"] = u.WxIdChangedAt
	p["wxIdPrompted"] = u.WxIdPrompted
	p["email"] = u.Email
	p["createdAt"] = u.CreatedAt
	p["privacy"] = privacySnapshot(u)
	// 仅返回给本人的本地缓存加密密钥，用于刷新页面/重开浏览器后恢复 IndexedDB 缓存
	p["cacheKey"] = u.CacheKey
	return p
}

func writeRateLimit(w http.ResponseWriter, retry int, msg string) {
	w.Header().Set("Retry-After", fmt.Sprintf("%d", retry))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		"error":      fmt.Sprintf(msg, retry),
		"retryAfter": retry,
	})
}

type bindPwdFailEntry struct {
	Count       int
	WindowStart Time
}

var bindPwdFails = map[string]bindPwdFailEntry{}
var bindPwdFailsMu sync.Mutex

func (a *App) handleUserMe(w http.ResponseWriter, r *http.Request) {
	a.Store.Lock()
	u := a.findUser(r)
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	// 兼容早期已登录但尚未下发缓存密钥的会话：首次取 /users/me 时补发并持久化
	_ = a.ensureCacheKeyLocked(u)
	// DTO 在锁内生成：解锁后再读 User 字段会与并发资料修改产生数据竞争。
	prof := selfProfile(u)
	a.Store.Unlock()
	ok(w, prof)
}

func (a *App) handleUserById(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	a.Store.Lock()
	u, found := a.Store.Users[id]
	if !found {
		a.Store.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "用户不存在"})
		return
	}
	if u.Id == me {
		prof := selfProfile(u)
		a.Store.Unlock()
		ok(w, prof)
		return
	}
	isFriend := false
	for _, c := range a.Store.Contacts[me] {
		if c.OtherUserId == id {
			isFriend = true
			break
		}
	}
	prof := publicProfile(u, isFriend)
	prof["online"] = a.Store.visibleOnlineLocked(me, id)
	a.Store.Unlock()
	ok(w, prof)
}

func (a *App) handleChangeWxId(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req changeWxIdRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}

	var retry int
	if a.ActionRL.PeekOverLimit("wxid-change", me, 5, time.Hour, &retry) {
		writeRateLimit(w, retry, "操作过于频繁，%d 秒后再试")
		return
	}

	{
		cooldown := a.Sec.WxIdChangeCooldownDays
		if cooldown > 0 {
			a.Store.Lock()
			var next time.Time
			blocked := false
			if u := a.Store.Users[me]; u != nil && !u.WxIdChangedAt.IsZero() {
				last := u.WxIdChangedAt
				if Now().Sub(last.Time).Hours() < float64(cooldown)*24 {
					next = last.Time.Add(time.Duration(cooldown) * 24 * time.Hour)
					blocked = true
				}
			}
			a.Store.Unlock()
			if blocked {
				writeJSON(w, http.StatusBadRequest, map[string]any{
					"error":         fmt.Sprintf("修改太频繁，%s 后才能再次修改", next.Format("2006-01-02")),
					"nextAllowedAt": next,
				})
				return
			}
		}
	}

	ip := clientIP(r)
	passToken := ""
	if req.PassToken != nil {
		passToken = *req.PassToken
	}
	if len(passToken) > 512 || len(req.WxId) > 64 {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	pass := a.Slider.ConsumePass(passToken, ip)
	if pass != SliderPassOK {
		a.Log.Write("auth", map[string]any{
			"ts": Now(), "result": "wxid-slider-missing", "user": me, "ip": ip,
		})
		errMsg := "修改大面号前请先完成安全验证"
		if pass == SliderPassNotReady {
			errMsg = "安全检测尚未完成，请稍候重试"
		}
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": errMsg, "needCaptcha": true,
		})
		return
	}

	wxId := strings.ToLower(strings.TrimSpace(req.WxId))
	if !IsWxId(wxId) {
		fail(w, http.StatusBadRequest, "大面号需 6-20 位，小写字母开头，可含数字/下划线/连字符")
		return
	}

	a.Store.Lock()
	u := a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}

	cooldown := a.Sec.WxIdChangeCooldownDays
	if cooldown < 0 {
		cooldown = 0
	}
	if cooldown > 0 && !u.WxIdChangedAt.IsZero() {
		last := u.WxIdChangedAt
		if Now().Sub(last.Time).Hours() < float64(cooldown)*24 {
			next := last.Add(time.Duration(cooldown) * 24 * time.Hour)
			a.Store.Unlock()
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error":         fmt.Sprintf("修改太频繁，%s 后才能再次修改", next.Format("2006-01-02")),
				"nextAllowedAt": next,
			})
			return
		}
	}

	// 大面号不得与任何其它用户的 大面号 / 注册账号 / 绑定邮箱 重名（不区分大小写），
	// 校验与写入在同一把锁内完成，避免并发提交互相覆盖。
	if msg := a.Store.wxIdConflictLocked(wxId, me); msg != "" {
		a.Store.Unlock()
		writeJSON(w, http.StatusConflict, map[string]any{"error": localizeMessage(writerLang(w), msg)})
		return
	}

	u.WxId = wxId
	u.WxIdCustom = true
	u.WxIdChangedAt = Now()
	u.WxIdPrompted = true
	prof := selfProfile(u)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.ActionRL.Hit("wxid-change", me, time.Hour)
	ok(w, prof)
}

func (a *App) handleAckWxIdPrompt(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	a.Store.Lock()
	u := a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	u.WxIdPrompted = true
	prof := selfProfile(u)
	a.Store.MarkDirty()
	a.Store.Unlock()
	ok(w, prof)
}

func (a *App) handleBindEmail(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req bindEmailRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !validEmail(email) {
		fail(w, http.StatusBadRequest, "请输入正确的邮箱地址")
		return
	}
	if a.Sec.BlockTempEmail && isDisposableEmail(email) {
		fail(w, http.StatusBadRequest, "不支持临时邮箱或一次性邮箱，请使用常用邮箱")
		return
	}

	ip := clientIP(r)
	bindPwdFailsMu.Lock()
	now := Now()
	for k, e := range bindPwdFails {
		if now.Sub(e.WindowStart.Time) > 15*time.Minute {
			delete(bindPwdFails, k)
		}
	}
	entry := bindPwdFails[me]
	pinWindow := now.Sub(entry.WindowStart.Time) < 15*time.Minute
	if pinWindow && entry.Count >= 5 {
		bindPwdFailsMu.Unlock()
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error": "密码错误次数过多，请 15 分钟后再试",
		})
		return
	}

	a.Store.Lock()
	u := a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		bindPwdFailsMu.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	oldPasswordOk := VerifyPassword(req.Password, u.Password)
	a.Store.Unlock()

	if !oldPasswordOk {
		if pinWindow {
			entry.Count++
		} else {
			entry.Count = 1
			entry.WindowStart = now
		}
		bindPwdFails[me] = entry
		bindPwdFailsMu.Unlock()
		a.Log.Write("auth", map[string]any{
			"ts": Now(), "result": "bind-email-wrong-password", "user": me, "ip": ip,
		})
		fail(w, http.StatusBadRequest, "账号密码不正确")
		return
	}
	delete(bindPwdFails, me)
	bindPwdFailsMu.Unlock()

	// 先检查邮箱是否可用，再校验验证码，避免邮箱冲突时白白消耗验证码
	a.Store.Lock()
	conflict := a.Store.identifierConflictLocked("", email, me)
	a.Store.Unlock()
	if conflict != "" {
		fail(w, http.StatusConflict, conflict)
		return
	}
	if codeErr := a.EmailCodes.Verify(email, req.Code, "bind"); codeErr != "" {
		fail(w, http.StatusBadRequest, codeErr)
		return
	}

	a.Store.Lock()
	u = a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if conflict := a.Store.identifierConflictLocked("", email, me); conflict != "" {
		a.Store.Unlock()
		fail(w, http.StatusConflict, conflict)
		return
	}
	u.Email = email
	prof := selfProfile(u)
	a.Store.MarkDirty()
	a.Store.Unlock()

	a.Log.Write("auth", map[string]any{
		"ts": Now(), "result": "email-changed", "user": me, "ip": ip,
	})
	a.Hub.SendToUserConnections(me, "AccountSecurity", map[string]any{
		"type": "email-changed", "email": email, "time": Now(),
	})
	ok(w, prof)
}

func (a *App) handleMySessions(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	mySid := currentSid(r)
	a.Store.Lock()
	list := append([]*LoginSession{}, a.Store.LoginSessions[me]...)
	a.Store.Unlock()

	sort.Slice(list, func(i, j int) bool {
		return list[i].LastSeen.After(list[j].LastSeen.Time)
	})

	out := make([]map[string]any, 0, len(list))
	for _, x := range list {
		if x == nil {
			continue
		}
		out = append(out, map[string]any{
			"id":        x.Id,
			"device":    x.Device,
			"lastIp":    x.LastIp,
			"lastSeen":  x.LastSeen,
			"createdAt": x.CreatedAt,
			"current":   x.Id == mySid,
		})
	}
	ok(w, out)
}

func (a *App) handleKickSession(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	sid := r.PathValue("sid")
	mySid := currentSid(r)

	var retry int
	if a.ActionRL.IsOverLimit("session-kick", me, 5, time.Hour, &retry) {
		writeRateLimit(w, retry, "操作过于频繁，%d 秒后再试")
		return
	}
	if sid == mySid {
		fail(w, http.StatusBadRequest, "不能踢出当前设备（请用退出登录）")
		return
	}

	a.Store.Lock()
	kicked := a.Store.EndSession(me, sid)
	var conns []string
	if kicked {
		for cid, c := range a.Store.Connections {
			if c.UserId == me && c.Sid == sid {
				conns = append(conns, cid)
			}
		}
	}
	a.Store.Unlock()

	if !kicked {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	a.Hub.AbortConnections(conns, "ForceLogout", sid)
	ok(w, map[string]any{"ok": true})
}

func (a *App) handleKickAllOtherSessions(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	mySid := currentSid(r)

	var retry int
	if a.ActionRL.IsOverLimit("session-kick-all", me, 3, time.Hour, &retry) {
		writeRateLimit(w, retry, "操作过于频繁，%d 秒后再试")
		return
	}

	a.Store.Lock()
	n := a.Store.EndAllSessionsExcept(me, mySid)
	var conns []string
	if n > 0 {
		for cid, c := range a.Store.Connections {
			if c.UserId == me && c.Sid != mySid {
				conns = append(conns, cid)
			}
		}
	}
	a.Store.Unlock()

	if n > 0 {
		a.Hub.AbortConnections(conns, "ForceLogout", "*")
	}
	ok(w, map[string]any{"ok": true, "kicked": n})
}

func (a *App) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req updateProfileRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}

	identityTouch := req.Nickname != nil || req.Signature != nil || req.Region != nil ||
		req.Gender != nil || req.Avatar != nil

	var retry int
	if a.ActionRL.PeekOverLimit("profile-write", me, 30, 10*time.Minute, &retry) {
		writeRateLimit(w, retry, "资料修改过于频繁，%d 秒后再试")
		return
	}
	if identityTouch {
		if a.ActionRL.PeekOverLimit("profile-identity", me, 5, 10*time.Minute, &retry) {
			writeRateLimit(w, retry, "资料修改过于频繁，%d 秒后再试")
			return
		}
		// 人机验证（强制、不可关闭）：服务端无条件校验一次性滑块
		passToken := ""
		if req.PassToken != nil {
			passToken = *req.PassToken
		}
		if len(passToken) > 512 {
			fail(w, http.StatusBadRequest, "请求参数不正确")
			return
		}
		ip := clientIP(r)
		pass := a.Slider.ConsumePass(passToken, ip)
		if pass != SliderPassOK {
			result := "profile-slider-missing"
			errMsg := "修改资料前请先完成安全验证"
			if pass == SliderPassNotReady {
				result = "profile-slider-not-ready"
				errMsg = "安全检测尚未完成，请稍候重试"
			}
			a.Log.Write("auth", map[string]any{
				"ts": Now(), "result": result, "user": me, "ip": ip,
			})
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": errMsg, "needCaptcha": true,
			})
			return
		}
	}

	a.Store.Lock()
	u := a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}

	if req.Nickname != nil && len([]rune(*req.Nickname)) > MaxNickname {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "昵称过长")
		return
	}
	if req.Signature != nil && len([]rune(*req.Signature)) > MaxSignature {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "个性签名过长")
		return
	}
	if req.Region != nil && len([]rune(*req.Region)) > MaxRegion {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "地区过长")
		return
	}
	if req.Gender != nil && *req.Gender != "male" && *req.Gender != "female" && *req.Gender != "unknown" {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "性别取值不合法")
		return
	}
	avatar := ""
	if req.Avatar != nil {
		avatar = strings.TrimSpace(*req.Avatar)
	}
	if !IsAvatarUrl(avatar) {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "头像需通过上传设置（图片文件），不再支持外部链接")
		return
	}
	if req.Privacy != nil && len(req.Privacy) > 50 {
		a.Store.Unlock()
		fail(w, http.StatusBadRequest, "隐私项过多")
		return
	}

	if avatar != "" {
		if !IsFileId(avatar) {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "头像无效，请重新上传")
			return
		}
		av, found := a.Store.Files[avatar]
		if !found || av.Kind != "avatar" || av.UploaderId != me || !a.Store.CanReadFile(av.Id, av.UploaderId, me) {
			a.Store.Unlock()
			fail(w, http.StatusBadRequest, "头像文件不可用，请重新上传")
			return
		}
	}

	if req.Nickname != nil {
		if c, ok := Clean(*req.Nickname, MaxNickname); ok {
			u.Nickname = c
		}
	}
	if req.Signature != nil {
		if c, ok := Clean(*req.Signature, MaxSignature); ok {
			u.Signature = c
		} else {
			u.Signature = ""
		}
	}
	if req.Region != nil {
		if c, ok := Clean(*req.Region, MaxRegion); ok {
			u.Region = c
		} else {
			u.Region = ""
		}
	}
	if req.Gender != nil {
		u.Gender = *req.Gender
	}
	if req.Avatar != nil {
		u.Avatar = avatar
	}
	oldShowOnline := privacyOn(u, "showOnline")
	if req.Privacy != nil {
		if u.Privacy == nil {
			u.Privacy = map[string]bool{}
		}
		for k, v := range req.Privacy {
			if knownPrivacyKeys[k] {
				u.Privacy[k] = v
			}
		}
	}
	newShowOnline := privacyOn(u, "showOnline")
	prof := selfProfile(u)
	a.Store.MarkDirty()
	a.Store.Unlock()

	if oldShowOnline != newShowOnline && a.Hub != nil {
		a.Hub.BroadcastPresence(me)
	}
	a.ActionRL.Hit("profile-write", me, 10*time.Minute)
	if identityTouch {
		a.ActionRL.Hit("profile-identity", me, 10*time.Minute)
	}
	ok(w, prof)
}

func (a *App) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req changePasswordRequest
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}

	if pwErr := ValidatePassword(req.NewPassword); pwErr != "" {
		fail(w, http.StatusBadRequest, "新密码长度需 8-32 位")
		return
	}
	if len(req.OldPassword) > 128 {
		fail(w, http.StatusBadRequest, "旧密码不正确")
		return
	}

	ip := clientIP(r)
	if blocked := a.Guard.Check(ip, "", a.Sec); blocked != "" {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": blocked})
		return
	}

	captchaId := ""
	captcha := ""
	if req.CaptchaId != nil {
		captchaId = *req.CaptchaId
	}
	if req.Captcha != nil {
		captcha = *req.Captcha
	}
	if len(captchaId) > 64 || len(captcha) > 16 {
		fail(w, http.StatusBadRequest, "图形验证码错误或已过期，请刷新重试")
		return
	}
	if !a.Captcha.Verify(captchaId, captcha, ip) {
		a.Guard.RecordFailure(ip, "", a.Sec)
		a.Log.Write("auth", map[string]any{
			"ts": Now(), "result": "captcha-fail", "action": "change-password", "user": me, "ip": ip,
		})
		fail(w, http.StatusBadRequest, "图形验证码错误或已过期，请刷新重试")
		return
	}

	passToken := ""
	if req.PassToken != nil {
		passToken = *req.PassToken
	}
	if len(passToken) > 512 {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}
	pass := a.Slider.ConsumePass(passToken, ip)
	if pass != SliderPassOK {
		a.Guard.RecordFailure(ip, "", a.Sec)
		result := "slider-missing"
		errMsg := "请先完成滑块验证"
		if pass == SliderPassNotReady {
			result = "slider-not-ready"
			errMsg = "操作太快，请稍候再试"
		}
		a.Log.Write("auth", map[string]any{
			"ts": Now(), "result": result, "action": "change-password", "user": me, "ip": ip,
		})
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": errMsg, "needSlider": true,
		})
		return
	}

	a.Store.Lock()
	u := a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	storedHash := u.Password
	a.Store.Unlock()

	oldPasswordOk := VerifyPassword(req.OldPassword, storedHash)
	if !oldPasswordOk {
		a.Guard.RecordFailure(ip, "", a.Sec)
		a.Log.Write("auth", map[string]any{
			"ts": Now(), "result": "old-password-wrong", "action": "change-password", "user": me, "ip": ip,
		})
		fail(w, http.StatusBadRequest, "原密码不正确")
		return
	}
	newHash := HashPassword(req.NewPassword)

	a.Store.Lock()
	u = a.Store.Users[me]
	if u == nil {
		a.Store.Unlock()
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if u.Password != storedHash {
		a.Store.Unlock()
		fail(w, http.StatusConflict, "密码状态已变化，请重新登录后再试")
		return
	}
	var conns []string
	u.Password = newHash
	// 截断到整秒：令牌里的 pwd 时间戳是秒级精度，亚秒部分会误杀同一秒签发的新令牌。
	truncated := Now().Truncate(time.Second)
	u.PasswordChangedAt = Time{Time: truncated}
	a.Store.EndAllSessions(me)
	for k, rt := range a.Store.RefreshTokens {
		if rt.UserId == me {
			delete(a.Store.RefreshTokens, k)
		}
	}
	for cid, c := range a.Store.Connections {
		if c.UserId == me && c.Abort != nil {
			conns = append(conns, cid)
		}
	}
	a.Store.MarkDirty()
	a.Store.Unlock()

	// 先推送 ForceLogout 再断开全部旧连接（避免直接 c.Abort() 只断线、前端收不到被踢事件）。
	if len(conns) > 0 {
		a.Hub.AbortConnections(conns, "ForceLogout", "*")
	}
	a.Store.SaveNow()
	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "password-changed", "user": me})
	ok(w, map[string]any{"ok": true})
}
