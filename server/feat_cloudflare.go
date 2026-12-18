package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const cfGraphQLEndpoint = "https://api.cloudflare.com/client/v4/graphql"

var cfStatsCache = struct {
	mu   sync.Mutex
	fp   string
	at   time.Time
	busy bool
	data map[string]any
}{}

func isCFZoneID(s string) bool {
	if len(s) != 32 {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

func cfFingerprint(token, zone string) string {
	h := sha256.Sum256([]byte(token + "|" + zone))
	return hex.EncodeToString(h[:8])
}

func (a *App) invalidateCloudflareCache() {
	cfStatsCache.mu.Lock()
	cfStatsCache.fp = ""
	cfStatsCache.at = time.Time{}
	cfStatsCache.busy = false
	cfStatsCache.data = nil
	cfStatsCache.mu.Unlock()
}

type cfGraphQLResponse struct {
	Data struct {
		Viewer struct {
			Zones []struct {
				HTTPRequests1dGroups []struct {
					Dimensions struct {
						Date string `json:"date"`
					} `json:"dimensions"`
					Sum struct {
						Requests    float64 `json:"requests"`
						Bytes       float64 `json:"bytes"`
						CachedBytes float64 `json:"cachedBytes"`
						Threats     float64 `json:"threats"`
					} `json:"sum"`
					Uniq struct {
						Uniques float64 `json:"uniques"`
					} `json:"uniq"`
				} `json:"httpRequests1dGroups"`
				HTTPRequests1hGroups []struct {
					Dimensions struct {
						Datetime string `json:"datetime"`
					} `json:"dimensions"`
					Sum struct {
						Requests float64 `json:"requests"`
						Bytes    float64 `json:"bytes"`
					} `json:"sum"`
				} `json:"httpRequests1hGroups"`
			} `json:"zones"`
		} `json:"viewer"`
	} `json:"data"`
	Errors []struct {
		Message string `json:"message"`
	} `json:"errors"`
}

func cfGraphQL(client *http.Client, token, query string, variables map[string]any) (*cfGraphQLResponse, error) {
	body, err := json.Marshal(map[string]any{"query": query, "variables": variables})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodPost, cfGraphQLEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "damian-chat-cf-stats/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("cloudflare http %d", resp.StatusCode)
	}
	var out cfGraphQLResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, err
	}
	if len(out.Errors) > 0 {
		return nil, errors.New("cloudflare graphql error: " + truncateStr(out.Errors[0].Message, 120))
	}
	return &out, nil
}

func cfHourTimestamp(s string) int64 {
	t, err := time.Parse("2006-01-02T15:04:05Z", strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return t.Unix()
}

// refreshCloudflare 拉取 Cloudflare 流量/缓存/拦截统计并写入 90 秒缓存。
// 公开接口只返回聚合数值，不返回 Zone ID、Token 或上游错误原文。
func (a *App) refreshCloudflare(fp, token, zone string) {
	defer func() {
		cfStatsCache.mu.Lock()
		if cfStatsCache.fp == fp {
			cfStatsCache.busy = false
		}
		cfStatsCache.mu.Unlock()
	}()

	client := &http.Client{Timeout: 12 * time.Second}
	now := time.Now()
	utcNow := now.UTC()
	localToday := now.Format("2006-01-02")
	localYesterday := now.AddDate(0, 0, -1).Format("2006-01-02")

	dailyQuery := `query($zone:String!,$from:Date!,$to:Date!){viewer{zones(filter:{zoneTag:$zone}){httpRequests1dGroups(limit:7,filter:{date_geq:$from,date_leq:$to},orderBy:[date_ASC]){dimensions{date} sum{requests bytes cachedBytes threats} uniq{uniques}}}}}`
	hourlyQuery := `query($zone:String!,$s:Time!,$e:Time!){viewer{zones(filter:{zoneTag:$zone}){httpRequests1hGroups(limit:48,filter:{datetime_geq:$s,datetime_leq:$e},orderBy:[datetime_ASC]){dimensions{datetime} sum{requests bytes}}}}}`

	type dayRow struct {
		Date        string `json:"date"`
		Requests    int64  `json:"requests"`
		Bytes       int64  `json:"bytes"`
		CachedBytes int64  `json:"cachedBytes"`
		Threats     int64  `json:"threats"`
		Uniques     int64  `json:"uniques"`
	}
	type hourRow struct {
		Ts       int64 `json:"ts"`
		Requests int64 `json:"requests"`
		Bytes    int64 `json:"bytes"`
	}
	days := make([]dayRow, 0, 7)
	hoursAll := make([]hourRow, 0, 48)
	dailyOK := false
	hourlyOK := false
	var lastErr error

	if res, err := cfGraphQL(client, token, dailyQuery, map[string]any{
		"zone": zone,
		"from": utcNow.AddDate(0, 0, -6).Format("2006-01-02"),
		"to":   utcNow.Format("2006-01-02"),
	}); err != nil {
		lastErr = err
	} else if len(res.Data.Viewer.Zones) > 0 {
		dailyOK = true
		for _, g := range res.Data.Viewer.Zones[0].HTTPRequests1dGroups {
			days = append(days, dayRow{
				Date:        g.Dimensions.Date,
				Requests:    int64(g.Sum.Requests),
				Bytes:       int64(g.Sum.Bytes),
				CachedBytes: int64(g.Sum.CachedBytes),
				Threats:     int64(g.Sum.Threats),
				Uniques:     int64(g.Uniq.Uniques),
			})
		}
	}

	if res, err := cfGraphQL(client, token, hourlyQuery, map[string]any{
		"zone": zone,
		"s":    utcNow.Add(-48 * time.Hour).Format("2006-01-02T15:04:05Z"),
		"e":    utcNow.Format("2006-01-02T15:04:05Z"),
	}); err != nil {
		lastErr = err
	} else if len(res.Data.Viewer.Zones) > 0 {
		hourlyOK = true
		for _, g := range res.Data.Viewer.Zones[0].HTTPRequests1hGroups {
			hoursAll = append(hoursAll, hourRow{
				Ts:       cfHourTimestamp(g.Dimensions.Datetime),
				Requests: int64(g.Sum.Requests),
				Bytes:    int64(g.Sum.Bytes),
			})
		}
	}

	data := map[string]any{
		"configured": true,
		"ok":         false,
		"updatedAt":  Now(),
		"days":       days,
		"hours":      []hourRow{},
	}
	if !dailyOK && !hourlyOK {
		data["error"] = "unavailable"
		if lastErr != nil && a.Log != nil {
			a.Log.Write("error", map[string]any{
				"ts":    Now(),
				"path":  "cloudflare-stats",
				"error": truncateStr(lastErr.Error(), 160),
			})
		}
	} else {
		data["ok"] = true
		var cachedBytes, threats, uniques int64
		if len(days) > 0 {
			last := days[len(days)-1]
			cachedBytes, threats, uniques = last.CachedBytes, last.Threats, last.Uniques
		}
		todayReq, todayBytes, ydayReq, ydayBytes := int64(0), int64(0), int64(0), int64(0)
		if hourlyOK {
			for _, h := range hoursAll {
				if h.Ts <= 0 {
					continue
				}
				d := time.Unix(h.Ts, 0).In(now.Location()).Format("2006-01-02")
				switch d {
				case localToday:
					todayReq += h.Requests
					todayBytes += h.Bytes
				case localYesterday:
					ydayReq += h.Requests
					ydayBytes += h.Bytes
				}
			}
			data["hours"] = hoursAll[maxInt(0, len(hoursAll)-24):]
		} else if len(days) > 0 {
			// 小时数据拉取失败时退回日聚合，仍能展示最近一天数据
			last := days[len(days)-1]
			todayReq, todayBytes = last.Requests, last.Bytes
			if len(days) > 1 {
				prev := days[len(days)-2]
				ydayReq, ydayBytes = prev.Requests, prev.Bytes
			}
		}
		data["today"] = map[string]any{"date": localToday, "requests": todayReq, "bytes": todayBytes}
		data["yesterday"] = map[string]any{"date": localYesterday, "requests": ydayReq, "bytes": ydayBytes}
		data["requests"] = todayReq
		data["bytes"] = todayBytes
		data["cachedBytes"] = cachedBytes
		data["threats"] = threats
		data["uniques"] = uniques
	}

	cfStatsCache.mu.Lock()
	if cfStatsCache.fp == fp {
		cfStatsCache.at = time.Now()
		cfStatsCache.data = data
		cfStatsCache.busy = false
	}
	cfStatsCache.mu.Unlock()
}

// cloudflareStats 返回 Cloudflare 统计缓存；过期时后台刷新，force=true 时同步刷新。
func (a *App) cloudflareStats(force bool) map[string]any {
	token, zone, configured := a.Sec.CFConfig()
	if !configured {
		return map[string]any{"configured": false}
	}
	fp := cfFingerprint(token, zone)
	now := time.Now()

	cfStatsCache.mu.Lock()
	if cfStatsCache.fp != fp {
		cfStatsCache.fp = fp
		cfStatsCache.at = time.Time{}
		cfStatsCache.data = nil
		cfStatsCache.busy = false
	}
	data := cfStatsCache.data
	fresh := data != nil && now.Sub(cfStatsCache.at) < 90*time.Second
	start := (force || !fresh) && !cfStatsCache.busy
	if start {
		cfStatsCache.busy = true
	}
	cfStatsCache.mu.Unlock()

	if start {
		if force {
			a.refreshCloudflare(fp, token, zone)
			cfStatsCache.mu.Lock()
			data = cfStatsCache.data
			cfStatsCache.mu.Unlock()
			if data != nil {
				return data
			}
		} else {
			go a.refreshCloudflare(fp, token, zone)
		}
	}
	if data != nil {
		return data
	}
	return map[string]any{"configured": true, "ok": false, "pending": true, "error": "pending", "updatedAt": Now()}
}

func (a *App) handleAdminCFRefresh(w http.ResponseWriter, r *http.Request) {
	ok(w, a.cloudflareStats(true))
}
