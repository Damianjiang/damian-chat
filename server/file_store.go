package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const MinDownloadBytesPerSec int64 = 1 << 20

const (
	fileScopeChat   = "chat"
	fileScopeMoment = "moment"
)

// normalizeFileScope 只接受 moment，其余一律归为 chat（老数据 Scope 为空即 chat）。
func normalizeFileScope(scope string) string {
	if strings.EqualFold(strings.TrimSpace(scope), fileScopeMoment) {
		return fileScopeMoment
	}
	return fileScopeChat
}

// scopeDir 返回该用途的落盘目录。chat 保持根目录以兼容旧数据，moment 独立子目录。
func (f *FileStore) scopeDir(scope string) string {
	if normalizeFileScope(scope) == fileScopeMoment {
		return filepath.Join(f.dir(), "moments")
	}
	return f.dir()
}

// hashKey 让去重索引按用途隔离，避免朋友圈图片与聊天文件因内容相同而互相复用路径。
func hashKey(scope, hash string) string {
	return normalizeFileScope(scope) + ":" + hash
}

type FileStorageConfig struct {
	MaxFileBytes              int64
	MaxUploadBytesPerSecond   int64
	MaxDownloadBytesPerSecond int64
	MaxAvatarBytes            int64
	KeepDays                  int
	MaxUserBytes              int64
	MaxTotalBytes             int64
}

func defaultFileStorageConfig() FileStorageConfig {
	return FileStorageConfig{
		MaxFileBytes:              1 << 30,
		MaxUploadBytesPerSecond:   10 << 20,
		MaxDownloadBytesPerSecond: 0,
		MaxAvatarBytes:            10 << 20,
		KeepDays:                  7,
		MaxUserBytes:              5 << 30,
		MaxTotalBytes:             100 << 30,
	}
}

func clampInt64(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func normalizeDownloadRate(rate int64) int64 {
	if rate < 0 {
		return 0
	}
	if rate < MinDownloadBytesPerSec {
		return 0
	}
	if rate > 1<<30 {
		return 1 << 30
	}
	return rate
}

func (c *FileStorageConfig) normalize() {
	c.MaxFileBytes = clampInt64(c.MaxFileBytes, 1<<20, 1<<30)
	c.MaxUploadBytesPerSecond = clampInt64(c.MaxUploadBytesPerSecond, 64<<10, 200<<20)
	c.MaxDownloadBytesPerSecond = normalizeDownloadRate(c.MaxDownloadBytesPerSecond)
	c.MaxAvatarBytes = clampInt64(c.MaxAvatarBytes, 1<<20, 100<<20)
	if c.KeepDays < 1 {
		c.KeepDays = 1
	}
	if c.KeepDays > 365 {
		c.KeepDays = 365
	}
}

func filesConfigPath() string       { return configFile("files-config.json") }
func legacyFilesConfigPath() string { return filepath.Join(dataDir(), "files-config.json") }

func loadFileStorageConfig() FileStorageConfig {
	cfg := defaultFileStorageConfig()
	if _, err := os.Stat(filesConfigPath()); os.IsNotExist(err) && fileExists(legacyFilesConfigPath()) {
		_ = os.Rename(legacyFilesConfigPath(), filesConfigPath())
	}
	if raw, err := os.ReadFile(filesConfigPath()); err == nil {
		var c FileStorageConfig
		if json.Unmarshal(raw, &c) == nil {
			c.normalize()
			return c
		}
	}
	return cfg
}

func (c FileStorageConfig) save() {
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return
	}
	_ = writeFileAtomic(filesConfigPath(), data)
}

type StorageQuotaExceededError struct{ msg string }

func (e *StorageQuotaExceededError) Error() string { return e.msg }

type contentStat struct {
	size    int64
	entries int
}

type FileStore struct {
	app *App

	Config FileStorageConfig

	hashIndex    map[string]*FileMeta
	contentStats map[string]*contentStat
	userContent  map[string]map[string]bool
	userBytes    map[string]int64
	totalBytes   int64
}

func NewFileStore(a *App) *FileStore {
	f := &FileStore{
		app:          a,
		Config:       loadFileStorageConfig(),
		hashIndex:    map[string]*FileMeta{},
		contentStats: map[string]*contentStat{},
		userContent:  map[string]map[string]bool{},
		userBytes:    map[string]int64{},
	}
	a.Store.Lock()
	for _, m := range a.Store.Files {
		if m.Hash != "" {
			f.hashIndex[hashKey(m.Scope, m.Hash)] = m
		}
	}
	f.recountQuotaLocked()
	a.Store.FileRemovedHook = f.onFileRemoved
	a.Store.Unlock()
	return f
}

func (f *FileStore) UpdateConfig(maxBytes, bytesPerSecond, downloadBytesPerSecond, maxAvatarBytes *int64, keepDays *int) {
	c := f.Config
	if maxBytes != nil && *maxBytes > 0 {
		c.MaxFileBytes = clampInt64(*maxBytes, 1<<20, 1<<30)
	}
	if bytesPerSecond != nil && *bytesPerSecond > 0 {
		c.MaxUploadBytesPerSecond = clampInt64(*bytesPerSecond, 64<<10, 200<<20)
	}
	if downloadBytesPerSecond != nil {
		c.MaxDownloadBytesPerSecond = normalizeDownloadRate(*downloadBytesPerSecond)
	}
	if maxAvatarBytes != nil && *maxAvatarBytes > 0 {
		c.MaxAvatarBytes = clampInt64(*maxAvatarBytes, 1<<20, 100<<20)
	}
	if keepDays != nil && *keepDays >= 1 {
		d := *keepDays
		if d < 1 {
			d = 1
		}
		if d > 365 {
			d = 365
		}
		c.KeepDays = d
	}
	f.Config = c
	c.save()
	f.app.Log.Write("auth", map[string]any{
		"ts":             Now(),
		"result":         "files-config-updated",
		"maxFileBytes":   c.MaxFileBytes,
		"uploadBps":      c.MaxUploadBytesPerSecond,
		"downloadBps":    c.MaxDownloadBytesPerSecond,
		"maxAvatarBytes": c.MaxAvatarBytes,
		"keepDays":       c.KeepDays,
	})
}

func (f *FileStore) dir() string { return filepath.Join(dataDir(), "files") }

func contentKey(m *FileMeta) string {
	if m.Hash != "" {
		return m.Hash
	}
	return m.Id
}

func (f *FileStore) recountQuotaLocked() {
	f.totalBytes = 0
	f.contentStats = map[string]*contentStat{}
	f.userContent = map[string]map[string]bool{}
	f.userBytes = map[string]int64{}
	for _, m := range f.app.Store.Files {
		key := contentKey(m)
		st, ok := f.contentStats[key]
		if !ok {
			st = &contentStat{}
			f.contentStats[key] = st
			f.totalBytes += m.Size
		}
		st.size = m.Size
		st.entries++
		set := f.userContent[m.UploaderId]
		if set == nil {
			set = map[string]bool{}
			f.userContent[m.UploaderId] = set
		}
		if !set[key] {
			set[key] = true
			f.userBytes[m.UploaderId] += m.Size
		}
	}
}

func (f *FileStore) quotaTrackLocked(uploaderId, key string, size int64) {
	st, ok := f.contentStats[key]
	if !ok {
		st = &contentStat{}
		f.contentStats[key] = st
		f.totalBytes += size
	}
	st.size = size
	st.entries++
	set := f.userContent[uploaderId]
	if set == nil {
		set = map[string]bool{}
		f.userContent[uploaderId] = set
	}
	if !set[key] {
		set[key] = true
		f.userBytes[uploaderId] += size
	}
}

func (f *FileStore) onFileRemoved(m *FileMeta) {
	key := contentKey(m)
	size := int64(0)
	if st, ok := f.contentStats[key]; ok {
		size = st.size
		if st.entries <= 1 {
			delete(f.contentStats, key)
			f.totalBytes -= st.size
			if f.totalBytes < 0 {
				f.totalBytes = 0
			}
		} else {
			st.entries--
		}
	}
	if set, ok := f.userContent[m.UploaderId]; ok && set[key] {
		delete(set, key)
		v := f.userBytes[m.UploaderId] - size
		if v < 0 {
			v = 0
		}
		f.userBytes[m.UploaderId] = v
		if len(set) == 0 {
			delete(f.userContent, m.UploaderId)
		}
		if v == 0 {
			delete(f.userBytes, m.UploaderId)
		}
	}
}

func (f *FileStore) TrackEntry(m *FileMeta) {
	f.app.Store.Lock()
	defer f.app.Store.Unlock()
	f.quotaTrackLocked(m.UploaderId, contentKey(m), m.Size)
}

var errFileTooLarge = &StorageQuotaExceededError{msg: "文件超过大小限制"}
var errEmptyFile = errors.New("empty file")

func (f *FileStore) SaveAsync(source io.Reader, maxBytes int64, ext, uploaderId, originalName, kind, scope string) (string, int64, bool, error) {
	scope = normalizeFileScope(scope)
	dir := f.scopeDir(scope)
	_ = os.MkdirAll(dir, 0o700)
	temp := filepath.Join(dir, newID()+".tmp")

	sha := sha256.New()
	var size int64
	out, err := os.OpenFile(temp, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return "", 0, false, err
	}
	buf := make([]byte, 64<<10)
	for {
		n, rerr := source.Read(buf)
		if n > 0 {
			size += int64(n)
			if maxBytes > 0 && size > maxBytes {
				_ = out.Close()
				tryDelete(temp)
				return "", 0, false, errFileTooLarge
			}
			sha.Write(buf[:n])
			if _, werr := out.Write(buf[:n]); werr != nil {
				_ = out.Close()
				tryDelete(temp)
				return "", 0, false, werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = out.Close()
			tryDelete(temp)
			return "", 0, false, rerr
		}
	}
	_ = out.Close()
	if size == 0 {
		tryDelete(temp)
		return "", 0, false, errEmptyFile
	}
	sum := hex.EncodeToString(sha.Sum(nil))

	f.app.Store.Lock()
	if existing, ok := f.hashIndex[hashKey(scope, sum)]; ok && existing != nil {
		if _, alive := f.app.Store.Files[existing.Id]; alive && fileExists(existing.Path) {
			f.app.Store.Unlock()
			tryDelete(temp)
			return existing.Id, size, true, nil
		}
	}

	id := newID()
	final := filepath.Join(dir, id+ext)

	userUsed := f.userBytes[uploaderId]
	if f.totalBytes+size > f.Config.MaxTotalBytes || userUsed+size > f.Config.MaxUserBytes {
		f.app.Store.Unlock()
		tryDelete(final)
		tryDelete(temp)
		return "", 0, false, &StorageQuotaExceededError{msg: "存储空间已用完（用户配额 " +
			strconv.FormatInt(f.Config.MaxUserBytes/1024/1024/1024, 10) + "GB / 全站 " +
			strconv.FormatInt(f.Config.MaxTotalBytes/1024/1024/1024, 10) + "GB），请清理后重试"}
	}

	meta := &FileMeta{
		Id:          id,
		FileName:    originalName,
		Size:        size,
		ContentType: contentTypeFor(ext),
		Path:        final,
		Hash:        sum,
		UploaderId:  uploaderId,
		Kind:        kind,
		CreatedAt:   Now(),
		Scope:       scope,
	}
	f.app.Store.Files[id] = meta
	f.hashIndex[hashKey(scope, sum)] = meta
	f.quotaTrackLocked(uploaderId, contentKey(meta), meta.Size)
	f.app.Store.Unlock()

	if err := os.Rename(temp, final); err != nil {
		tryDelete(temp)
		return "", 0, false, err
	}
	f.PersistFiles()
	return id, size, false, nil
}

func (f *FileStore) CleanupExpired() int {
	now := Now()
	cutoff := now.AddDate(0, 0, -f.Config.KeepDays)
	// 写入中断残留的 .tmp 只保留 1 小时：既不会误删正在写入的文件，也不会永久堆积。
	tmpCutoff := now.Add(-time.Hour)
	removed := 0

	var toDelete, orphans []string

	f.app.Store.Lock()
	refSet := referencedFileIdSetLocked(f.app.Store)
	// 用路径引用计数代替「每删一个文件就全表扫一遍」，清理复杂度从 O(n²) 降到 O(n)。
	pathRefs := make(map[string]int, len(f.app.Store.Files))
	for _, m := range f.app.Store.Files {
		if m != nil && m.Path != "" {
			pathRefs[m.Path]++
		}
	}
	for _, m := range f.app.Store.Files {
		if m == nil || m.CreatedAt.After(cutoff) || refSet[m.Id] {
			continue
		}
		// 朋友圈图片独立保留：不参与聊天文件的 KeepDays 清理，避免动态配图被按天清掉。
		if normalizeFileScope(m.Scope) == fileScopeMoment {
			continue
		}
		delete(f.app.Store.Files, m.Id)
		if m.Hash != "" {
		if h, ok := f.hashIndex[hashKey(m.Scope, m.Hash)]; ok && h == m {
			delete(f.hashIndex, hashKey(m.Scope, m.Hash))
		}
		}
		f.onFileRemoved(m)
		if m.Path != "" {
			pathRefs[m.Path]--
			if pathRefs[m.Path] <= 0 {
				delete(pathRefs, m.Path)
				toDelete = append(toDelete, m.Path)
			}
		}
		removed++
	}

	if entries, err := os.ReadDir(f.dir()); err == nil {
		for _, e := range entries {
			if e.IsDir() {
				// moments/ 子目录整体跳过：朋友圈图片由独立生命周期管理，不参与聊天文件清理。
				continue
			}
			name := e.Name()
			p := filepath.Join(f.dir(), name)
			if strings.HasSuffix(name, ".tmp") {
				if info, err := e.Info(); err == nil && info.ModTime().Before(tmpCutoff) {
					orphans = append(orphans, p)
				}
				continue
			}
			id := strings.TrimSuffix(name, filepath.Ext(name))
			if len(id) != 32 || pathRefs[p] > 0 {
				continue
			}
			if _, ok := f.app.Store.Files[id]; !ok {
				orphans = append(orphans, p)
			}
		}
	}
	f.app.Store.Unlock()

	for _, p := range toDelete {
		tryDelete(p)
	}
	for _, p := range orphans {
		tryDelete(p)
	}
	f.PersistFiles()
	if removed > 0 || len(orphans) > 0 {
		f.app.Log.Write("auth", map[string]any{
			"ts":       now,
			"result":   "files-cleanup",
			"removed":  removed,
			"orphans":  len(orphans),
			"keepDays": f.Config.KeepDays,
		})
	}
	return removed
}

func (f *FileStore) PersistFiles() {
	f.app.Store.MarkDirty()
}

func tryDelete(path string) {
	if path == "" {
		return
	}
	if fileExists(path) {
		_ = os.Remove(path)
	}
}

func referencedFileIdSetLocked(s *DataStore) map[string]bool {
	set := make(map[string]bool, 256)
	add := func(id string) {
		if id != "" {
			set[id] = true
		}
	}
	for _, m := range s.Messages {
		if m == nil || m.Recalled {
			continue
		}
		if m.ImageId != nil {
			add(*m.ImageId)
		}
		if m.ForwardFileIds != nil && *m.ForwardFileIds != "" {
			for _, fid := range strings.Split(*m.ForwardFileIds, ",") {
				add(fid)
			}
		}
	}
	for _, mo := range s.Moments {
		if mo == nil {
			continue
		}
		for _, img := range mo.Images {
			add(img)
		}
	}
	for _, fav := range s.Favorites {
		if fav != nil && fav.ImageUrl != nil {
			add(*fav.ImageUrl)
		}
	}
	for _, u := range s.Users {
		if u != nil {
			add(u.Avatar)
		}
	}
	for _, g := range s.Groups {
		if g != nil {
			add(g.Avatar)
		}
	}
	return set
}

func fileReferencedLocked(s *DataStore, id string) bool {
	for _, m := range s.Messages {
		if m.Recalled {
			continue
		}
		if m.ImageId != nil && *m.ImageId == id {
			return true
		}
		if m.ForwardFileIds != nil {
			for _, fid := range strings.Split(*m.ForwardFileIds, ",") {
				if fid == id {
					return true
				}
			}
		}
	}
	for _, mo := range s.Moments {
		for _, img := range mo.Images {
			if img == id {
				return true
			}
		}
	}
	for _, fav := range s.Favorites {
		if fav.ImageUrl != nil && *fav.ImageUrl == id {
			return true
		}
	}
	for _, u := range s.Users {
		if u.Avatar == id {
			return true
		}
	}
	for _, g := range s.Groups {
		if g.Avatar == id {
			return true
		}
	}
	return false
}

const (
	feedbackMaxBody   = 2000
	feedbackMaxClient = 65536
	feedbackMaxBytes  = 5 << 20
)

type FeedbackItem struct {
	Id        string
	CreatedAt Time
	User      string
	Nickname  string
	Body      string
	Client    string
}

type feedbackRec struct {
	Ts       string  `json:"ts"`
	Id       string  `json:"id"`
	User     *string `json:"user"`
	Nickname *string `json:"nickname"`
	Body     string  `json:"body"`
	Client   *string `json:"client"`
}

type FeedbackStore struct {
	app  *App
	path string
	mu   sync.Mutex
}

func NewFeedbackStore(a *App) *FeedbackStore {
	return &FeedbackStore{app: a, path: filepath.Join(dataDir(), "feedback.jsonl")}
}

func (fs *FeedbackStore) Add(user, nickname, body, client string) string {
	cleanBody := strings.TrimSpace(StripHtml(body))
	if cleanBody == "" {
		return "反馈内容不能为空"
	}
	if len([]rune(cleanBody)) > feedbackMaxBody {
		return "反馈内容过长"
	}
	clientClean := truncateStr(strings.TrimSpace(StripHtml(client)), feedbackMaxClient)

	id := "fb-" + newID()[:12]
	rec := feedbackRec{
		Ts:       Now().Format("2006-01-02T15:04:05.999999999Z07:00"),
		Id:       id,
		User:     nilStr(user),
		Nickname: nilStr(nickname),
		Body:     cleanBody,
		Client:   nilStr(clientClean),
	}
	line, err := json.Marshal(rec)
	if err != nil {
		return "写入失败，请稍后再试"
	}

	fs.mu.Lock()
	defer fs.mu.Unlock()
	if err := os.MkdirAll(filepath.Dir(fs.path), 0o700); err != nil {
		return "写入失败，请稍后再试"
	}
	fs.rotateIfLarge()
	f, err := os.OpenFile(fs.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return "写入失败，请稍后再试"
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return "写入失败，请稍后再试"
	}
	return ""
}

func (fs *FeedbackStore) List() []*FeedbackItem {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	var items []*FeedbackItem
	for _, p := range fs.feedbackFiles() {
		items = append(items, readFeedbackFile(p)...)
	}
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && items[j].CreatedAt.After(items[j-1].CreatedAt.Time); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
	return items
}

func (fs *FeedbackStore) Delete(id string) string {
	if strings.TrimSpace(id) == "" {
		return "id 不能为空"
	}
	needle := `"id":"` + strings.ReplaceAll(id, `"`, ``) + `"`

	fs.mu.Lock()
	defer fs.mu.Unlock()
	var kept []string
	matched := false
	for _, p := range fs.feedbackFiles() {
		for _, line := range readLines(p) {
			if strings.TrimSpace(line) == "" {
				continue
			}
			if strings.Contains(line, needle) {
				matched = true
				continue
			}
			kept = append(kept, line)
		}
	}
	if !matched {
		return "未找到（可能已被删除或更早归档）"
	}
	if err := os.MkdirAll(filepath.Dir(fs.path), 0o700); err != nil {
		return "删除失败，请稍后再试"
	}
	f, err := os.OpenFile(fs.path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "删除失败，请稍后再试"
	}
	defer f.Close()
	for _, line := range kept {
		if _, err := f.WriteString(line + "\n"); err != nil {
			return "删除失败，请稍后再试"
		}
	}
	for _, p := range []string{fs.path + ".1", fs.path + ".1.gz"} {
		_ = os.Remove(p)
	}
	return ""
}

func (fs *FeedbackStore) rotateIfLarge() {
	info, err := os.Stat(fs.path)
	if err != nil || info.Size() <= feedbackMaxBytes {
		return
	}
	archive := fs.path + ".1.gz"
	_ = os.Remove(archive)
	_ = os.Remove(fs.path + ".1")
	if err := compressLogFile(fs.path, archive); err != nil {
		_ = os.Rename(fs.path, fs.path+".1")
	}
}

func (fs *FeedbackStore) feedbackFiles() []string {
	var out []string
	for _, p := range logArchivePaths(fs.path) {
		if fileExists(p) {
			out = append(out, p)
		}
	}
	return out
}

func readFeedbackFile(path string) []*FeedbackItem {
	var list []*FeedbackItem
	for _, line := range readLines(path) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var rec feedbackRec
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		item := &FeedbackItem{
			Id:       rec.Id,
			Body:     rec.Body,
			Nickname: derefStr(rec.Nickname),
			User:     derefStr(rec.User),
			Client:   derefStr(rec.Client),
		}
		if rec.Ts != "" {
			var t Time
			_ = t.UnmarshalJSON([]byte(`"` + rec.Ts + `"`))
			item.CreatedAt = t
		}
		list = append(list, item)
	}
	return list
}

func readLines(path string) []string {
	return readLogLines(path)
}

func truncateStr(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func nilStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
