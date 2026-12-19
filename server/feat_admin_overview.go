package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (a *App) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	loc := now.Location()
	today := now.Format("2006-01-02")

	days := make([]string, 14)
	for i := 0; i < 14; i++ {
		days[i] = now.AddDate(0, 0, -(13 - i)).Format("2006-01-02")
	}

	a.Store.Lock()
	totalUsers := len(a.Store.Users)
	bannedUsers := 0
	userGrowth := map[string]int{}
	totalContacts := 0
	for _, u := range a.Store.Users {
		if u.Banned {
			bannedUsers++
		}
		if !u.CreatedAt.IsZero() {
			userGrowth[u.CreatedAt.Time.In(loc).Format("2006-01-02")]++
		}
	}
	for _, c := range a.Store.Contacts {
		totalContacts += len(c)
	}
	a.Store.Unlock()

	onlineCount := len(a.Store.OnlineUsers())

	todayNew := userGrowth[today]
	weekNew := 0
	for i := 0; i < 7; i++ {
		weekNew += userGrowth[now.AddDate(0, 0, -i).Format("2006-01-02")]
	}
	growthRows := make([]map[string]any, 0, len(days))
	for _, d := range days {
		growthRows = append(growthRows, map[string]any{"date": d, "count": userGrowth[d]})
	}

	blockedTotal, banTotal, activeBans := int64(0), int64(0), 0
	blockedToday, bannedToday := 0, 0
	fwDailyBlocked := map[string]int{}
	fwDailyBanned := map[string]int{}
	if a.FW != nil {
		snap := a.FW.snapshot(now)
		if v, ok := snap["blockedTotal"].(int64); ok {
			blockedTotal = v
		}
		if v, ok := snap["banTotal"].(int64); ok {
			banTotal = v
		}
		if v, ok := snap["activeBans"].(int); ok {
			activeBans = v
		}
		if m, ok := snap["dailyBlocked"].(map[string]int); ok {
			fwDailyBlocked = m
		}
		if m, ok := snap["dailyBanned"].(map[string]int); ok {
			fwDailyBanned = m
		}
	}
	blockedToday = fwDailyBlocked[today]
	bannedToday = fwDailyBanned[today]

	honeyTotal, honeyDaily := a.honeyEventStats(loc)
	honeyToday := honeyDaily[today]

	dailyRows := make([]map[string]any, 0, len(days))
	for _, d := range days {
		dailyRows = append(dailyRows, map[string]any{
			"date":     d,
			"blocked":  fwDailyBlocked[d],
			"banned":   fwDailyBanned[d],
			"honeypot": honeyDaily[d],
		})
	}

	recent := a.recentAttackFeed(12)

	sysMemTotal, sysMemUsed := sysMemInfoMB()
	sysMemPercent := 0.0
	if sysMemTotal > 0 {
		sysMemPercent = float64(sysMemUsed) * 100 / float64(sysMemTotal)
	}
	diskTotal, diskFree := sysDiskFreeMB(a.Dir)
	dataBytes, dataFiles := dirUsage(dataDir())

	honeyEnabled, honeyTarpit := false, false
	if a.Honey != nil {
		honeyEnabled = a.Honey.cfg.Enabled
		honeyTarpit = a.Honey.cfg.Tarpit
	}

	appVersion, buildVersion := a.instanceVersion()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	heapMb := round1(float64(mem.HeapAlloc) / 1048576)
	allocMb := round1(float64(mem.Alloc) / 1048576)
	sysMb := round1(float64(mem.Sys) / 1048576)
	netSample := sysNetSnapshot()

	ok(w, map[string]any{
		"time":          Now(),
		"uptimeSeconds": int64(time.Since(a.StartedAt).Seconds()),
		"users": map[string]any{
			"total":      totalUsers,
			"banned":     bannedUsers,
			"online":     onlineCount,
			"todayNew":   todayNew,
			"weekNew":    weekNew,
			"contacts":   totalContacts,
			"growth":     growthRows,
			"growthDays": len(days),
		},
		"attacks": map[string]any{
			"blockedTotal":   blockedTotal,
			"blockedToday":   blockedToday,
			"bansTotal":      banTotal,
			"bansToday":      bannedToday,
			"activeBans":     activeBans,
			"honeypotTotal":  honeyTotal,
			"honeypotToday":  honeyToday,
			"honeypotOn":     honeyEnabled,
			"honeypotTarpit": honeyTarpit,
			"daily":          dailyRows,
		},
		"server": map[string]any{
			"numCpu":        runtime.NumCPU(),
			"cpuPercent":    round1(sysCPUPercent()),
			"sysMemTotalMb": sysMemTotal,
			"sysMemUsedMb":  sysMemUsed,
			"sysMemPercent": round1(sysMemPercent),
			"diskTotalMb":   diskTotal,
			"diskFreeMb":    diskFree,
			"diskUsedPercent": func() float64 {
				if diskTotal > 0 {
					return round1(float64(diskTotal-diskFree) * 100 / float64(diskTotal))
				}
				return 0
			}(),
			"dataSizeMb":   dataBytes / 1024 / 1024,
			"dataBytes":    dataBytes,
			"dataFiles":    dataFiles,
			"onlineUsers":  onlineCount,
			"appVersion":   appVersion,
			"buildVersion": buildVersion,
			"goVersion":    runtime.Version(),
			"osArch":       runtime.GOOS + "/" + runtime.GOARCH,
			"goroutines":   runtime.NumGoroutine(),
			"heapMb":       heapMb,
			"allocMb":      allocMb,
			"sysMb":        sysMb,
			"gcCount":      mem.NumGC,
			"rxBps":        round1(netSample.RxBps),
			"txBps":        round1(netSample.TxBps),
			"rxTotalBytes": netSample.RxTotal,
			"txTotalBytes": netSample.TxTotal,
		},
		"cloudflare":             a.cloudflareStats(false),
		"history":                metricsHistorySnapshot(120, adminMetricsAllow()),
		"historyIntervalSeconds": 6,
		"recentAttacks":          recent,
	})
}

// instanceVersion 读取前端构建产物 version.json 中的界面版本号与构建版本号。
func (a *App) instanceVersion() (appVersion, buildVersion string) {
	root := a.WebRoot
	if root == "" {
		root = filepath.Join(a.Dir, "wwwroot")
	}
	b, err := os.ReadFile(filepath.Join(root, "version.json"))
	if err != nil {
		return "", ""
	}
	var v struct {
		Version    string `json:"version"`
		AppVersion string `json:"appVersion"`
	}
	if json.Unmarshal(b, &v) != nil {
		return "", ""
	}
	return strings.TrimSpace(v.AppVersion), strings.TrimSpace(v.Version)
}

func round1(v float64) float64 {
	return float64(int64(v*10+0.5)) / 10
}

func (a *App) honeyEventStats(loc *time.Location) (int, map[string]int) {
	daily := map[string]int{}
	total := 0
	if a.Honey == nil {
		return 0, daily
	}
	// 日志为异步落盘：读文件前先冲刷，避免总览统计少算刚产生的事件。
	if a.Log != nil {
		a.Log.Flush()
	}
	for _, p := range logArchivePaths(a.Honey.eventsPath) {
		for _, line := range readLogLines(p) {
			var rec honeyEventRec
			if json.Unmarshal([]byte(line), &rec) != nil {
				continue
			}
			total++
			if ts, err := time.Parse(time.RFC3339Nano, rec.Ts); err == nil {
				daily[ts.In(loc).Format("2006-01-02")]++
			}
		}
	}
	return total, daily
}

type attackFeedItem struct {
	ts     time.Time
	kind   string
	ip     string
	detail string
}

func (f attackFeedItem) toMap() map[string]any {
	ts := ""
	if !f.ts.IsZero() {
		ts = f.ts.UTC().Format("2006-01-02T15:04:05Z")
	}
	return map[string]any{"ts": ts, "kind": f.kind, "ip": f.ip, "detail": f.detail}
}

func (a *App) recentAttackFeed(limit int) []map[string]any {
	items := make([]attackFeedItem, 0, 48)
	if a.Honey != nil {
		for _, ev := range a.Honey.Events(24) {
			ts, _ := ev["ts"].(string)
			ip, _ := ev["ip"].(string)
			path, _ := ev["path"].(string)
			lure, _ := ev["lure"].(string)
			action, _ := ev["action"].(string)
			t, _ := time.Parse(time.RFC3339Nano, ts)
			detail := path
			if lure != "" {
				detail = lure
			}
			if action != "" {
				detail = detail + " · " + action
			}
			items = append(items, attackFeedItem{ts: t, kind: "honeypot", ip: ip, detail: detail})
		}
	}
	if a.Log != nil {
		for _, line := range a.Log.Tail("firewall", 40) {
			var rec struct {
				Ts     string `json:"ts"`
				Ip     string `json:"ip"`
				Reason string `json:"reason"`
				Mins   int    `json:"minutes"`
			}
			if json.Unmarshal([]byte(line), &rec) != nil {
				continue
			}
			t, _ := time.Parse(time.RFC3339Nano, rec.Ts)
			detail := rec.Reason
			if rec.Mins > 0 {
				detail += " · " + strconv.Itoa(rec.Mins) + "m"
			}
			items = append(items, attackFeedItem{ts: t, kind: "firewall", ip: rec.Ip, detail: detail})
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i].ts.After(items[j].ts) })
	if len(items) > limit {
		items = items[:limit]
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		out = append(out, it.toMap())
	}
	return out
}

func dirUsage(root string) (bytes int64, files int) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d == nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if info, e := d.Info(); e == nil {
			bytes += info.Size()
			files++
		}
		return nil
	})
	return
}
