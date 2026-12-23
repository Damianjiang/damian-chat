package main

import (
	"net/http"
	"runtime"
	"sync"
	"time"
)

var dataUsageCache = struct {
	mu    sync.Mutex
	at    time.Time
	bytes int64
	files int
}{}

func cachedDataUsage() (int64, int) {
	dataUsageCache.mu.Lock()
	defer dataUsageCache.mu.Unlock()
	if !dataUsageCache.at.IsZero() && time.Since(dataUsageCache.at) < 30*time.Second {
		return dataUsageCache.bytes, dataUsageCache.files
	}
	bytes, files := dirUsage(dataDir())
	dataUsageCache.at = time.Now()
	dataUsageCache.bytes = bytes
	dataUsageCache.files = files
	return bytes, files
}

// startSysSampler 启动后台采样线程：维持 CPU 占用率与实时网络速率（第一次调用只建立基线），
// 并按 6 秒间隔写入指标历史环形缓冲供趋势图表使用。
func startSysSampler(app *App) {
	go func() {
		sysCPUPercent()
		sysNetSnapshot()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		ticks := 0
		for range ticker.C {
			sysCPUPercent()
			sysNetSnapshot()
			ticks++
			if ticks%3 == 0 {
				recordMetricsSample(app)
			}
		}
	}()
}

// handleSystemStatus 公开的系统状态接口（无需登录）：
// 是否开放以及展示哪些指标由后台「安全设置 → 系统状态展示」控制，未开放的项不返回数据。
func (a *App) handleSystemStatus(w http.ResponseWriter, r *http.Request) {
	vis := a.Sec.StatusVisibility()
	if !vis.Public {
		ok(w, map[string]any{"enabled": false, "time": Now()})
		return
	}
	ok(w, statusSnapshotFor(a, vis))
}

func (a *App) buildSystemStatus(vis StatusVisibility) map[string]any {
	resp := map[string]any{
		"enabled":  true,
		"time":     Now(),
		"siteName": normalizeSiteName(a.Sec.SiteName),
	}
	if vis.ShowCPU {
		resp["cpu"] = map[string]any{
			"percent": round1(sysCPUPercent()),
			"cores":   runtime.NumCPU(),
		}
	}
	if vis.ShowMemory {
		totalMb, usedMb := sysMemInfoMB()
		pct := 0.0
		if totalMb > 0 {
			pct = float64(usedMb) * 100 / float64(totalMb)
		}
		resp["memory"] = map[string]any{
			"totalMb": totalMb,
			"usedMb":  usedMb,
			"percent": round1(pct),
		}
	}
	if vis.ShowStorage {
		diskTotalMb, diskFreeMb := sysDiskFreeMB(a.Dir)
		diskUsedMb := uint64(0)
		if diskTotalMb >= diskFreeMb {
			diskUsedMb = diskTotalMb - diskFreeMb
		}
		diskPct := 0.0
		if diskTotalMb > 0 {
			diskPct = float64(diskUsedMb) * 100 / float64(diskTotalMb)
		}
		dataBytes, dataFiles := cachedDataUsage()
		resp["storage"] = map[string]any{
			"diskTotalMb":     diskTotalMb,
			"diskFreeMb":      diskFreeMb,
			"diskUsedMb":      diskUsedMb,
			"diskUsedPercent": round1(diskPct),
			"dataBytes":       dataBytes,
			"dataSizeMb":      dataBytes / 1024 / 1024,
			"dataFiles":       dataFiles,
		}
	}
	if vis.ShowNetwork {
		net := sysNetSnapshot()
		resp["network"] = map[string]any{
			"rxBps":        round1(net.RxBps),
			"txBps":        round1(net.TxBps),
			"rxTotalBytes": net.RxTotal,
			"txTotalBytes": net.TxTotal,
		}
	}
	if vis.ShowRuntime {
		appVersion, buildVersion := a.instanceVersion()
		resp["runtime"] = map[string]any{
			"appVersion":    appVersion,
			"buildVersion":  buildVersion,
			"uptimeSeconds": int64(time.Since(a.StartedAt).Seconds()),
			"onlineUsers":   len(a.Store.OnlineUsers()),
			"cores":         runtime.NumCPU(),
			"goVersion":     runtime.Version(),
			"osArch":        runtime.GOOS + "/" + runtime.GOARCH,
			"startedAt":     a.StartedAt.UTC().Format(time.RFC3339),
		}
	}
	if vis.ShowCF {
		resp["cloudflare"] = a.cloudflareStats(false)
	}
	// 历史序列只放行后台允许展示的指标，与上面的瞬时值保持同一可见性口径。
	allow := map[string]bool{}
	if vis.ShowCPU {
		allow["cpu"] = true
	}
	if vis.ShowMemory {
		allow["mem"] = true
	}
	if vis.ShowNetwork {
		allow["rxBps"], allow["txBps"], allow["rxTotal"], allow["txTotal"] = true, true, true, true
	}
	if vis.ShowRuntime {
		allow["online"] = true
	}
	if len(allow) > 0 {
		resp["history"] = metricsHistorySnapshot(120, allow)
		resp["historyIntervalSeconds"] = 6
	}
	return resp
}
