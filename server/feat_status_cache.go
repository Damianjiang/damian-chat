package main

import (
	"strings"
	"sync"
	"time"
)

const (
	statusCacheTTL = 2 * time.Second
	statusBuildWait = 300 * time.Millisecond
)

var statusSnapshotCache = struct {
	mu       sync.Mutex
	fp       string
	at       time.Time
	data     map[string]any
	building chan struct{}
}{}

func statusVisFingerprint(vis StatusVisibility, siteName string) string {
	var sb strings.Builder
	for _, on := range []bool{
		vis.Public, vis.ShowCPU, vis.ShowMemory, vis.ShowStorage,
		vis.ShowNetwork, vis.ShowRuntime, vis.ShowCF,
	} {
		if on {
			sb.WriteByte('1')
		} else {
			sb.WriteByte('0')
		}
	}
	sb.WriteByte('|')
	sb.WriteString(siteName)
	return sb.String()
}

func statusSnapshotFor(a *App, vis StatusVisibility) map[string]any {
	fp := statusVisFingerprint(vis, normalizeSiteName(a.Sec.SiteName))
	now := time.Now()

	statusSnapshotCache.mu.Lock()
	if statusSnapshotCache.fp == fp && statusSnapshotCache.data != nil && now.Sub(statusSnapshotCache.at) < statusCacheTTL {
		data := statusSnapshotCache.data
		statusSnapshotCache.mu.Unlock()
		return data
	}
	if ch := statusSnapshotCache.building; ch != nil {
		statusSnapshotCache.mu.Unlock()
		select {
		case <-ch:
		case <-time.After(statusBuildWait):
		}
		statusSnapshotCache.mu.Lock()
		if statusSnapshotCache.fp == fp && statusSnapshotCache.data != nil {
			data := statusSnapshotCache.data
			statusSnapshotCache.mu.Unlock()
			return data
		}
		statusSnapshotCache.mu.Unlock()
		return a.buildSystemStatus(vis)
	}
	ch := make(chan struct{})
	statusSnapshotCache.building = ch
	statusSnapshotCache.mu.Unlock()

	var data map[string]any
	defer func() {
		statusSnapshotCache.mu.Lock()
		if data != nil {
			statusSnapshotCache.fp = fp
			statusSnapshotCache.at = time.Now()
			statusSnapshotCache.data = data
		}
		statusSnapshotCache.building = nil
		close(ch)
		statusSnapshotCache.mu.Unlock()
	}()
	data = a.buildSystemStatus(vis)
	return data
}
