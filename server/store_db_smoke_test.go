package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSQLiteMigrationAndReopen(t *testing.T) {
	wd, _ := os.Getwd()
	tmp := t.TempDir()
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)

	dataDir := filepath.Join(tmp, "data")
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	legacy := `{
  "Users": [
    {"Id":"u-1","Phone":"alice","Password":"x","Nickname":"Alice","WxId":"alice","WxIdCustom":true,"Gender":"unknown","Privacy":{},"CreatedAt":"` + now + `"},
    {"Id":"u-2","Phone":"bob","Password":"x","Nickname":"Bob","WxId":"bob","WxIdCustom":true,"Gender":"unknown","Privacy":{},"CreatedAt":"` + now + `"}
  ],
  "Contacts": {"u-1":[{"Id":"ct-1","OtherUserId":"u-2","FirstLetter":"B","Groups":[]}]},
  "Conversations": {"c-1":{"Id":"c-1","Kind":"private","Members":["u-1","u-2"],"MemberId":"u-2","UserFlags":{},"ReadMarks":{},"UnreadCounts":{"u-1":1}}},
  "Messages": [{"Id":"m-1","ConversationId":"c-1","SenderId":"u-2","Type":"text","Content":"hello","CreatedAt":"` + now + `"}],
  "Groups": [{"Id":"g-1","Name":"G","OwnerId":"u-1","Members":[{"UserId":"u-1","Role":"owner"}],"JoinPolicy":"approve","JoinRequests":[],"NoticeReadAt":{},"Polls":[],"Solitaires":[]}],
  "Moments": [{"Id":"mo-1","AuthorId":"u-1","Text":"hi","Images":[],"Scope":"all","Likes":[],"Comments":[],"CreatedAt":"` + now + `"}],
  "FriendRequests": [{"Id":"fr-1","FromUserId":"u-1","ReceiverId":"u-2","Status":"pending","CreatedAt":"` + now + `"}],
  "Favorites": [{"Id":"fa-1","UserId":"u-1","TargetType":"message","TargetId":"m-1","Title":"t","Preview":"p","CreatedAt":"` + now + `"}],
  "Files": [{"Id":"f-1","FileName":"a.txt","Size":3,"ContentType":"text/plain","Path":"` + filepath.ToSlash(filepath.Join(dataDir, "files", "a.txt")) + `","UploaderId":"u-1","Kind":"file","CreatedAt":"` + now + `"}],
  "LoginSessions": {"u-1":[{"Id":"sid-1","Device":"ua","LastIp":"127.0.0.1","RefreshToken":"raw-token-should-hash","CreatedAt":"` + now + `","LastSeen":"` + now + `"}]}
}`
	if err := os.WriteFile(filepath.Join(dataDir, "store.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	s := NewDataStore()
	if s.loadFailed {
		t.Fatal("loadFailed unexpectedly true")
	}
	if _, ok := s.Users["u-1"]; !ok {
		t.Fatal("user not migrated")
	}
	if got := len(s.MessagesOf("c-1")); got != 1 {
		t.Fatalf("messages not migrated: %d", got)
	}
	if s.GetMessageById("m-1") == nil {
		t.Fatal("message index missing")
	}
	if len(s.Groups) != 1 || len(s.Moments) != 1 || len(s.Favorites) != 1 || len(s.Files) != 1 {
		t.Fatal("collections not migrated")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "store.json.bak")); err != nil {
		t.Fatal("legacy backup missing")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "chat.db")); err != nil {
		t.Fatal("chat.db missing")
	}
	s.Lock()
	s.Users["u-1"].Nickname = "Alice2"
	s.MarkDirty() // 改了用户表，需显式标脏（markMsgUpsertLocked 现在只标消息/会话表）
	m2 := &Message{Id: "m-2", ConversationId: "c-1", SenderId: "u-1", Type: "text", Content: "world", CreatedAt: Now()}
	s.Messages = append(s.Messages, m2)
	s.MsgIndexAdd(m2)
	s.markMsgUpsertLocked(m2)
	s.Unlock()
	s.SaveNow()
	s.Close()

	s2 := NewDataStore()
	defer s2.Close()
	if got := s2.Users["u-1"].Nickname; got != "Alice2" {
		t.Fatalf("nickname not persisted: %q", got)
	}
	if got := len(s2.MessagesOf("c-1")); got != 2 {
		t.Fatalf("message count after reopen = %d", got)
	}
	if s2.GetMessageById("m-2") == nil {
		t.Fatal("new message missing after reopen")
	}
	if forgot := HashRefreshToken("raw-token-should-hash"); s2.RefreshTokens[forgot] == nil || s2.RefreshTokens[forgot].UserId != "u-1" {
		t.Fatal("refresh token not restored after reopen")
	}
	if s2.FindSessionIdByToken("raw-token-should-hash") != "sid-1" {
		t.Fatal("refresh token session index not restored after reopen")
	}
	if s2.Users["u-1"].Privacy == nil {
		t.Fatal("privacy map not normalized")
	}
	s2.Lock()
	s2.ClearConversationMessagesLocked("c-1")
	s2.Unlock()
	s2.SaveNow()
	s2.Close()
	s3 := NewDataStore()
	defer s3.Close()
	if got := len(s3.MessagesOf("c-1")); got != 0 {
		t.Fatalf("messages not deleted after reopen: %d", got)
	}
	var n int
	_ = s3.db.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n)
	if n != 0 {
		t.Fatalf("messages table still has %d rows", n)
	}
}
