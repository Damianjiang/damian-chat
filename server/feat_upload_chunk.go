package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type chunkSession struct {
	UploadId    string `json:"uploadId"`
	UserId      string `json:"userId"`
	FileName    string `json:"fileName"`
	Ext         string `json:"ext"`
	Kind        string `json:"kind"`
	Scope       string `json:"scope"`
	Size        int64  `json:"size"`
	ChunkSize   int64  `json:"chunkSize"`
	TotalChunks int    `json:"totalChunks"`
	CreatedAt   Time   `json:"createdAt"`
}

type chunkInitReq struct {
	FileName  string `json:"fileName"`
	Size      int64  `json:"size"`
	Kind      string `json:"kind"`
	Scope     string `json:"scope"`
	ChunkSize int64  `json:"chunkSize"`
}

type chunkCompleteReq struct {
	UploadId string `json:"uploadId"`
}

type chunkLock struct {
	mu    sync.RWMutex
	parts map[int]*sync.Mutex
	refs  int
}

var chunkMuMap = map[string]*chunkLock{}
var chunkMuMapMu sync.Mutex

func lockChunkMutex(uploadId string, index int) func() {
	chunkMuMapMu.Lock()
	m, ok := chunkMuMap[uploadId]
	if !ok {
		m = &chunkLock{parts: map[int]*sync.Mutex{}}
		chunkMuMap[uploadId] = m
	}
	m.refs++
	var partMu *sync.Mutex
	if index >= 0 {
		partMu = m.parts[index]
		if partMu == nil {
			partMu = &sync.Mutex{}
			m.parts[index] = partMu
		}
	}
	chunkMuMapMu.Unlock()

	if index >= 0 {
		m.mu.RLock()
		partMu.Lock()
	} else {
		m.mu.Lock()
	}
	return func() {
		if index >= 0 {
			partMu.Unlock()
			m.mu.RUnlock()
		} else {
			m.mu.Unlock()
		}
		chunkMuMapMu.Lock()
		m.refs--
		if m.refs <= 0 && chunkMuMap[uploadId] == m {
			delete(chunkMuMap, uploadId)
		}
		chunkMuMapMu.Unlock()
	}
}

func chunkTmpDir() string                 { return filepath.Join(dataDir(), "uploads-tmp") }
func chunkDirPath(uploadId string) string { return filepath.Join(chunkTmpDir(), uploadId) }
func chunkPartName(index int) string      { return fmt.Sprintf("c-%08d.part", index) }
func chunkTmpName(index int) string       { return fmt.Sprintf("c-%08d.tmp", index) }

func loadChunkSession(dir string) (*chunkSession, error) {
	data, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil, err
	}
	var s chunkSession
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

func (a *App) chunkAuth(w http.ResponseWriter, uploadId, me string) (*chunkSession, string) {
	// uploadId 来自 query/路径，必须严格符合 32 位 hex，彻底杜绝路径穿越（如 ../）。
	if !IsFileId(uploadId) {
		fail(w, http.StatusNotFound, "上传会话不存在或已过期")
		return nil, ""
	}
	dir := chunkDirPath(uploadId)
	s, err := loadChunkSession(dir)
	if err != nil || s.UserId != me {
		fail(w, http.StatusNotFound, "上传会话不存在或已过期")
		return nil, ""
	}
	return s, dir
}

func listChunkUploaded(dir string, total int) []int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []int{}
	}
	seen := map[int]bool{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		n := e.Name()
		if !strings.HasSuffix(n, ".part") {
			continue
		}
		idxStr := strings.TrimSuffix(strings.TrimPrefix(n, "c-"), ".part")
		idx, err := strconv.Atoi(idxStr)
		if err != nil {
			continue
		}
		if idx >= 0 && idx < total {
			seen[idx] = true
		}
	}
	out := make([]int, 0, len(seen))
	for i := 0; i < total; i++ {
		if seen[i] {
			out = append(out, i)
		}
	}
	return out
}

// sweepExpiredChunkSessions 清理超过 24 小时的未完成会话目录（容错忽略错误；最多每 5 分钟扫一次，避免每次 init 全目录扫描）。
var chunkSweepMu sync.Mutex
var chunkLastSweep time.Time

const (
	chunkTmpPerUserMaxBytes = 4 << 30
	chunkTmpGlobalMaxBytes  = 20 << 30
)

func sweepExpiredChunkSessions() {
	// 整段清扫放在同一把锁内，避免后台维护线程与上传 init 并发时重复扫描/重复删除。
	chunkSweepMu.Lock()
	defer chunkSweepMu.Unlock()
	if !chunkLastSweep.IsZero() && time.Since(chunkLastSweep) < 5*time.Minute {
		return
	}
	chunkLastSweep = time.Now()
	tmpDir := chunkTmpDir()
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return
	}
	cutoff := Now().Add(-24 * time.Hour)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		// 只处理本项目生成的 32 位 hex 会话目录，避免误删其它数据。
		if !IsFileId(e.Name()) {
			continue
		}
		dir := filepath.Join(tmpDir, e.Name())
		s, err := loadChunkSession(dir)
		if err == nil {
			// 未完成会话按 meta 创建时间判定；已完成的会话目录在合并成功后立即删除。
			if s.CreatedAt.Time.Before(cutoff) {
				_ = os.RemoveAll(dir)
			}
			continue
		}
		// meta.json 缺失/损坏的孤儿目录（如初始化写到一半崩溃）：按目录修改时间兜底清理。
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = os.RemoveAll(dir)
		}
	}
}

func chunkTmpUsage(me string) (globalBytes, userBytes int64) {
	tmpDir := chunkTmpDir()
	entries, err := os.ReadDir(tmpDir)
	if err != nil {
		return 0, 0
	}
	cutoff := Now().Add(-24 * time.Hour)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		s, err := loadChunkSession(filepath.Join(tmpDir, e.Name()))
		if err != nil || s.CreatedAt.Time.Before(cutoff) {
			continue
		}
		globalBytes += s.Size
		if s.UserId == me {
			userBytes += s.Size
		}
	}
	return globalBytes, userBytes
}

func registerChunkUploadRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("POST /api/files/upload/init", a.handleChunkInit)
	mux.HandleFunc("GET /api/files/upload/status", a.handleChunkStatus)
	mux.HandleFunc("PUT /api/files/upload/chunk", a.handleChunkPut)
	mux.HandleFunc("POST /api/files/upload/chunk", a.handleChunkPut)
	mux.HandleFunc("POST /api/files/upload/complete", a.handleChunkComplete)
	mux.HandleFunc("DELETE /api/files/upload/{uploadId}", a.handleChunkDelete)
}

func (a *App) handleChunkInit(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}

	var req chunkInitReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不合法")
		return
	}

	safeName, nameOK := CleanFileName(req.FileName, 120)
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
	kind, kindOK := normalizeUploadKind(req.Kind)
	if !kindOK {
		fail(w, http.StatusBadRequest, "上传类型不合法")
		return
	}
	if kind == "voice" && !a.Sec.Features().EnableVoice {
		fail(w, http.StatusForbidden, "管理员已关闭语音消息")
		return
	}
	if normalizeFileScope(req.Scope) == fileScopeMoment && !a.Sec.Features().EnableMoments {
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
	if req.Size <= 0 {
		fail(w, http.StatusBadRequest, "文件为空")
		return
	}

	cfg := a.Files.Config
	cap := capForKind(cfg, kind)
	if req.Size > cap {
		fail(w, http.StatusBadRequest, "文件超过大小限制（"+strconv.FormatInt(cap/1024/1024, 10)+"MB）")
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

	chunkSize := req.ChunkSize
	if chunkSize <= 0 {
		chunkSize = 5 << 20
	}
	chunkSize = clampInt64(chunkSize, 256<<10, 16<<20)
	totalChunks := int((req.Size + chunkSize - 1) / chunkSize)
	if totalChunks > 10000 {
		fail(w, http.StatusBadRequest, "文件分片数过多")
		return
	}

	sweepExpiredChunkSessions()

	// 临时盘配额：未完成分片会话声明的体积同样计入上限，防止反复 init 占满磁盘（完成上传前不落正式配额）。
	if gb, ub := chunkTmpUsage(me); ub+req.Size > chunkTmpPerUserMaxBytes || gb+req.Size > chunkTmpGlobalMaxBytes {
		fail(w, http.StatusRequestEntityTooLarge, "待完成的上传任务占用空间过多，请稍后再试")
		return
	}

	uploadId := newID()
	dir := chunkDirPath(uploadId)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fail(w, http.StatusInternalServerError, "初始化上传会话失败，请稍后重试")
		return
	}
	meta := chunkSession{
		UploadId:    uploadId,
		UserId:      me,
		FileName:    safeName,
		Ext:         ext,
		Kind:        kind,
		Scope:       normalizeFileScope(req.Scope),
		Size:        req.Size,
		ChunkSize:   chunkSize,
		TotalChunks: totalChunks,
		CreatedAt:   Now(),
	}
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		_ = os.RemoveAll(dir)
		fail(w, http.StatusInternalServerError, "初始化上传会话失败，请稍后重试")
		return
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), data, 0o600); err != nil {
		_ = os.RemoveAll(dir)
		fail(w, http.StatusInternalServerError, "初始化上传会话失败，请稍后重试")
		return
	}

	ok(w, map[string]any{
		"uploadId":    uploadId,
		"chunkSize":   chunkSize,
		"totalChunks": totalChunks,
		"uploaded":    []int{},
		"name":        safeName,
		"size":        req.Size,
	})
}

func (a *App) handleChunkStatus(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	uploadId := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	s, dir := a.chunkAuth(w, uploadId, me)
	if s == nil {
		return
	}
	ok(w, map[string]any{
		"uploadId":    s.UploadId,
		"chunkSize":   s.ChunkSize,
		"totalChunks": s.TotalChunks,
		"size":        s.Size,
		"name":        s.FileName,
		"kind":        s.Kind,
		"scope":       s.Scope,
		"uploaded":    listChunkUploaded(dir, s.TotalChunks),
	})
}

func (a *App) handleChunkPut(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	uploadId := strings.TrimSpace(r.URL.Query().Get("uploadId"))
	s, dir := a.chunkAuth(w, uploadId, me)
	if s == nil {
		return
	}
	// 分片写入按用户限速（每个分片最大 16MB，不限速可被打成带宽/磁盘放大器）。
	var putRetry int
	if a.ActionRL.IsOverLimit("upload-chunk", me, 100, time.Minute, &putRetry) {
		w.Header().Set("Retry-After", strconv.Itoa(putRetry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error":      "分片上传过于频繁，" + strconv.Itoa(putRetry) + " 秒后再试",
			"retryAfter": putRetry,
		})
		return
	}

	indexStr := strings.TrimSpace(r.URL.Query().Get("index"))
	index, err := strconv.Atoi(indexStr)
	if err != nil || index < 0 || index >= s.TotalChunks {
		fail(w, http.StatusBadRequest, "分片序号不合法")
		return
	}

	unlockChunk := lockChunkMutex(uploadId, index)
	defer unlockChunk()

	var expected int64
	if index == s.TotalChunks-1 {
		expected = s.Size - int64(s.TotalChunks-1)*s.ChunkSize
	} else {
		expected = s.ChunkSize
	}

	var body io.Reader = http.MaxBytesReader(w, r.Body, s.ChunkSize+1)
	if a.Files.Config.MaxUploadBytesPerSecond > 0 {
		body = &rateReader{base: body, bucket: transferBucketFor("ul", me, a.Files.Config.MaxUploadBytesPerSecond)}
	}
	tmpPath := filepath.Join(dir, chunkTmpName(index))
	partPath := filepath.Join(dir, chunkPartName(index))

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		fail(w, http.StatusInternalServerError, "分片写入失败，请稍后重试")
		return
	}
	written, copyErr := io.Copy(f, body)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || written != expected {
		_ = os.Remove(tmpPath)
		fail(w, http.StatusBadRequest, "分片大小不正确")
		return
	}

	_ = os.Remove(partPath)
	if err := os.Rename(tmpPath, partPath); err != nil {
		_ = os.Remove(tmpPath)
		fail(w, http.StatusInternalServerError, "分片写入失败，请稍后重试")
		return
	}

	ok(w, map[string]any{
		"uploadId":    uploadId,
		"index":       index,
		"received":    expected,
		"uploaded":    listChunkUploaded(dir, s.TotalChunks),
		"totalChunks": s.TotalChunks,
	})
}

type chunkMergeReader struct {
	dir         string
	total       int
	next        int
	firstOffset int64
	cur         *os.File
}

func (r *chunkMergeReader) Read(p []byte) (int, error) {
	for {
		if r.cur == nil {
			if r.next >= r.total {
				return 0, io.EOF
			}
			f, err := os.Open(filepath.Join(r.dir, chunkPartName(r.next)))
			if err != nil {
				return 0, err
			}
			idx := r.next
			r.next++
			if idx == 0 && r.firstOffset > 0 {
				if _, err := f.Seek(r.firstOffset, io.SeekStart); err != nil {
					_ = f.Close()
					return 0, err
				}
			}
			r.cur = f
		}
		n, err := r.cur.Read(p)
		if err == io.EOF {
			_ = r.cur.Close()
			r.cur = nil
			if n > 0 {
				return n, nil
			}
			continue
		}
		return n, err
	}
}

func (r *chunkMergeReader) Close() error {
	if r.cur == nil {
		return nil
	}
	err := r.cur.Close()
	r.cur = nil
	return err
}

func (a *App) handleChunkComplete(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	var req chunkCompleteReq
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不合法")
		return
	}
	s, dir := a.chunkAuth(w, strings.TrimSpace(req.UploadId), me)
	if s == nil {
		return
	}
	// 与分片写入/取消会话共用同一把会话锁：防止并发合并/边合并边删导致目录竞争。
	unlockChunk := lockChunkMutex(s.UploadId, -1)
	defer unlockChunk()

	missing := []int{}
	var totalSize int64
	for i := 0; i < s.TotalChunks; i++ {
		info, err := os.Stat(filepath.Join(dir, chunkPartName(i)))
		if err != nil {
			missing = append(missing, i)
			continue
		}
		totalSize += info.Size()
	}
	if len(missing) > 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error":   "分片尚未上传完成",
			"missing": missing,
		})
		return
	}
	if totalSize != s.Size {
		fail(w, http.StatusBadRequest, "分片数据不完整")
		return
	}

	var head []byte
	firstOffset := int64(0)
	if s.Kind == "avatar" || s.Kind == "image" {
		f, err := os.Open(filepath.Join(dir, chunkPartName(0)))
		if err != nil {
			fail(w, http.StatusBadRequest, "分片数据不完整")
			return
		}
		head = make([]byte, 32)
		n, _ := io.ReadFull(f, head)
		_ = f.Close()
		head = head[:n]
		if !imageMagicMatch(head, s.Ext) {
			result := "image-magic-reject"
			errMsg := "图片不是真实的图片文件（已拒绝伪装/夹带文件）"
			if s.Kind == "avatar" {
				result = "avatar-magic-reject"
				errMsg = "头像不是真实的图片文件（已拒绝伪装/夹带文件）"
			}
			a.Log.Write("auth", map[string]any{
				"ts":     Now(),
				"result": result,
				"user":   me,
				"ext":    s.Ext,
				"ip":     clientIP(r),
			})
			fail(w, http.StatusBadRequest, errMsg)
			return
		}
		firstOffset = int64(len(head))
	}
	merge := &chunkMergeReader{dir: dir, total: s.TotalChunks, firstOffset: firstOffset}
	defer func() { _ = merge.Close() }()
	var source io.Reader = merge
	if len(head) > 0 {
		source = io.MultiReader(bytes.NewReader(head), merge)
	}

	id, _, dedup, saveErr := a.Files.SaveAsync(source, s.Size, s.Ext, me, s.FileName, s.Kind, s.Scope)
	if saveErr != nil {
		if qe := asQuotaError(saveErr); qe != nil {
			fail(w, http.StatusRequestEntityTooLarge, qe.msg)
			return
		}
		fail(w, http.StatusInternalServerError, "文件保存失败，请稍后重试")
		return
	}

	displayName := a.Sw.Filter(s.FileName)
	if displayName == "" {
		displayName = s.FileName
	}

	a.Store.Lock()
	if m2, ok := a.Store.Files[id]; ok && m2.UploaderId == me {
		m2.FileName = displayName
		if dedup {
			m2.Kind = s.Kind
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
				Kind:        s.Kind,
				CreatedAt:   Now(),
				Scope:       normalizeFileScope(s.Scope),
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

	_ = os.RemoveAll(dir)

	note := ""
	if dedup {
		note = "已存在相同文件，复用原文件（未重复占用空间）"
	}
	ok(w, map[string]any{
		"id":           id,
		"url":          "/api/files/" + id + "?t=" + a.signTicket(id, me, currentSid(r), clientIP(r)),
		"kind":         s.Kind,
		"ext":          s.Ext,
		"size":         s.Size,
		"deduplicated": dedup,
		"note":         note,
	})
}

func (a *App) handleChunkDelete(w http.ResponseWriter, r *http.Request) {
	me := requireUserID(w, r)
	if me == "" {
		return
	}
	uploadId := strings.TrimSpace(r.PathValue("uploadId"))
	if !IsFileId(uploadId) {
		ok(w, map[string]any{"ok": true})
		return
	}
	unlockChunk := lockChunkMutex(uploadId, -1)
	defer unlockChunk()
	dir := chunkDirPath(uploadId)
	if s, err := loadChunkSession(dir); err == nil && s.UserId == me {
		_ = os.RemoveAll(dir)
	}
	ok(w, map[string]any{"ok": true})
}
