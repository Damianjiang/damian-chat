package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var allowedImageExt = []string{".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".heic", ".heif"}
var allowedAudioExt = []string{".mp3", ".m4a", ".ogg", ".wav", ".amr", ".webm"}
var blockedUploadExt = []string{
	".svg", ".svgz", ".html", ".htm", ".xhtml", ".shtml", ".mhtml",
	".php", ".phtml", ".php3", ".php4", ".php5", ".php7", ".phar",
	".jsp", ".jspx", ".asp", ".aspx", ".ashx", ".asmx", ".cgi",
	".exe", ".dll", ".so", ".dylib", ".com", ".pif", ".scr", ".msi", ".msp",
	".jar", ".war", ".ear", ".class", ".lnk", ".reg", ".hta",
	".bat", ".cmd", ".ps1", ".psm1", ".vbs", ".vbe", ".wsf",
	".htaccess", ".user.ini", ".web.config",
}

func blockedUploadExtension(ext string) bool {
	return containsExt(blockedUploadExt, strings.ToLower(ext))
}

func containsExt(list []string, ext string) bool {
	for _, e := range list {
		if e == ext {
			return true
		}
	}
	return false
}

func normalizeUploadKind(kind string) (string, bool) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = "image"
	}
	switch kind {
	case "image", "file", "voice", "avatar":
		return kind, true
	default:
		return "", false
	}
}

func contentTypeFor(ext string) string {
	if blockedUploadExtension(ext) {
		return "application/octet-stream"
	}
	switch strings.ToLower(ext) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".gif":
		return "image/gif"
	case ".webp":
		return "image/webp"
	case ".bmp":
		return "image/bmp"
	case ".ico":
		return "image/x-icon"
	case ".heic", ".heif":
		return "image/heic"
	case ".svg":
		return "image/svg+xml"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".ogg":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".amr":
		return "audio/amr"
	case ".webm":
		return "audio/webm"
	case ".mp4":
		return "video/mp4"
	case ".mov":
		return "video/quicktime"
	case ".pdf":
		return "application/pdf"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".csv":
		return "text/csv; charset=utf-8"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".json":
		return "application/json"
	case ".xml":
		return "application/xml"
	case ".zip":
		return "application/zip"
	case ".doc":
		return "application/msword"
	case ".docx":
		return "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	case ".xls":
		return "application/vnd.ms-excel"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".ppt":
		return "application/vnd.ms-powerpoint"
	case ".pptx":
		return "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	}
	return "application/octet-stream"
}

func fileContentInlinePreviewable(ext string) bool {
	switch strings.ToLower(ext) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".ico", ".heic", ".heif",
		".mp3", ".m4a", ".ogg", ".wav", ".amr", ".webm", ".pdf", ".txt":
		return true
	}
	return false
}

var filePngSig = []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}
var fileJpgSig = []byte{0xFF, 0xD8, 0xFF}
var fileGifSig = []byte{0x47, 0x49, 0x46, 0x38}
var fileWebpRiff = []byte{0x52, 0x49, 0x46, 0x46}
var fileWebpBrand = []byte{0x57, 0x45, 0x42, 0x50}
var fileBmpSig = []byte{0x42, 0x4D}
var fileFtypBrand = []byte{0x66, 0x74, 0x79, 0x70}
var fileHeicBrands = []string{"heic", "heix", "heif", "mif1", "msf1", "hevc"}

func imageMagicMatch(data []byte, ext string) bool {
	if len(data) < 2 {
		return false
	}
	switch strings.ToLower(ext) {
	case ".png":
		return len(data) >= 8 && bytes.Equal(data[:8], filePngSig)
	case ".jpg", ".jpeg":
		return len(data) >= 3 && bytes.Equal(data[:3], fileJpgSig)
	case ".gif":
		return len(data) >= 4 && bytes.Equal(data[:4], fileGifSig)
	case ".webp":
		return len(data) >= 12 && bytes.Equal(data[:4], fileWebpRiff) && bytes.Equal(data[8:12], fileWebpBrand)
	case ".bmp":
		return bytes.Equal(data[:2], fileBmpSig)
	case ".heic", ".heif":
		if len(data) < 12 || !bytes.Equal(data[4:8], fileFtypBrand) {
			return false
		}
		brand := string(data[8:12])
		for _, b := range fileHeicBrands {
			if strings.EqualFold(b, brand) {
				return true
			}
		}
		return false
	}
	return false
}

// 票据密钥持久化到 data 目录（0600）：服务重启后已签发但未过期的下载链接仍然可用，
// 避免升级/重启导致聊天里的图片和文件链接集体失效；票据本身仍受 5 分钟 TTL 与会话校验约束。
var ticketSecret = func() []byte {
	fp := filepath.Join(dataDir(), "ticket.secret")
	if b, err := os.ReadFile(fp); err == nil {
		if s := strings.TrimSpace(string(b)); len(s) >= 32 {
			return []byte(s)
		}
	}
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secret := hex.EncodeToString(b)
	_ = os.MkdirAll(filepath.Dir(fp), 0o700)
	if err := writeFileAtomic(fp, []byte(secret)); err == nil {
		restrictToOwner(fp)
	}
	return []byte(secret)
}()

const ticketTtl = 5 * time.Minute

var uidHashMemo = map[string]string{}
var uidHashReverse = map[string]string{}
var memoMu sync.Mutex

func ticketMac(fileId, exp, uidHash, ipDigest, sid string) string {
	h := hmac.New(sha256.New, ticketSecret)
	_, _ = h.Write([]byte(fileId + "|" + exp + "|" + uidHash + "|" + ipDigest + "|" + sid))
	return hex.EncodeToString(h.Sum(nil))
}

func ticketIPDigest(ip string) string {
	h := hmac.New(sha256.New, ticketSecret)
	_, _ = h.Write([]byte("ip|" + ip))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func ipHash(userId string) string {
	memoMu.Lock()
	defer memoMu.Unlock()
	if v, ok := uidHashMemo[userId]; ok {
		return v
	}
	h := hmac.New(sha256.New, ticketSecret)
	_, _ = h.Write([]byte(userId))
	v := hex.EncodeToString(h.Sum(nil))[:16]
	uidHashMemo[userId] = v
	if uidHashReverse == nil {
		uidHashReverse = map[string]string{}
	}
	uidHashReverse[v] = userId
	return v
}

// sidTag 把登录会话 ID 映射为不可逆短标签：票据 URL 里不出现原始 sid，避免通过访问日志/Referer 泄露会话标识。
func sidTag(sid string) string {
	if sid == "" {
		return ""
	}
	h := hmac.New(sha256.New, ticketSecret)
	_, _ = h.Write([]byte("sid|" + sid))
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func isTicketSidTag(s string) bool {
	if len(s) != 16 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// signTicket 签发的下载票据同时绑定用户、IP 与登录会话（以 sidTag 形式）：
// 设备被踢下线或账号被封禁后，已签发的票据立即失效，而不是还能用满 5 分钟。
func (a *App) signTicket(fileId, me, sid, ip string) string {
	exp := Now().Add(ticketTtl).Unix()
	uh := ipHash(me)
	expStr := strconv.FormatInt(exp, 10)
	tag := sidTag(sid)
	return expStr + "." + uh + "." + tag + "." + ticketMac(fileId, expStr, uh, ticketIPDigest(ip), tag)
}

func (a *App) verifyTicket(fileId, ticket, ip string) string {
	parts := strings.SplitN(ticket, ".", 4)
	if len(parts) != 4 {
		return ""
	}
	exp, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return ""
	}
	if exp < time.Now().UTC().Unix() {
		return ""
	}
	if parts[1] == "" || !isTicketSidTag(parts[2]) {
		return ""
	}
	tag := parts[2]
	expected := ticketMac(fileId, parts[0], parts[1], ticketIPDigest(ip), tag)
	if !fixedEquals(parts[3], expected) {
		return ""
	}
	a.Store.Lock()
	defer a.Store.Unlock()
	uid := a.recoverUserId(parts[1])
	if uid == "" {
		return ""
	}
	u, ok := a.Store.Users[uid]
	if !ok || u.Banned {
		return ""
	}
	// 会话仍须处于活跃状态（与 SessionActive 同义，但票据里只保存 sid 的 HMAC 标签）。
	for _, sess := range a.Store.LoginSessions[uid] {
		if sess != nil && sess.Id != "" && sidTag(sess.Id) == tag {
			return uid
		}
	}
	return ""
}

func (a *App) recoverUserId(uidHash string) string {
	memoMu.Lock()
	uid, ok := uidHashReverse[uidHash]
	memoMu.Unlock()
	if ok {
		return uid
	}
	for uid := range a.Store.Users {
		if ipHash(uid) == uidHash {
			return uid
		}
	}
	return ""
}

func registerFileRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("POST /api/files/upload", a.handleFileUpload)
	mux.HandleFunc("GET /api/files/{id}/ticket", a.handleFileTicket)
	mux.HandleFunc("GET /api/files/{id}", a.handleFileDownload)
}

func (a *App) canReadFile(meta *FileMeta, me string) bool {
	if meta.UploaderId == me {
		return true
	}
	a.Store.Lock()
	defer a.Store.Unlock()
	return a.Store.CanReadFile(meta.Id, meta.UploaderId, me)
}

func isImageMeta(m *FileMeta) bool {
	ct := strings.ToLower(strings.TrimSpace(m.ContentType))
	if strings.HasPrefix(ct, "image/") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(m.FileName))
	return containsExt(allowedImageExt, ext)
}

type uploadForm struct {
	name  string
	kind  string
	scope string
	body  io.Reader
}

func readUploadForm(r *http.Request) (*uploadForm, error) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || params["boundary"] == "" {
		return nil, errors.New("invalid multipart")
	}
	mr := multipart.NewReader(r.Body, params["boundary"])
	out := &uploadForm{
		kind:  r.URL.Query().Get("kind"),
		scope: r.URL.Query().Get("scope"),
	}
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			return nil, errors.New("missing file")
		}
		if err != nil {
			return nil, err
		}
		field := p.FormName()
		switch field {
		case "kind", "scope":
			b, e := io.ReadAll(io.LimitReader(p, 4096))
			if e != nil {
				return nil, e
			}
			if field == "kind" && out.kind == "" {
				out.kind = string(b)
			}
			if field == "scope" && out.scope == "" {
				out.scope = string(b)
			}
		case "file":
			out.name = p.FileName()
			out.body = p
			return out, nil
		default:
			_, _ = io.Copy(io.Discard, io.LimitReader(p, 4096))
		}
	}
}

func (a *App) handleFileUpload(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}

	var retry int
	if a.ActionRL.IsOverLimit("upload", me, 40, time.Minute, &retry) {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      "上传过于频繁，" + strconv.Itoa(retry) + " 秒后再试",
			"retryAfter": retry,
		})
		return
	}
	if r.ContentLength > 0 && r.ContentLength > a.Files.Config.MaxFileBytes+2<<20 {
		fail(w, http.StatusRequestEntityTooLarge, "文件超过大小限制")
		return
	}

	form, ferr := readUploadForm(r)
	if ferr != nil {
		var mb *http.MaxBytesError
		if errors.As(ferr, &mb) {
			fail(w, http.StatusRequestEntityTooLarge, "文件超过大小限制")
		} else {
			fail(w, http.StatusBadRequest, "文件为空")
		}
		return
	}
	safeName, nameOK := CleanFileName(form.name, 120)
	if !nameOK {
		fail(w, http.StatusBadRequest, "文件名不合法")
		return
	}
	ext := strings.ToLower(filepath.Ext(safeName))
	if blockedUploadExtension(ext) {
		a.Log.Write("auth", map[string]any{
			"ts": Now(), "result": "upload-ext-reject", "user": me, "ext": ext, "ip": clientIP(r),
		})
		fail(w, http.StatusBadRequest, "不允许上传该类型文件")
		return
	}
	kind, kindOK := normalizeUploadKind(form.kind)
	if !kindOK {
		fail(w, http.StatusBadRequest, "上传类型不合法")
		return
	}
	if kind == "voice" && !a.Sec.Features().EnableVoice {
		fail(w, http.StatusForbidden, "管理员已关闭语音消息")
		return
	}
	if form.scope != "" && normalizeFileScope(form.scope) == fileScopeMoment && !a.Sec.Features().EnableMoments {
		fail(w, http.StatusForbidden, "管理员已关闭朋友圈功能")
		return
	}

	if (kind == "avatar" || kind == "image") && !containsExt(allowedImageExt, ext) {
		if kind == "avatar" {
			fail(w, http.StatusBadRequest, "头像需为图片文件（PNG/JPG/GIF/WEBP/BMP/HEIC）")
		} else {
			fail(w, http.StatusBadRequest, "图片需为图片文件（PNG/JPG/GIF/WEBP/BMP/HEIC）")
		}
		return
	}
	if kind == "voice" && !containsExt(allowedAudioExt, ext) {
		fail(w, http.StatusBadRequest, "语音需为音频文件（MP3/M4A/OGG/WAV/AMR/WEBM）")
		return
	}

	cfg := a.Files.Config
	cap := capForKind(cfg, kind)
	var head []byte
	if kind == "avatar" || kind == "image" {
		head = make([]byte, 32)
		n, _ := io.ReadFull(form.body, head)
		head = head[:n]
		if !imageMagicMatch(head, ext) {
			result := "image-magic-reject"
			errMsg := "图片不是真实的图片文件（已拒绝伪装/夹带文件）"
			if kind == "avatar" {
				result = "avatar-magic-reject"
				errMsg = "头像不是真实的图片文件（已拒绝伪装/夹带文件）"
			}
			a.Log.Write("auth", map[string]any{
				"ts":     Now(),
				"result": result,
				"user":   me,
				"ext":    ext,
				"ip":     clientIP(r),
			})
			fail(w, http.StatusBadRequest, errMsg)
			return
		}
	}

	var source io.Reader = form.body
	if len(head) > 0 {
		source = io.MultiReader(bytes.NewReader(head), form.body)
	}
	if cfg.MaxUploadBytesPerSecond > 0 {
		source = &rateReader{base: source, bucket: transferBucketFor("ul", me, cfg.MaxUploadBytesPerSecond)}
	}

	scope := normalizeFileScope(form.scope)
	id, savedSize, dedup, saveErr := a.Files.SaveAsync(source, cap, ext, me, safeName, kind, scope)
	if saveErr != nil {
		if qe := asQuotaError(saveErr); qe != nil {
			fail(w, http.StatusRequestEntityTooLarge, qe.msg)
			return
		}
		var mb *http.MaxBytesError
		if errors.As(saveErr, &mb) {
			fail(w, http.StatusRequestEntityTooLarge, "文件超过大小限制")
		} else if errors.Is(saveErr, errEmptyFile) {
			fail(w, http.StatusBadRequest, "文件为空")
		} else {
			fail(w, http.StatusInternalServerError, "文件保存失败，请稍后重试")
		}
		return
	}

	displayName := a.Sw.Filter(safeName)
	if displayName == "" {
		displayName = safeName
	}

	a.Store.Lock()
	if m2, ok := a.Store.Files[id]; ok && m2.UploaderId == me {
		m2.FileName = displayName
		if dedup {
			m2.Kind = kind
		}
		a.Store.Unlock()
	} else if dedup {
		if orig, ok := a.Store.Files[id]; ok {
			mine := &FileMeta{
				Id:          newID(),
				FileName:    displayName,
				Size:        orig.Size,
				ContentType: orig.ContentType,
				Path:        orig.Path,
				Hash:        orig.Hash,
				UploaderId:  me,
				Kind:        kind,
				CreatedAt:   Now(),
				Scope:       normalizeFileScope(scope),
			}
			a.Store.Files[mine.Id] = mine
			a.Store.Unlock()
			a.Files.TrackEntry(mine)
			id = mine.Id
		} else {
			a.Store.Unlock()
		}
	} else {
		a.Store.Unlock()
	}
	a.Files.PersistFiles()

	note := ""
	if dedup {
		note = "已存在相同文件，复用原文件（未重复占用空间）"
	}
	ok(w, map[string]any{
		"id":           id,
		"url":          "/api/files/" + id + "?t=" + a.signTicket(id, me, currentSid(r), clientIP(r)),
		"kind":         kind,
		"ext":          ext,
		"size":         savedSize,
		"deduplicated": dedup,
		"note":         note,
	})
}

func asQuotaError(err error) *StorageQuotaExceededError {
	if qe, ok := err.(*StorageQuotaExceededError); ok {
		return qe
	}
	return nil
}

func (a *App) handleFileTicket(w http.ResponseWriter, r *http.Request) {
	// 票据只能签发给已登录且会话有效的用户；不依赖上层路由的 protected 判定。
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	id := r.PathValue("id")
	var meta *FileMeta
	a.Store.Lock()
	meta = a.Store.Files[id]
	a.Store.Unlock()
	if meta == nil || !fileExists(meta.Path) {
		http.NotFound(w, r)
		return
	}
	if !a.canReadFile(meta, me) {
		http.NotFound(w, r)
		return
	}
	ok(w, map[string]any{"url": "/api/files/" + id + "?t=" + a.signTicket(id, me, currentSid(r), clientIP(r))})
}

func (a *App) handleFileDownload(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var meta *FileMeta
	a.Store.Lock()
	meta = a.Store.Files[id]
	a.Store.Unlock()
	if meta == nil || !fileExists(meta.Path) {
		http.NotFound(w, r)
		return
	}

	var me string
	if currentClaims(r) != nil {
		me = currentUserID(r)
	} else {
		t := r.URL.Query().Get("t")
		me = a.verifyTicket(id, t, clientIP(r))
		if me == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
	}

	if !a.canReadFile(meta, me) {
		// 引用豁免：仅图片；被设为头像 / 被可见朋友圈引用 → 登录用户可读。
		if !isImageMeta(meta) || !a.fileExemptReadable(meta.Id, me) {
			http.NotFound(w, r)
			return
		}
	}

	var dlRetry int
	if a.ActionRL != nil && (a.ActionRL.IsOverLimit("file-download", me, 300, time.Minute, &dlRetry) ||
		a.ActionRL.IsOverLimit("file-download-ip", clientIP(r), 900, time.Minute, &dlRetry)) {
		if dlRetry < 1 {
			dlRetry = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(dlRetry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"error": "下载过于频繁，请稍后再试"})
		return
	}

	a.streamFile(w, r, meta, me)
}

// 豁免引用索引（带 5 秒缓存，避免每次图片请求全表扫描）

var fileExemptCache struct {
	mu         sync.Mutex
	at         time.Time
	avatarSet  map[string]bool
	momentRefs map[string][]string
}

func (a *App) fileExemptReadable(fileId, me string) bool {
	now := time.Now()
	fileExemptCache.mu.Lock()
	stale := fileExemptCache.avatarSet == nil || now.Sub(fileExemptCache.at) > 5*time.Second
	fileExemptCache.mu.Unlock()
	if stale {
		a.rebuildFileExemptCache()
	}
	fileExemptCache.mu.Lock()
	isAvatar := fileExemptCache.avatarSet[fileId]
	var mids []string
	if !isAvatar {
		if list := fileExemptCache.momentRefs[fileId]; len(list) > 0 {
			mids = append([]string(nil), list...)
		}
	}
	fileExemptCache.mu.Unlock()
	if isAvatar {
		return true
	}
	if len(mids) == 0 {
		return false
	}
	a.Store.Lock()
	defer a.Store.Unlock()
	for _, mid := range mids {
		if m := a.findMomentLocked(mid); m != nil && favMomentVisibleLocked(a.Store, m, me) {
			return true
		}
	}
	return false
}

func (a *App) rebuildFileExemptCache() {
	avatars := map[string]bool{}
	momentRefs := map[string][]string{}
	a.Store.Lock()
	for _, u := range a.Store.Users {
		if u != nil && u.Avatar != "" {
			avatars[u.Avatar] = true
		}
	}
	for _, g := range a.Store.Groups {
		if g != nil && g.Avatar != "" {
			avatars[g.Avatar] = true
		}
	}
	for _, mo := range a.Store.Moments {
		if mo == nil {
			continue
		}
		for _, img := range mo.Images {
			if img != "" {
				momentRefs[img] = append(momentRefs[img], mo.Id)
			}
		}
	}
	a.Store.Unlock()
	fileExemptCache.mu.Lock()
	fileExemptCache.avatarSet = avatars
	fileExemptCache.momentRefs = momentRefs
	fileExemptCache.at = time.Now()
	fileExemptCache.mu.Unlock()
}

func (a *App) streamFile(w http.ResponseWriter, r *http.Request, meta *FileMeta, me string) {
	ext := strings.ToLower(filepath.Ext(meta.Path))
	inline := fileContentInlinePreviewable(ext)
	limit := a.Files.Config.MaxDownloadBytesPerSecond

	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'")
	// 受保护文件禁止浏览器/代理落盘缓存：撤回、移出会话、删消息后立即失去访问能力。
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Pragma", "no-cache")
	if meta.ContentType != "" {
		w.Header().Set("Content-Type", meta.ContentType)
	}

	if !inline {
		name := meta.FileName
		if name == "" {
			name = filepath.Base(meta.Path)
		}
		disp := `attachment; filename="` + strings.ReplaceAll(name, `"`, ``) + `"`
		disp += "; filename*=UTF-8''" + url.PathEscape(name)
		w.Header().Set("Content-Disposition", disp)
	}

	f, err := os.Open(meta.Path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}

	var rs io.ReadSeeker = f
	if limit > 0 {
		bucket := transferBucketFor("dl", me, limit)
		rs = &rateReadSeeker{rateReader: &rateReader{base: f, bucket: bucket}, seeker: f}
	}
	http.ServeContent(w, r, meta.FileName, st.ModTime(), rs)
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}
