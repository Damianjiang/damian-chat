package main

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"sync"
)

type WelcomeNoticeConfig struct {
	Enabled bool   `json:"enabled"`
	Content string `json:"content"`
}

type WelcomeNoticeStore struct {
	mu   sync.Mutex
	path string
	cfg  WelcomeNoticeConfig
}

func NewWelcomeNoticeStore() *WelcomeNoticeStore {
	s := &WelcomeNoticeStore{path: configFile("welcome-notice.json")}
	if b, err := os.ReadFile(s.path); err == nil {
		var cfg WelcomeNoticeConfig
		if err := json.Unmarshal(b, &cfg); err == nil {
			cfg.Content = strings.TrimSpace(cfg.Content)
			s.cfg = cfg
		}
	}
	return s
}

func (s *WelcomeNoticeStore) Get() WelcomeNoticeConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *WelcomeNoticeStore) Save(cfg WelcomeNoticeConfig) error {
	cfg.Content = strings.TrimSpace(cfg.Content)
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := writeFileAtomic(s.path, b); err != nil {
		return err
	}
	s.cfg = cfg
	return nil
}

func (a *App) handleAdminWelcomeNoticeGet(w http.ResponseWriter, r *http.Request) {
	cfg := a.Welcome.Get()
	ok(w, map[string]any{"enabled": cfg.Enabled, "content": cfg.Content})
}

func (a *App) handleAdminWelcomeNoticeSave(w http.ResponseWriter, r *http.Request) {
	var req WelcomeNoticeConfig
	if err := readJSON(r, &req); err != nil {
		fail(w, http.StatusBadRequest, "请求格式不正确")
		return
	}
	content := strings.TrimSpace(req.Content)
	if content != "" {
		normalized, msgErr := normalizeNoticeContent(content)
		if msgErr != "" {
			fail(w, http.StatusBadRequest, msgErr)
			return
		}
		content = normalized
	}
	if req.Enabled && content == "" {
		fail(w, http.StatusBadRequest, "启用新用户欢迎通知时，请填写通知内容")
		return
	}
	cfg := WelcomeNoticeConfig{Enabled: req.Enabled, Content: content}
	if err := a.Welcome.Save(cfg); err != nil {
		fail(w, http.StatusInternalServerError, "保存失败，请检查 Data/config 目录写入权限")
		return
	}
	ok(w, map[string]any{"ok": true, "enabled": cfg.Enabled, "content": cfg.Content})
}

func (a *App) sendWelcomeNotice(userID string) {
	if a == nil || a.Welcome == nil || userID == "" || a.Store == nil {
		return
	}
	cfg := a.Welcome.Get()
	if !cfg.Enabled || strings.TrimSpace(cfg.Content) == "" {
		return
	}
	content, msgErr := normalizeNoticeContent(cfg.Content)
	if msgErr != "" {
		return
	}
	now := Now()
	msg := &Message{
		Id:             newID(),
		ConversationId: systemNoticeConvID,
		SenderId:       systemNoticeSenderID,
		Type:           "text",
		Content:        content,
		Publisher:      "系统",
		TargetUserId:   userID,
		CreatedAt:      now,
	}
	a.Store.Lock()
	// 去重：同一用户已收到过相同欢迎内容（重试/重复创建），或系统通知里已有同内容的全体通知（管理员曾以系统通知发布过相同文案），
	// 不再重复发送，避免「系统通知」里出现两条一模一样的欢迎消息。
	for _, existing := range a.Store.MessagesOf(systemNoticeConvID) {
		if existing == nil || existing.Recalled || existing.Content != content {
			continue
		}
		if existing.TargetUserId == userID || existing.TargetUserId == "" {
			a.Store.Unlock()
			return
		}
	}
	conv := a.Store.EnsureSystemConversationLocked()
	a.Store.Messages = append(a.Store.Messages, msg)
	a.Store.MsgIndexAdd(msg)
	a.Store.markMsgUpsertLocked(msg)
	a.Store.OnNewMessage(msg)
	conv.LastAt = &now
	if f, ok := conv.UserFlags[userID]; ok {
		f.Hidden = false
		f.Muted = false
		f.Folded = false
		conv.UserFlags[userID] = f
	}
	msgCopy := copyMessage(msg)
	a.Store.MarkDirty()
	a.Store.Unlock()
	a.Store.SaveNow()
	if a.Hub != nil {
		a.Hub.SendToUserConnections(userID, "NewMessage", msgCopy)
	}
}
