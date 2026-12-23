package main

import (
	"net/http"
)

type adminLimitsUpdate struct {
	MaxFileMb         *int64
	UploadSpeedMb     *int64
	DownloadSpeedMb   *int64
	MaxAvatarMb       *int64
	KeepDays          *int
	MaxGroupMembers   *int
	MaxGroupAdmins    *int
	MaxSelectOnCreate *int
}

func intPtrVal(v *int) int {
	if v == nil {
		return 0
	}
	return *v
}

func (a *App) limitsBody() map[string]any {
	f := a.Files.Config
	g := a.Store.GroupLimits
	return map[string]any{
		"maxFileMb":         f.MaxFileBytes / 1024 / 1024,
		"uploadSpeedMb":     f.MaxUploadBytesPerSecond / 1024 / 1024,
		"downloadSpeedMb":   f.MaxDownloadBytesPerSecond / 1024 / 1024,
		"maxAvatarMb":       f.MaxAvatarBytes / 1024 / 1024,
		"keepDays":          f.KeepDays,
		"maxGroupMembers":   g.MaxMembers,
		"maxGroupAdmins":    g.MaxAdmins,
		"maxSelectOnCreate": g.MaxSelectOnCreate,
	}
}

func (a *App) handleAdminLimitsGet(w http.ResponseWriter, r *http.Request) {
	ok(w, a.limitsBody())
}

func (a *App) handleAdminLimitsPut(w http.ResponseWriter, r *http.Request) {
	var req adminLimitsUpdate
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求参数不正确")
		return
	}

	a.Files.UpdateConfig(
		mbToBytes(req.MaxFileMb),
		mbToBytes(req.UploadSpeedMb),
		mbToBytes(req.DownloadSpeedMb),
		mbToBytes(req.MaxAvatarMb),
		req.KeepDays,
	)
	a.Store.GroupLimits.Apply(
		intPtrVal(req.MaxGroupMembers),
		intPtrVal(req.MaxGroupAdmins),
		intPtrVal(req.MaxSelectOnCreate),
	)

	a.Log.Write("auth", map[string]any{"ts": Now(), "result": "admin-limits-updated"})
	ok(w, a.limitsBody())
}

func (a *App) handleAdminFilesCleanup(w http.ResponseWriter, r *http.Request) {
	removed := a.Files.CleanupExpired()
	a.Log.Write("auth", map[string]any{
		"ts":      Now(),
		"result":  "admin-files-cleanup",
		"removed": removed,
	})
	ok(w, map[string]any{"removed": removed, "keepDays": a.Files.Config.KeepDays})
}

func (a *App) handleAdminDataCleanup(w http.ResponseWriter, r *http.Request) {
	_, days, maxPerConv := a.Sec.CleanupPolicy()
	removedMessages := a.Store.PruneByPolicy(days, maxPerConv)
	a.Log.Write("auth", map[string]any{
		"ts":              Now(),
		"result":          "admin-data-cleanup",
		"removedMessages": removedMessages,
	})
	ok(w, map[string]any{"removedMessages": removedMessages, "keepDays": days, "maxPerConversation": maxPerConv})
}
