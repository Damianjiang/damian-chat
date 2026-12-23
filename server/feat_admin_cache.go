package main

import (
	"net/http"
	"sync"
	"time"
)

const adminOverviewTTL = 5 * time.Second
const adminOverviewWait = 300 * time.Millisecond

var adminOverviewCache = struct {
	mu       sync.Mutex
	at       time.Time
	data     map[string]any
	building chan struct{}
}{}

func adminOverviewFor(a *App) map[string]any {
	now := time.Now()
	adminOverviewCache.mu.Lock()
	if adminOverviewCache.data != nil && now.Sub(adminOverviewCache.at) < adminOverviewTTL {
		data := adminOverviewCache.data
		adminOverviewCache.mu.Unlock()
		return data
	}
	if ch := adminOverviewCache.building; ch != nil {
		adminOverviewCache.mu.Unlock()
		select {
		case <-ch:
		case <-time.After(adminOverviewWait):
		}
		adminOverviewCache.mu.Lock()
		if adminOverviewCache.data != nil {
			data := adminOverviewCache.data
			adminOverviewCache.mu.Unlock()
			return data
		}
		adminOverviewCache.mu.Unlock()
		return buildAdminOverview(a)
	}
	ch := make(chan struct{})
	adminOverviewCache.building = ch
	adminOverviewCache.mu.Unlock()

	var data map[string]any
	defer func() {
		adminOverviewCache.mu.Lock()
		if data != nil {
			adminOverviewCache.data = data
			adminOverviewCache.at = time.Now()
		}
		adminOverviewCache.building = nil
		close(ch)
		adminOverviewCache.mu.Unlock()
	}()
	data = buildAdminOverview(a)
	return data
}

func (a *App) handleAdminOverview(w http.ResponseWriter, r *http.Request) {
	ok(w, adminOverviewFor(a))
}
