package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// 增量落盘：只改消息时不再重建/加密整库，未改动的表直接复用上次已落盘的行；重开数据库后数据完整。
func TestStoreIncrementalMessageSaveReusesCleanTables(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	if err := os.MkdirAll(filepath.Join(tmp, "data"), 0o700); err != nil {
		t.Fatal(err)
	}

	s := NewDataStore()
	defer s.Close()
	if s.loadFailed {
		t.Fatal("loadFailed")
	}
	s.Lock()
	s.Users["u1"] = &User{Id: "u1", WxId: "wxu1", Nickname: "A", CreatedAt: Now()}
	s.Users["u2"] = &User{Id: "u2", WxId: "wxu2", Nickname: "B", CreatedAt: Now()}
	conv := newConversation("c1")
	conv.Members = []string{"u1", "u2"}
	s.Conversations["c1"] = conv
	m1 := &Message{Id: "m1", ConversationId: "c1", SenderId: "u1", Type: "text", Content: "one", CreatedAt: Now()}
	s.Messages = append(s.Messages, m1)
	s.MsgIndexAdd(m1)
	s.markMsgUpsertLocked(m1)
	s.MarkDirty()
	s.Unlock()
	s.SaveNow()

	s.persistMu.Lock()
	usersBefore := s.savedRows.rows["users"]
	sessionsBefore := s.savedRows.rows["login_sessions"]
	payloadCacheEntries := len(s.payloadCache)
	s.persistMu.Unlock()

	// 只新增一条消息（走消息高频路径）
	s.Lock()
	m2 := &Message{Id: "m2", ConversationId: "c1", SenderId: "u2", Type: "text", Content: "two", CreatedAt: Now()}
	s.Messages = append(s.Messages, m2)
	s.MsgIndexAdd(m2)
	s.markMsgUpsertLocked(m2)
	s.Unlock()
	s.SaveNow()

	s.persistMu.Lock()
	usersAfter := s.savedRows.rows["users"]
	sessionsAfter := s.savedRows.rows["login_sessions"]
	msgRows := len(s.savedRows.rows["messages"])
	s.persistMu.Unlock()
	if len(usersAfter) != len(usersBefore) || len(sessionsAfter) != len(sessionsBefore) {
		t.Fatal("clean tables lost rows")
	}
	if msgRows != 2 {
		t.Fatalf("messages rows in snapshot = %d, want 2", msgRows)
	}
	// 未改动的表应复用同一份快照 map（未重新 Marshal / 加密）
	if len(usersBefore) > 0 && mapIdentity(usersBefore) != mapIdentity(usersAfter) {
		t.Fatal("users table was rebuilt even though only messages changed")
	}
	if payloadCacheEntries > 0 && len(s.payloadCache) > payloadCacheEntries+4 {
		t.Fatalf("payload cache grew unexpectedly: %d -> %d", payloadCacheEntries, len(s.payloadCache))
	}

	// 删除一条消息后保存
	s.Lock()
	s.ClearConversationMessagesLocked("c1")
	s.Unlock()
	s.SaveNow()
	s.Close()

	s2 := NewDataStore()
	defer s2.Close()
	if len(s2.MessagesOf("c1")) != 0 {
		t.Fatalf("messages should be empty after reopen, got %d", len(s2.MessagesOf("c1")))
	}
	if s2.Users["u1"] == nil || s2.Users["u1"].Nickname != "A" {
		t.Fatal("user data lost after incremental saves")
	}
}

func mapIdentity(m map[string]dbRow) uintptr {
	return reflect.ValueOf(m).Pointer()
}
