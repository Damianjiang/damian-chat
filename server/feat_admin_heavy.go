package main

import (
	"sync"
	"time"
)

const adminHeavyTTL = 30 * time.Second

type adminHeavyData struct {
	dataBytes  int64
	dataFiles  int
	honeyTotal int
	honeyDaily map[string]int
	recent     []map[string]any
}

var adminHeavyCache = struct {
	mu       sync.Mutex
	at       time.Time
	data     *adminHeavyData
	building chan struct{}
}{}

func adminHeavyStats(a *App, loc *time.Location) *adminHeavyData {
	now := time.Now()
	adminHeavyCache.mu.Lock()
	if adminHeavyCache.data != nil && now.Sub(adminHeavyCache.at) < adminHeavyTTL {
		d := adminHeavyCache.data
		adminHeavyCache.mu.Unlock()
		return d
	}
	if ch := adminHeavyCache.building; ch != nil {
		adminHeavyCache.mu.Unlock()
		select {
		case <-ch:
		case <-time.After(adminOverviewWait):
		}
		adminHeavyCache.mu.Lock()
		d := adminHeavyCache.data
		adminHeavyCache.mu.Unlock()
		if d != nil {
			return d
		}
		return buildAdminHeavy(a, loc)
	}
	ch := make(chan struct{})
	adminHeavyCache.building = ch
	adminHeavyCache.mu.Unlock()

	var d *adminHeavyData
	defer func() {
		adminHeavyCache.mu.Lock()
		if d != nil {
			adminHeavyCache.data = d
			adminHeavyCache.at = time.Now()
		}
		adminHeavyCache.building = nil
		close(ch)
		adminHeavyCache.mu.Unlock()
	}()
	d = buildAdminHeavy(a, loc)
	return d
}

func buildAdminHeavy(a *App, loc *time.Location) *adminHeavyData {
	d := &adminHeavyData{}
	d.dataBytes, d.dataFiles = dirUsage(dataDir())
	d.honeyTotal, d.honeyDaily = a.honeyEventStats(loc)
	d.recent = a.recentAttackFeed(12)
	return d
}
