package main

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type logFilter struct {
	q      string
	ip     string
	user   string
	status int
	since  time.Time
}

func parseLogFilter(r *http.Request) logFilter {
	q := r.URL.Query()
	f := logFilter{
		q:      strings.ToLower(strings.TrimSpace(q.Get("q"))),
		ip:     strings.ToLower(strings.TrimSpace(q.Get("ip"))),
		user:   strings.ToLower(strings.TrimSpace(q.Get("user"))),
		status: queryInt(r, "status", 0),
	}
	if v := strings.TrimSpace(q.Get("since")); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			f.since = t
		} else if n, err := strconv.ParseInt(v, 10, 64); err == nil && n > 0 {
			f.since = time.Unix(n, 0)
		}
	}
	return f
}

func matchLogLine(line string, f logFilter) bool {
	if f.q != "" && !strings.Contains(strings.ToLower(line), f.q) {
		return false
	}
	if f.ip == "" && f.user == "" && f.status == 0 && f.since.IsZero() {
		return true
	}
	var rec map[string]any
	if json.Unmarshal([]byte(line), &rec) != nil {
		return false
	}
	if f.ip != "" {
		s, _ := rec["ip"].(string)
		if !strings.Contains(strings.ToLower(s), f.ip) {
			return false
		}
	}
	if f.user != "" {
		s, _ := rec["user"].(string)
		s2, _ := rec["account"].(string)
		if !strings.Contains(strings.ToLower(s+" "+s2), f.user) {
			return false
		}
	}
	if f.status != 0 {
		v, _ := rec["status"].(float64)
		if int(v) != f.status {
			return false
		}
	}
	if !f.since.IsZero() {
		s, _ := rec["ts"].(string)
		t, err := time.Parse(time.RFC3339Nano, s)
		if err != nil || t.Before(f.since) {
			return false
		}
	}
	return true
}

func (l *LogService) TailFiltered(name string, limit int, f logFilter) ([]string, int) {
	l.flushRecent(2 * time.Second)
	path := filepath.Join(l.dir, name+".jsonl")
	scan := limit * 8
	if scan > 8000 {
		scan = 8000
	}
	if f.q != "" || f.ip != "" || f.user != "" || f.status != 0 || !f.since.IsZero() {
		scan = limit * 20
		if scan > 20000 {
			scan = 20000
		}
	}
	var all []string
	for _, p := range logArchivePaths(path) {
		all = append(all, tailLogLines(p, scan)...)
		if len(all) > scan {
			all = all[len(all)-scan:]
		}
	}
	total := len(all)
	out := make([]string, 0, limit)
	for i := len(all) - 1; i >= 0 && len(out) < limit; i-- {
		if matchLogLine(all[i], f) {
			out = append(out, all[i])
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, total
}

func (l *LogService) ShardInfo(name string) []map[string]any {
	path := filepath.Join(l.dir, name+".jsonl")
	out := make([]map[string]any, 0, logMaxShards+1)
	for _, p := range logArchivePaths(path) {
		st, err := os.Stat(p)
		if err != nil {
			continue
		}
		out = append(out, map[string]any{
			"name":    filepath.Base(p),
			"bytes":   st.Size(),
			"updated": st.ModTime().UTC().Format(time.RFC3339),
		})
	}
	return out
}

func (a *App) handleAdminLogs(w http.ResponseWriter, r *http.Request) {
	typ := r.URL.Query().Get("type")
	if typ == "" {
		typ = "requests"
	}
	if typ != "requests" && typ != "auth" && typ != "reports" && typ != "firewall" {
		fail(w, http.StatusBadRequest, "type 只能是 requests / auth / reports / firewall")
		return
	}
	lines := clampInt(queryInt(r, "lines", 100), 1, 1000)
	f := parseLogFilter(r)
	rows, total := a.Log.TailFiltered(typ, lines, f)
	ok(w, map[string]any{
		"lines":   rows,
		"total":   total,
		"shards":  a.Log.ShardInfo(typ),
		"maxShards": logMaxShards,
	})
}

func (a *App) handleAdminMaintenance(w http.ResponseWriter, r *http.Request) {
	dirs := map[string]string{
		"data":   dataDir(),
		"logs":   a.Log.Dir(),
		"config": configDir(),
	}
	if a.WebRoot != "" {
		dirs["wwwroot"] = a.WebRoot
	}
	usage := map[string]any{}
	var total int64
	for k, root := range dirs {
		b, n := dirUsage(root)
		total += b
		usage[k] = map[string]any{"bytes": b, "files": n, "path": root}
	}
	_, freeMb := sysDiskFreeMB(a.Dir)
	free := int64(freeMb) * 1024 * 1024
	shards := map[string]any{}
	for _, name := range []string{"requests", "auth", "reports", "firewall"} {
		shards[name] = a.Log.ShardInfo(name)
	}
	ok(w, map[string]any{
		"usage":      usage,
		"totalBytes": total,
		"diskFree":   free,
		"shards":     shards,
		"maxShards":  logMaxShards,
		"retentionDays": func() int { _, d, _ := a.Sec.CleanupPolicy(); return d }(),
	})
}

func (a *App) handleAdminMaintenanceCleanup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Logs   bool `json:"logs"`
		Temp   bool `json:"temp"`
		Cache  bool `json:"cache"`
		Data   bool `json:"data"`
		Older  int  `json:"olderDays"`
	}
	_ = readJSON(r, &req)
	if req.Older <= 0 {
		req.Older = 7
	}
	if req.Older > 3650 {
		req.Older = 3650
	}
	result := map[string]any{}
	if req.Logs {
		result["logFiles"] = a.Log.PurgeOlderThan(time.Duration(req.Older) * 24 * time.Hour)
	}
	if req.Temp {
		result["tempFiles"] = cleanupTempFiles()
		sweepExpiredChunkSessions()
	}
	if req.Cache {
		adminHeavyCache.mu.Lock()
		adminHeavyCache.data = nil
		adminHeavyCache.at = time.Time{}
		adminHeavyCache.mu.Unlock()
		adminOverviewCache.mu.Lock()
		adminOverviewCache.data = nil
		adminOverviewCache.at = time.Time{}
		adminOverviewCache.mu.Unlock()
		a.Store.Lock()
		a.Store.payloadCache = nil
		a.Store.Unlock()
		result["cache"] = true
	}
	if req.Data {
		_, days, perConv := a.Sec.CleanupPolicy()
		result["removedMessages"] = a.Store.PruneByPolicy(days, perConv)
		result["removedFiles"] = a.Files.CleanupExpired()
	}
	a.Log.Write("auth", map[string]any{
		"ts":     Now(),
		"result": "admin-maintenance-cleanup",
		"logs":   req.Logs,
		"temp":   req.Temp,
		"cache":  req.Cache,
		"data":   req.Data,
	})
	ok(w, result)
}

func cleanupTempFiles() int {
	root := dataDir()
	n := 0
	cutoff := time.Now().Add(-time.Hour)
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		name := strings.ToLower(d.Name())
		if !strings.HasSuffix(name, ".tmp") && !strings.HasSuffix(name, ".part") {
			return nil
		}
		info, e := d.Info()
		if e != nil || info.ModTime().After(cutoff) {
			return nil
		}
		if os.Remove(p) == nil {
			n++
		}
		return nil
	})
	return n
}
