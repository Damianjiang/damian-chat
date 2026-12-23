package main

import (
	"net/http"
	"strings"
)

type FeatureFlags struct {
	EnableRegistration bool `json:"enableRegistration"`
	EnableMoments      bool `json:"enableMoments"`
	EnableFileTransfer bool `json:"enableFileTransfer"`
	EnableVoice        bool `json:"enableVoice"`
	EnableGroups       bool `json:"enableGroups"`
	EnableFriendAdd    bool `json:"enableFriendAdd"`
	EnableFavorites    bool `json:"enableFavorites"`
	EnableProfileEdit  bool `json:"enableProfileEdit"`
}

func (s *SecuritySettings) Features() FeatureFlags {
	s.mu.Lock()
	defer s.mu.Unlock()
	return FeatureFlags{
		EnableRegistration: s.EnableRegistration,
		EnableMoments:      s.EnableMoments,
		EnableFileTransfer: s.EnableFileTransfer,
		EnableVoice:        s.EnableVoice,
		EnableGroups:       s.EnableGroups,
		EnableFriendAdd:    s.EnableFriendAdd,
		EnableFavorites:    s.EnableFavorites,
		EnableProfileEdit:  s.EnableProfileEdit,
	}
}

func (a *App) featuresBody() map[string]any {
	f := a.Sec.Features()
	c := a.Files.Config
	return map[string]any{
		"features":         f,
		"maxFileBytes":     capForKind(c, "file"),
		"maxAvatarBytes":   capForKind(c, "avatar"),
		"maxVoiceBytes":    capForKind(c, "voice"),
		"maxImageBytes":    capForKind(c, "image"),
		"uploadSpeedBps":   c.MaxUploadBytesPerSecond,
		"downloadSpeedBps": c.MaxDownloadBytesPerSecond,
	}
}

func featureDenied(app *App, r *http.Request) string {
	p := r.URL.Path
	if !strings.HasPrefix(p, "/api/") || pathHasPrefix(p, "/api/admin") {
		return ""
	}
	f := app.Sec.Features()
	switch {
	case pathHasPrefix(p, "/api/moments"):
		if !f.EnableMoments {
			return "管理员已关闭朋友圈功能"
		}
	case pathHasPrefix(p, "/api/files"):
		if !f.EnableFileTransfer {
			return "管理员已关闭文件传输"
		}
	case pathHasPrefix(p, "/api/groups"):
		if !f.EnableGroups {
			return "管理员已关闭群聊功能"
		}
	case pathHasPrefix(p, "/api/favorites"):
		if !f.EnableFavorites {
			return "管理员已关闭收藏功能"
		}
	case pathHasPrefix(p, "/api/discovery"):
		if !f.EnableFriendAdd {
			return "管理员已关闭添加好友"
		}
	case p == "/api/contacts" && r.Method == http.MethodPost:
		if !f.EnableFriendAdd {
			return "管理员已关闭添加好友"
		}
	case p == "/api/auth/register":
		if !f.EnableRegistration {
			return "管理员已关闭账号注册"
		}
	case p == "/api/users/me" && r.Method == http.MethodPut,
		p == "/api/users/me/wxid", p == "/api/users/me/email",
		p == "/api/users/me/wxid-prompt-ack":
		if !f.EnableProfileEdit {
			return "管理员已关闭资料修改"
		}
	}
	return ""
}

func mwFeatureGuard(app *App, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if msg := featureDenied(app, r); msg != "" {
			fail(w, http.StatusForbidden, msg)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func capForKind(cfg FileStorageConfig, kind string) int64 {
	switch kind {
	case "voice":
		return minInt64(cfg.MaxFileBytes, 10<<20)
	case "avatar":
		return minInt64(cfg.MaxFileBytes, cfg.MaxAvatarBytes)
	default:
		return cfg.MaxFileBytes
	}
}
