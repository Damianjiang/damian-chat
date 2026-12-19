package main

import (
	"runtime"
	"sync"
	"time"
)

// 指标历史采用定长环形缓冲，避免采样线程长期运行导致内存无限增长。
// 采样间隔 6 秒 × 300 点 ≈ 最近 30 分钟，足够画出趋势而不放大接口体积。
const metricsHistoryCap = 300

type metricsSample struct {
	Ts         int64   `json:"ts"`
	CPU        float64 `json:"cpu"`
	Mem        float64 `json:"mem"`
	RxBps      float64 `json:"rxBps"`
	TxBps      float64 `json:"txBps"`
	RxTotal    uint64  `json:"rxTotal"`
	TxTotal    uint64  `json:"txTotal"`
	HeapMb     float64 `json:"heapMb"`
	Goroutines int     `json:"goroutines"`
	Online     int     `json:"online"`
}

var metricsHistory = struct {
	mu    sync.RWMutex
	buf   []metricsSample
	next  int
	count int
}{buf: make([]metricsSample, metricsHistoryCap)}

func recordMetricsSample(app *App) {
	totalMb, usedMb := sysMemInfoMB()
	memPct := 0.0
	if totalMb > 0 {
		memPct = float64(usedMb) * 100 / float64(totalMb)
	}
	net := sysNetSnapshot()
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	s := metricsSample{
		Ts:         time.Now().Unix(),
		CPU:        round1(sysCPUPercent()),
		Mem:        round1(memPct),
		RxBps:      round1(net.RxBps),
		TxBps:      round1(net.TxBps),
		RxTotal:    net.RxTotal,
		TxTotal:    net.TxTotal,
		HeapMb:     round1(float64(mem.HeapAlloc) / 1048576),
		Goroutines: runtime.NumGoroutine(),
	}
	if app != nil && app.Store != nil {
		s.Online = len(app.Store.OnlineUsers())
	}

	metricsHistory.mu.Lock()
	metricsHistory.buf[metricsHistory.next] = s
	metricsHistory.next = (metricsHistory.next + 1) % metricsHistoryCap
	if metricsHistory.count < metricsHistoryCap {
		metricsHistory.count++
	}
	metricsHistory.mu.Unlock()
}

// metricsHistorySnapshot 按时间顺序返回最近 limit 个点。
// allow 是字段白名单：公开状态接口只放行后台允许展示的指标，避免绕过可见性开关拿到历史数据。
func metricsHistorySnapshot(limit int, allow map[string]bool) []map[string]any {
	if limit <= 0 || limit > metricsHistoryCap {
		limit = metricsHistoryCap
	}
	metricsHistory.mu.RLock()
	defer metricsHistory.mu.RUnlock()
	if metricsHistory.count < limit {
		limit = metricsHistory.count
	}
	start := (metricsHistory.next - limit + metricsHistoryCap) % metricsHistoryCap
	out := make([]map[string]any, 0, limit)
	for i := 0; i < limit; i++ {
		s := metricsHistory.buf[(start+i)%metricsHistoryCap]
		row := map[string]any{"ts": s.Ts}
		if allow["cpu"] {
			row["cpu"] = s.CPU
		}
		if allow["mem"] {
			row["mem"] = s.Mem
		}
		if allow["rxBps"] {
			row["rxBps"] = s.RxBps
		}
		if allow["txBps"] {
			row["txBps"] = s.TxBps
		}
		if allow["rxTotal"] {
			row["rxTotal"] = s.RxTotal
		}
		if allow["txTotal"] {
			row["txTotal"] = s.TxTotal
		}
		if allow["heapMb"] {
			row["heapMb"] = s.HeapMb
		}
		if allow["goroutines"] {
			row["goroutines"] = s.Goroutines
		}
		if allow["online"] {
			row["online"] = s.Online
		}
		out = append(out, row)
	}
	return out
}

func adminMetricsAllow() map[string]bool {
	return map[string]bool{
		"cpu": true, "mem": true, "rxBps": true, "txBps": true,
		"rxTotal": true, "txTotal": true, "heapMb": true,
		"goroutines": true, "online": true,
	}
}
