package main

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	staticCacheMaxEntries = 128
	staticCacheMaxBytes   = 48 << 20
	staticCacheMaxFile    = 4 << 20
)

var staticCacheExts = map[string]bool{
	".js": true, ".mjs": true, ".css": true, ".html": true,
	".json": true, ".svg": true, ".txt": true, ".map": true, ".xml": true,
}

type staticCacheEntry struct {
	modTime time.Time
	size    int64
	ct      string
	body    []byte
}

type staticFileCache struct {
	mu      sync.Mutex
	entries map[string]*staticCacheEntry
	order   []string
	bytes   int64
}

var staticCache = &staticFileCache{entries: map[string]*staticCacheEntry{}}

func serveStaticWithCache(w http.ResponseWriter, r *http.Request, full, urlPath string) bool {
	// 仅缓存 GET；HEAD / 其它方法回退，避免破坏 206 与 HEAD 语义。
	if r.Method != http.MethodGet {
		return false
	}
	// 带 Range 的分段请求必须走 ServeFile 的 206 处理，不缓存。
	if r.Header.Get("Range") != "" {
		return false
	}
	if !strings.Contains(strings.ToLower(r.Header.Get("Accept-Encoding")), "gzip") {
		return false
	}
	ext := strings.ToLower(filepath.Ext(full))
	if !staticCacheExts[ext] {
		return false
	}

	st, err := os.Stat(full)
	if err != nil || st.IsDir() {
		return false
	}
	if st.Size() > staticCacheMaxFile {
		return false
	}

	ct := staticCacheContentType(full)

	if ims := strings.TrimSpace(r.Header.Get("If-Modified-Since")); ims != "" {
		if t, err := time.ParseInLocation(http.TimeFormat, ims, time.UTC); err == nil {
			if !st.ModTime().After(t) {
				if ct != "" {
					w.Header().Set("Content-Type", ct)
				}
				w.WriteHeader(http.StatusNotModified)
				return true
			}
		}
	}

	entry, hit := staticCache.lookup(full, st.ModTime(), st.Size())
	if !hit {
		raw, err := os.ReadFile(full)
		if err != nil {
			return false
		}
		var buf bytes.Buffer
		gw := getGzipWriter(&buf)
		_, _ = gw.Write(raw)
		// putGzipWriter 内部会 Close 并归还，这里不再重复 Close。
		putGzipWriter(gw)
		entry = &staticCacheEntry{
			modTime: st.ModTime(),
			size:    st.Size(),
			ct:      ct,
			body:    buf.Bytes(),
		}
		staticCache.insert(full, entry)
	}

	h := w.Header()
	if entry.ct != "" {
		h.Set("Content-Type", entry.ct)
	}
	h.Set("Content-Encoding", "gzip")
	h.Add("Vary", "Accept-Encoding")
	h.Set("Last-Modified", entry.modTime.UTC().Format(http.TimeFormat))
	switch {
	case strings.EqualFold(urlPath, "/sw.js"):
		h.Set("Cache-Control", "no-cache, no-store, must-revalidate")
		h.Set("Service-Worker-Allowed", "/")
	case strings.HasPrefix(urlPath, "/assets/"):
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	default:
		h.Set("Cache-Control", "no-cache")
	}
	h.Set("Content-Length", strconv.Itoa(len(entry.body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(entry.body)
	return true
}

func staticCacheContentType(full string) string {
	ext := strings.ToLower(filepath.Ext(full))
	if ct := extraMime[ext]; ct != "" {
		return ct
	}
	return ""
}

func (c *staticFileCache) lookup(key string, modTime time.Time, size int64) (*staticCacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || !e.modTime.Equal(modTime) || e.size != size {
		return nil, false
	}
	for i, k := range c.order {
		if k == key {
			if i > 0 {
				copy(c.order[1:i+1], c.order[:i])
				c.order[0] = key
			}
			return e, true
		}
	}
	// 异常兜底：entries 与 order 不一致时把该 key 补回 MRU 位置。
	c.order = append([]string{key}, c.order...)
	return e, true
}

func (c *staticFileCache) insert(key string, e *staticCacheEntry) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if old, ok := c.entries[key]; ok {
		c.bytes -= int64(len(old.body))
		// 更新已有条目时同样提到 MRU，否则热点文件会长期留在 LRU 端被误淘汰。
		for i, k := range c.order {
			if k == key {
				copy(c.order[1:i+1], c.order[:i])
				c.order[0] = key
				break
			}
		}
	} else {
		// 新条目放 MRU 头部：淘汰从尾部取 LRU，避免刚压缩完的条目立刻被自己挤掉。
		c.order = append([]string{key}, c.order...)
	}
	c.entries[key] = e
	c.bytes += int64(len(e.body))

	for len(c.entries) > staticCacheMaxEntries || c.bytes > staticCacheMaxBytes {
		last := len(c.order) - 1
		if last < 0 {
			break
		}
		drop := c.order[last]
		c.order = c.order[:last]
		if old, ok := c.entries[drop]; ok {
			c.bytes -= int64(len(old.body))
			delete(c.entries, drop)
		}
	}
}
