package main

import (
	"math"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// lastRequestAt 记录最近一次请求时间（UnixNano），供空闲内存回收判断是否需要主动归还页。
var lastRequestAt atomic.Int64

func touchRequestActivity() {
	lastRequestAt.Store(time.Now().UnixNano())
}

// tuneRuntimeMemory 给 Go 运行时设置软内存上限，并启动空闲内存回收协程。
//
// 自建聊天服务通常是低流量常驻：Go 的 GC 默认要到堆翻倍才触发，且释放后的内存不会马上还给系统，
// 表现为「没几个人用，进程内存却越涨越高」。这里做两件事：
//  1. 软内存上限（默认取物理内存的 30%，可用 WX_MEM_LIMIT_MB 覆盖）：堆接近上限时 GC 提前介入，抑制峰值；
//  2. 空闲时（45 秒无请求且堆已大幅回落）调用 debug.FreeOSMemory 把空闲页还给操作系统，降低常驻内存。
//
// 只在空闲且确有可回收空间时才归还，避免频繁 GC 反而拉高 CPU。
func tuneRuntimeMemory() {
	limit := int64(0)
	if v := strings.TrimSpace(os.Getenv("WX_MEM_LIMIT_MB")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 32 {
			limit = n << 20
		}
	}
	if limit == 0 {
		if totalMB, _ := sysMemInfoMB(); totalMB > 0 {
			limit = int64(totalMB) * 1024 * 1024 * 30 / 100
		}
	}
	const minLimit = 96 << 20
	if limit < minLimit {
		limit = minLimit
	}
	if cur := debug.SetMemoryLimit(-1); cur == math.MaxInt64 || limit < cur {
		debug.SetMemoryLimit(limit)
	}
	startMemoryTrimmer()
}

func startMemoryTrimmer() {
	go func() {
		defer func() { _ = recover() }()
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		var lastTrim time.Time
		for range ticker.C {
			if time.Since(lastTrim) < 2*time.Minute {
				continue
			}
			if last := lastRequestAt.Load(); last != 0 && time.Since(time.Unix(0, last)) < 45*time.Second {
				continue
			}
			var ms runtime.MemStats
			runtime.ReadMemStats(&ms)
			// 只有向系统申请的内存明显大于仍在使用的堆时才值得归还（否则 GC 白跑一趟）。
			if ms.HeapSys < 24<<20 || ms.HeapAlloc > ms.HeapSys/2 {
				continue
			}
			debug.FreeOSMemory()
			lastTrim = time.Now()
		}
	}()
}
