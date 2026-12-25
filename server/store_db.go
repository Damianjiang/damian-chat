package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const dbSchemaVersion = "1"

type dbRow struct {
	key     string
	pkArgs  []any
	vals    []any
	payload []byte
}

type dbSnapshot struct {
	rows    map[string]map[string]dbRow
	removes map[string]bool
	requeue *msgPending
}

type msgPending struct {
	upsert map[string]*Message
	remove map[string]bool
}

type dbPayloadCache struct {
	hash   [32]byte
	sealed []byte
}

type dbTableDef struct {
	name      string
	cols      []string
	pk        []string
	upsertSQL string
	deleteSQL string
}

var dbTableDefs = buildDBTableDefs()

func buildDBTableDefs() []*dbTableDef {
	mk := func(name string, pk, cols []string) *dbTableDef {
		ph := func(n int) string {
			return strings.TrimSuffix(strings.Repeat("?,", n), ",")
		}
		set := make([]string, 0, len(cols)-len(pk))
		for _, c := range cols {
			isPK := false
			for _, p := range pk {
				if p == c {
					isPK = true
					break
				}
			}
			if !isPK {
				set = append(set, c+"=excluded."+c)
			}
		}
		where := make([]string, 0, len(pk))
		for _, p := range pk {
			where = append(where, p+"=?")
		}
		return &dbTableDef{
			name:      name,
			cols:      cols,
			pk:        pk,
			upsertSQL: "INSERT INTO " + name + " (" + strings.Join(cols, ",") + ") VALUES (" + ph(len(cols)) + ") ON CONFLICT(" + strings.Join(pk, ",") + ") DO UPDATE SET " + strings.Join(set, ","),
			deleteSQL: "DELETE FROM " + name + " WHERE " + strings.Join(where, " AND "),
		}
	}
	return []*dbTableDef{
		mk("users", []string{"id"}, []string{"id", "wx_id", "payload"}),
		mk("contacts", []string{"user_id"}, []string{"user_id", "payload"}),
		mk("conversations", []string{"id"}, []string{"id", "kind", "payload"}),
		mk("messages", []string{"id"}, []string{"id", "conversation_id", "created_at", "payload"}),
		mk("groups", []string{"id"}, []string{"id", "payload"}),
		mk("moments", []string{"id"}, []string{"id", "author_id", "created_at", "payload"}),
		mk("friend_requests", []string{"id"}, []string{"id", "status", "payload"}),
		mk("favorites", []string{"id"}, []string{"id", "user_id", "payload"}),
		mk("files", []string{"id"}, []string{"id", "uploader_id", "payload"}),
		mk("login_sessions", []string{"user_id", "id"}, []string{"user_id", "id", "payload"}),
	}
}

func newDBSnapshot() *dbSnapshot {
	s := &dbSnapshot{rows: make(map[string]map[string]dbRow, len(dbTableDefs)), removes: map[string]bool{}}
	for _, td := range dbTableDefs {
		s.rows[td.name] = make(map[string]dbRow)
	}
	return s
}

func rowSingle(key, id string, extra []any, payload []byte) dbRow {
	vals := make([]any, 0, 2+len(extra))
	vals = append(vals, id)
	vals = append(vals, extra...)
	vals = append(vals, payload)
	return dbRow{key: key, pkArgs: []any{id}, vals: vals, payload: payload}
}

func rowSession(userID, sid string, payload []byte) dbRow {
	return dbRow{
		key:     userID + "\x00" + sid,
		pkArgs:  []any{userID, sid},
		vals:    []any{userID, sid, payload},
		payload: payload,
	}
}

func dbTime(t Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Time.UTC().Format(time.RFC3339Nano)
}

func openChatDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	// 单连接：本地单进程写入，避免多连接争用 SQLITE_BUSY，同时保证 PRAGMA 对所有操作生效。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	for _, p := range []string{
		"PRAGMA busy_timeout=8000",
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
		"PRAGMA foreign_keys=ON",
		"PRAGMA temp_store=MEMORY",
		"PRAGMA cache_size=-16000",
	} {
		if _, err := db.ExecContext(ctx, p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("%s: %w", p, err)
		}
	}
	return db, nil
}

func initChatSchema(db *sql.DB) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS users (
			id TEXT PRIMARY KEY,
			wx_id TEXT,
			payload BLOB NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_users_wx_id ON users(wx_id)`,
		`CREATE TABLE IF NOT EXISTS contacts (
			user_id TEXT PRIMARY KEY,
			payload BLOB NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS conversations (
			id TEXT PRIMARY KEY,
			kind TEXT,
			payload BLOB NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS messages (
			id TEXT PRIMARY KEY,
			conversation_id TEXT NOT NULL,
			created_at TEXT NOT NULL,
			payload BLOB NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_messages_conv_time ON messages(conversation_id, created_at)`,
		`CREATE TABLE IF NOT EXISTS groups (
			id TEXT PRIMARY KEY,
			payload BLOB NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS moments (
			id TEXT PRIMARY KEY,
			author_id TEXT,
			created_at TEXT,
			payload BLOB NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_moments_author ON moments(author_id)`,
		`CREATE TABLE IF NOT EXISTS friend_requests (
			id TEXT PRIMARY KEY,
			status TEXT,
			payload BLOB NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS favorites (
			id TEXT PRIMARY KEY,
			user_id TEXT,
			payload BLOB NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_favorites_user ON favorites(user_id)`,
		`CREATE TABLE IF NOT EXISTS files (
			id TEXT PRIMARY KEY,
			uploader_id TEXT,
			payload BLOB NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS login_sessions (
			user_id TEXT NOT NULL,
			id TEXT NOT NULL,
			payload BLOB NOT NULL,
			PRIMARY KEY (user_id, id)
		)`,
	}
	for _, q := range stmts {
		if _, err := db.Exec(q); err != nil {
			return err
		}
	}
	return nil
}

func dbMetaGet(db *sql.DB, key string) (string, error) {
	var v string
	err := db.QueryRow(`SELECT value FROM meta WHERE key=?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func dbMetaSet(db *sql.DB, key, value string) error {
	_, err := db.Exec(`INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

func dbHasRows(db *sql.DB) (bool, error) {
	for _, name := range []string{"users", "contacts", "conversations", "messages", "groups", "moments", "friend_requests", "favorites", "files", "login_sessions"} {
		var one int
		if err := db.QueryRow("SELECT EXISTS(SELECT 1 FROM " + name + " LIMIT 1)").Scan(&one); err != nil {
			return false, err
		}
		if one == 1 {
			return true, nil
		}
	}
	return false, nil
}

func readLegacyStoreFile(path string) (*StoreSnapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var snap StoreSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return nil, err
	}
	return &snap, nil
}

func (s *DataStore) initStorage() {
	s.dbPath = filepath.Join(s.dir, "chat.db")
	s.legacyPath = filepath.Join(s.dir, "store.json")
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		log.Fatalf("[DataStore] 无法创建数据目录 %s：%v", s.dir, err)
	}
	db, err := openChatDB(s.dbPath)
	if err != nil {
		log.Fatalf("[DataStore] 无法打开数据库 %s：%v", s.dbPath, err)
	}
	s.db = db
	restrictToOwner(s.dbPath)
	if err := initChatSchema(db); err != nil {
		_ = db.Close()
		log.Fatalf("[DataStore] 初始化数据库表失败：%v", err)
	}
	hasRows, err := dbHasRows(db)
	if err != nil {
		_ = db.Close()
		log.Fatalf("[DataStore] 检查数据库失败：%v", err)
	}
	schemaVer, _ := dbMetaGet(db, "schema_version")
	legacyDone, _ := dbMetaGet(db, "legacy_migrated")
	legacyExists := false
	if st, statErr := os.Stat(s.legacyPath); statErr == nil && !st.IsDir() {
		legacyExists = true
	} else if statErr != nil && !os.IsNotExist(statErr) {
		s.loadFailed = true
		fmt.Fprintf(os.Stderr, "[DataStore] 严重：无法读取 %s（%v），本次以空数据启动，已拒绝写入数据库。请修复权限后重启。\n", s.legacyPath, statErr)
		return
	}
	legacyFilesPath := filepath.Join(s.dir, "files.json")
	legacyFilesExists := false
	if st, statErr := os.Stat(legacyFilesPath); statErr == nil && !st.IsDir() {
		legacyFilesExists = true
	}

	if schemaVer != "" || legacyDone == "1" || hasRows {
		if hasRows {
			changed, loadErr := s.loadFromSQLite()
			if loadErr != nil {
				_ = db.Close()
				log.Fatalf("[DataStore] 读取数据库失败：%v", loadErr)
			}
			if schemaVer != dbSchemaVersion {
				if err := dbMetaSet(db, "schema_version", dbSchemaVersion); err != nil {
					log.Printf("[DataStore] 写入 schema_version 失败：%v", err)
				}
			}
			if legacyDone != "1" {
				_ = dbMetaSet(db, "legacy_migrated", "1")
			}
			if changed {
				s.SaveNow()
			}
			if legacyExists {
				s.backupLegacyPath(s.legacyPath)
			}
			if legacyFilesExists {
				s.backupLegacyPath(legacyFilesPath)
			}
			return
		}
		if legacyDone == "1" {
			s.savedRows = newDBSnapshot()
			if schemaVer == "" {
				_ = dbMetaSet(db, "schema_version", dbSchemaVersion)
			}
			if legacyExists {
				s.backupLegacyPath(s.legacyPath)
			}
			if legacyFilesExists {
				s.backupLegacyPath(legacyFilesPath)
			}
			return
		}
	}

	if !legacyExists && !legacyFilesExists {
		if err := dbMetaSet(db, "legacy_migrated", "1"); err != nil {
			_ = db.Close()
			log.Fatalf("[DataStore] 初始化数据库元信息失败：%v", err)
		}
		if err := dbMetaSet(db, "schema_version", dbSchemaVersion); err != nil {
			_ = db.Close()
			log.Fatalf("[DataStore] 初始化数据库元信息失败：%v", err)
		}
		s.savedRows = newDBSnapshot()
		return
	}

	if legacyExists {
		snap, readErr := readLegacyStoreFile(s.legacyPath)
		if readErr != nil {
			s.loadFailed = true
			fmt.Fprintf(os.Stderr, "[DataStore] store.json 解析失败，已拒绝写入数据库（原文件未改动）：%v\n", readErr)
			return
		}
		_ = s.applyLegacySnapshot(snap)
	}
	if legacyFilesExists {
		rawFiles, readErr := os.ReadFile(legacyFilesPath)
		if readErr != nil {
			fmt.Fprintf(os.Stderr, "[DataStore] 警告：读取旧 files.json 失败（%v），仅使用 store.json 中的文件记录。\n", readErr)
		} else {
			var list []*FileMeta
			if json.Unmarshal(rawFiles, &list) != nil {
				fmt.Fprintf(os.Stderr, "[DataStore] 警告：旧 files.json 解析失败，仅使用 store.json 中的文件记录。\n")
			} else {
				for _, fm := range list {
					if fm != nil && fm.Id != "" {
						if _, exists := s.Files[fm.Id]; !exists {
							s.Files[fm.Id] = fm
						}
					}
				}
			}
		}
	}
	payloadSnap, ver, buildErr := s.buildDBSnapshotLocked()
	if buildErr != nil {
		_ = db.Close()
		log.Fatalf("[DataStore] 旧数据序列化失败：%v", buildErr)
	}
	if err := s.flushDBSnapshot(payloadSnap, ver); err != nil {
		_ = db.Close()
		log.Fatalf("[DataStore] 旧数据迁移到数据库失败：%v（原文件未改动）", err)
	}
	if err := dbMetaSet(db, "legacy_migrated", "1"); err != nil {
		_ = db.Close()
		log.Fatalf("[DataStore] 迁移后写入元信息失败：%v", err)
	}
	if err := dbMetaSet(db, "schema_version", dbSchemaVersion); err != nil {
		_ = db.Close()
		log.Fatalf("[DataStore] 迁移后写入元信息失败：%v", err)
	}
	if legacyExists {
		s.backupLegacyPath(s.legacyPath)
	}
	if legacyFilesExists {
		s.backupLegacyPath(legacyFilesPath)
	}
	fmt.Printf("[DataStore] 已完成旧数据到 SQLite 数据库的迁移：%s\n", s.dbPath)
}

func (s *DataStore) backupLegacyPath(path string) {
	backup := path + ".bak"
	_ = os.Remove(backup)
	if err := os.Rename(path, backup); err != nil {
		fmt.Fprintf(os.Stderr, "[DataStore] 警告：旧文件 %s 备份改名失败（%v），数据库已独立存储，不影响运行。\n", filepath.Base(path), err)
		return
	}
	fmt.Printf("[DataStore] 旧文件 %s 已备份为 %s\n", filepath.Base(path), filepath.Base(backup))
}

func (s *DataStore) applyLegacySnapshot(snap *StoreSnapshot) bool {
	changed := false
	for _, u := range snap.Users {
		if u == nil || u.Id == "" {
			continue
		}
		if u.Privacy == nil {
			u.Privacy = map[string]bool{}
		}
		if u.Gender == "" {
			u.Gender = "unknown"
		}
		if u.WxId == "" {
			u.WxId = "wx" + newID()[:8]
			changed = true
		}
		s.Users[u.Id] = u
	}
	for k, list := range snap.LoginSessions {
		if list == nil {
			list = []*LoginSession{}
		}
		s.LoginSessions[k] = list
		for _, ls := range list {
			if ls == nil {
				continue
			}
			if ls.RefreshToken != "" && !isHashedRefresh(ls.RefreshToken) {
				ls.RefreshToken = HashRefreshToken(ls.RefreshToken)
				changed = true
			}
			if ls.RefreshExpiresAt.IsZero() {
				base := ls.LastSeen.Time
				if base.IsZero() {
					base = ls.CreatedAt.Time
				}
				ls.RefreshExpiresAt = Time{Time: base.Add(refreshTokenTTL)}
			}
			if ls.RefreshToken != "" {
				s.loginIndex[ls.RefreshToken] = ls.Id
				s.RefreshTokens[ls.RefreshToken] = &RefreshToken{
					Value:     ls.RefreshToken,
					UserId:    k,
					ExpiresAt: ls.RefreshExpiresAt,
				}
			}
		}
	}
	for k, list := range snap.Contacts {
		if list == nil {
			list = []*Contact{}
		}
		s.Contacts[k] = list
	}
	for k, c := range snap.Conversations {
		if c == nil {
			c = newConversation(k)
		}
		if c.UserFlags == nil {
			c.UserFlags = map[string]UserConvFlags{}
		}
		if c.ReadMarks == nil {
			c.ReadMarks = map[string]Time{}
		}
		if c.UnreadCounts == nil {
			c.UnreadCounts = map[string]int{}
		}
		if c.Members == nil {
			c.Members = []string{}
		}
		if c.Id == "" {
			c.Id = k
		}
		s.Conversations[k] = c
	}
	s.Messages = []*Message{}
	for _, m := range snap.Messages {
		if m == nil {
			continue
		}
		s.Messages = append(s.Messages, m)
	}
	for _, g := range snap.Groups {
		if g == nil || g.Id == "" {
			continue
		}
		g.normalize()
		s.Groups[g.Id] = g
	}
	s.Moments = []*Moment{}
	for _, m := range snap.Moments {
		if m == nil {
			continue
		}
		m.normalize()
		s.Moments = append(s.Moments, m)
	}
	s.FriendRequests = []*FriendRequest{}
	for _, r := range snap.FriendRequests {
		if r != nil {
			s.FriendRequests = append(s.FriendRequests, r)
		}
	}
	s.Favorites = []*Favorite{}
	for _, f := range snap.Favorites {
		if f != nil {
			s.Favorites = append(s.Favorites, f)
		}
	}
	for _, f := range snap.Files {
		if f != nil && f.Id != "" {
			s.Files[f.Id] = f
		}
	}
	if s.msgUpsert == nil {
		s.msgUpsert = map[string]*Message{}
	}
	for _, m := range s.Messages {
		s.MsgIndexAdd(m)
		if m != nil && m.Id != "" {
			s.msgUpsert[m.Id] = m
		}
	}
	return changed
}

func (s *DataStore) loadFromSQLite() (bool, error) {
	changed := false
	rawSnap := newDBSnapshot()
	rowsMap := rawSnap.rows

	rows, err := s.db.Query(`SELECT id, COALESCE(wx_id,''), payload FROM users ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id, wxID string
		var payload []byte
		if err := rows.Scan(&id, &wxID, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("users", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("users: %w", err)
		}
		var u User
		if err := json.Unmarshal(payload, &u); err != nil {
			rows.Close()
			return false, fmt.Errorf("users %s: %w", id, err)
		}
		if u.Id == "" {
			u.Id = id
		}
		if u.Privacy == nil {
			u.Privacy = map[string]bool{}
		}
		if u.Gender == "" {
			u.Gender = "unknown"
		}
		if u.WxId == "" {
			u.WxId = "wx" + newID()[:8]
			changed = true
		}
		s.Users[u.Id] = &u
		rowsMap["users"][id] = rowSingle(id, id, []any{wxID}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT user_id, payload FROM contacts ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var uid string
		var payload []byte
		if err := rows.Scan(&uid, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("contacts", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("contacts: %w", err)
		}
		var list []*Contact
		if err := json.Unmarshal(payload, &list); err != nil {
			rows.Close()
			return false, fmt.Errorf("contacts %s: %w", uid, err)
		}
		if list == nil {
			list = []*Contact{}
		}
		s.Contacts[uid] = list
		rowsMap["contacts"][uid] = rowSingle(uid, uid, nil, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, payload FROM conversations ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("conversations", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("conversations: %w", err)
		}
		var c Conversation
		if err := json.Unmarshal(payload, &c); err != nil {
			rows.Close()
			return false, fmt.Errorf("conversations %s: %w", id, err)
		}
		if c.Id == "" {
			c.Id = id
		}
		if c.UserFlags == nil {
			c.UserFlags = map[string]UserConvFlags{}
		}
		if c.ReadMarks == nil {
			c.ReadMarks = map[string]Time{}
		}
		if c.UnreadCounts == nil {
			c.UnreadCounts = map[string]int{}
		}
		if c.Members == nil {
			c.Members = []string{}
		}
		s.Conversations[id] = &c
		rowsMap["conversations"][id] = rowSingle(id, id, []any{c.Kind}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, conversation_id, created_at, payload FROM messages ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	s.Messages = []*Message{}
	for rows.Next() {
		var id, convID, createdAt string
		var payload []byte
		if err := rows.Scan(&id, &convID, &createdAt, &payload); err != nil {
			rows.Close()
			return false, err
		}
		rawPayload := payload
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("messages", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("messages: %w", err)
		}
		var m Message
		if err := json.Unmarshal(payload, &m); err != nil {
			rows.Close()
			return false, fmt.Errorf("messages %s: %w", id, err)
		}
		if m.Id == "" {
			m.Id = id
		}
		if m.ConversationId == "" {
			m.ConversationId = convID
		}
		s.Messages = append(s.Messages, &m)
		s.MsgIndexAdd(&m)
		if !bytes.HasPrefix(rawPayload, []byte(dbPayloadMagic)) {
			if s.msgUpsert == nil {
				s.msgUpsert = map[string]*Message{}
			}
			s.msgUpsert[id] = &m
		}
		rowsMap["messages"][id] = rowSingle(id, id, []any{convID, createdAt}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, payload FROM groups ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("groups", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("groups: %w", err)
		}
		var g Group
		if err := json.Unmarshal(payload, &g); err != nil {
			rows.Close()
			return false, fmt.Errorf("groups %s: %w", id, err)
		}
		if g.Id == "" {
			g.Id = id
		}
		g.normalize()
		s.Groups[g.Id] = &g
		rowsMap["groups"][id] = rowSingle(id, id, nil, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, payload FROM moments ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	s.Moments = []*Moment{}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("moments", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("moments: %w", err)
		}
		var m Moment
		if err := json.Unmarshal(payload, &m); err != nil {
			rows.Close()
			return false, fmt.Errorf("moments %s: %w", id, err)
		}
		if m.Id == "" {
			m.Id = id
		}
		m.normalize()
		s.Moments = append(s.Moments, &m)
		rowsMap["moments"][id] = rowSingle(id, id, []any{m.AuthorId, dbTime(m.CreatedAt)}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, payload FROM friend_requests ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	s.FriendRequests = []*FriendRequest{}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("friend_requests", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("friend_requests: %w", err)
		}
		var r FriendRequest
		if err := json.Unmarshal(payload, &r); err != nil {
			rows.Close()
			return false, fmt.Errorf("friend_requests %s: %w", id, err)
		}
		if r.Id == "" {
			r.Id = id
		}
		s.FriendRequests = append(s.FriendRequests, &r)
		rowsMap["friend_requests"][id] = rowSingle(id, id, []any{r.Status}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, payload FROM favorites ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	s.Favorites = []*Favorite{}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("favorites", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("favorites: %w", err)
		}
		var f Favorite
		if err := json.Unmarshal(payload, &f); err != nil {
			rows.Close()
			return false, fmt.Errorf("favorites %s: %w", id, err)
		}
		if f.Id == "" {
			f.Id = id
		}
		s.Favorites = append(s.Favorites, &f)
		rowsMap["favorites"][id] = rowSingle(id, id, []any{f.UserId}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT id, payload FROM files ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var id string
		var payload []byte
		if err := rows.Scan(&id, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("files", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("files: %w", err)
		}
		var f FileMeta
		if err := json.Unmarshal(payload, &f); err != nil {
			rows.Close()
			return false, fmt.Errorf("files %s: %w", id, err)
		}
		if f.Id == "" {
			f.Id = id
		}
		s.Files[f.Id] = &f
		rowsMap["files"][id] = rowSingle(id, id, []any{f.UploaderId}, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	rows, err = s.db.Query(`SELECT user_id, id, payload FROM login_sessions ORDER BY rowid`)
	if err != nil {
		return false, err
	}
	for rows.Next() {
		var uid, sid string
		var payload []byte
		if err := rows.Scan(&uid, &sid, &payload); err != nil {
			rows.Close()
			return false, err
		}
		if !bytes.HasPrefix(payload, []byte(dbPayloadMagic)) {
			changed = true
		}
		payload, err = openDBPayload("login_sessions", payload)
		if err != nil {
			rows.Close()
			return false, fmt.Errorf("login_sessions: %w", err)
		}
		var ls LoginSession
		if err := json.Unmarshal(payload, &ls); err != nil {
			rows.Close()
			return false, fmt.Errorf("login_sessions %s/%s: %w", uid, sid, err)
		}
		if ls.Id == "" {
			ls.Id = sid
		}
		if ls.RefreshToken != "" && !isHashedRefresh(ls.RefreshToken) {
			ls.RefreshToken = HashRefreshToken(ls.RefreshToken)
			changed = true
		}
		if ls.RefreshExpiresAt.IsZero() {
			base := ls.LastSeen.Time
			if base.IsZero() {
				base = ls.CreatedAt.Time
			}
			ls.RefreshExpiresAt = Time{Time: base.Add(refreshTokenTTL)}
		}
		s.LoginSessions[uid] = append(s.LoginSessions[uid], &ls)
		if ls.RefreshToken != "" {
			s.loginIndex[ls.RefreshToken] = ls.Id
			s.RefreshTokens[ls.RefreshToken] = &RefreshToken{
				Value:     ls.RefreshToken,
				UserId:    uid,
				ExpiresAt: ls.RefreshExpiresAt,
			}
		}
		rowsMap["login_sessions"][uid+"\x00"+sid] = rowSession(uid, sid, payload)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return false, err
	}
	rows.Close()

	s.savedRows = rawSnap
	return changed, nil
}

func (s *DataStore) buildDBSnapshotLocked() (*dbSnapshot, uint64, error) {
	dirtyAll, dirtySet := s.takeDirtyTables()
	if s.savedRows == nil {
		dirtyAll = true
	}
	need := func(table string) bool {
		if dirtyAll {
			return true
		}
		return dirtySet[table]
	}
	if len(s.msgUpsert) > 0 || len(s.msgRemove) > 0 {
		need = func(table string) bool {
			return table == "messages" || table == "conversations" || dirtyAll || dirtySet[table]
		}
	}

	snap := newDBSnapshot()
	r := snap.rows
	// 未改动的表直接复用上一次落盘的快照行（已序列化、已加密），不再重复 Marshal + AES-GCM。
	if !dirtyAll && s.savedRows != nil {
		for _, td := range dbTableDefs {
			if !need(td.name) {
				if prev, ok := s.savedRows.rows[td.name]; ok {
					r[td.name] = prev
				}
			}
		}
	}
	marshalRow := func(table string, key string, row func(payload []byte) dbRow, v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		enc, err := s.cachedSealLocked(table, key, b)
		if err != nil {
			return err
		}
		r[table][key] = row(enc)
		return nil
	}
	if need("users") {
		for _, u := range s.Users {
			if u == nil || u.Id == "" {
				continue
			}
			if err := marshalRow("users", u.Id, func(b []byte) dbRow {
				return rowSingle(u.Id, u.Id, []any{u.WxId}, b)
			}, u); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("contacts") {
		for uid, list := range s.Contacts {
			if list == nil {
				list = []*Contact{}
			}
			if err := marshalRow("contacts", uid, func(b []byte) dbRow {
				return rowSingle(uid, uid, nil, b)
			}, list); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("conversations") {
		for cid, c := range s.Conversations {
			if c == nil {
				continue
			}
			if err := marshalRow("conversations", cid, func(b []byte) dbRow {
				return rowSingle(cid, cid, []any{c.Kind}, b)
			}, c); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("messages") {
		// 消息表按增量（msgUpsert / msgRemove）写入：无论是否全量重建，未改动的消息都沿用上次已落盘的行。
		if s.savedRows != nil {
			if prev, ok := s.savedRows.rows["messages"]; ok {
				for k, v := range prev {
					if _, removed := s.msgRemove[k]; removed {
						continue
					}
					if _, updated := s.msgUpsert[k]; updated {
						continue
					}
					r["messages"][k] = v
				}
			}
		}
		for id, m := range s.msgUpsert {
			if m == nil || id == "" {
				continue
			}
			argsExtra := []any{m.ConversationId, dbTime(m.CreatedAt)}
			b, err := json.Marshal(m)
			if err != nil {
				return nil, 0, err
			}
			enc, err := sealDBPayload("messages", b)
			if err != nil {
				return nil, 0, err
			}
			r["messages"][id] = rowSingle(id, id, argsExtra, enc)
		}
	}
	snap.removes = s.msgRemove
	snap.requeue = &msgPending{upsert: s.msgUpsert, remove: s.msgRemove}
	s.msgUpsert = map[string]*Message{}
	s.msgRemove = map[string]bool{}
	if need("groups") {
		for _, g := range s.Groups {
			if g == nil || g.Id == "" {
				continue
			}
			if err := marshalRow("groups", g.Id, func(b []byte) dbRow {
				return rowSingle(g.Id, g.Id, nil, b)
			}, g); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("moments") {
		for _, m := range s.Moments {
			if m == nil || m.Id == "" {
				continue
			}
			if err := marshalRow("moments", m.Id, func(b []byte) dbRow {
				return rowSingle(m.Id, m.Id, []any{m.AuthorId, dbTime(m.CreatedAt)}, b)
			}, m); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("friend_requests") {
		for _, fr := range s.FriendRequests {
			if fr == nil || fr.Id == "" {
				continue
			}
			if err := marshalRow("friend_requests", fr.Id, func(b []byte) dbRow {
				return rowSingle(fr.Id, fr.Id, []any{fr.Status}, b)
			}, fr); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("favorites") {
		for _, f := range s.Favorites {
			if f == nil || f.Id == "" {
				continue
			}
			if err := marshalRow("favorites", f.Id, func(b []byte) dbRow {
				return rowSingle(f.Id, f.Id, []any{f.UserId}, b)
			}, f); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("files") {
		for _, f := range s.Files {
			if f == nil || f.Id == "" {
				continue
			}
			if err := marshalRow("files", f.Id, func(b []byte) dbRow {
				return rowSingle(f.Id, f.Id, []any{f.UploaderId}, b)
			}, f); err != nil {
				return nil, 0, err
			}
		}
	}
	if need("login_sessions") {
		for uid, list := range s.LoginSessions {
			for _, ls := range list {
				if ls == nil || ls.Id == "" {
					continue
				}
				key := uid + "\x00" + ls.Id
				if err := marshalRow("login_sessions", key, func(b []byte) dbRow {
					return rowSession(uid, ls.Id, b)
				}, ls); err != nil {
					return nil, 0, err
				}
			}
		}
	}
	s.saveSeq++
	return snap, s.saveSeq, nil
}

func (s *DataStore) flushDBSnapshot(snap *dbSnapshot, version uint64) error {
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	if s.closed || s.db == nil {
		return errors.New("数据库已关闭")
	}
	if version != 0 && version < s.savedSeq {
		return nil
	}
	if s.savedRows == nil {
		s.savedRows = newDBSnapshot()
	}
	type dbOp struct {
		td     *dbTableDef
		upsert bool
		row    dbRow
	}
	var ops []dbOp
	for _, td := range dbTableDefs {
		cur := snap.rows[td.name]
		prev := s.savedRows.rows[td.name]
		for key, row := range cur {
			old, ok := prev[key]
			if !ok || !bytes.Equal(old.payload, row.payload) {
				ops = append(ops, dbOp{td: td, upsert: true, row: row})
			}
		}
		for key, old := range prev {
			if _, ok := cur[key]; !ok {
				ops = append(ops, dbOp{td: td, upsert: false, row: old})
			}
		}
	}
	if len(ops) == 0 {
		s.savedRows = snap
		if version > s.savedSeq {
			s.savedSeq = version
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()
	stmts := make(map[string]*sql.Stmt, 8)
	defer func() {
		for _, st := range stmts {
			_ = st.Close()
		}
	}()
	prep := func(key, query string) (*sql.Stmt, error) {
		if st, ok := stmts[key]; ok {
			return st, nil
		}
		st, err := tx.PrepareContext(ctx, query)
		if err != nil {
			return nil, err
		}
		stmts[key] = st
		return st, nil
	}
	for _, op := range ops {
		var st *sql.Stmt
		var args []any
		if op.upsert {
			st, err = prep(op.td.name+"|u", op.td.upsertSQL)
			args = op.row.vals
		} else {
			st, err = prep(op.td.name+"|d", op.td.deleteSQL)
			args = op.row.pkArgs
		}
		if err != nil {
			return err
		}
		if _, err := st.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("%s 写入失败: %w", op.td.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	committed = true
	// 已删除的行不再保留加密缓存，避免缓存随历史数据无限增长。
	if s.payloadCache != nil {
		for _, op := range ops {
			if !op.upsert {
				delete(s.payloadCache, op.td.name+"\x00"+op.row.key)
			}
		}
	}
	s.savedRows = snap
	if version > s.savedSeq {
		s.savedSeq = version
	}
	return nil
}

func (s *DataStore) SaveNow() {
	if s.loadFailed {
		fmt.Fprintf(os.Stderr, "[DataStore] 已跳过保存：启动时数据加载失败，拒绝以空数据覆盖数据库。\n")
		return
	}
	s.mu.Lock()
	snap, ver, err := s.buildDBSnapshotLocked()
	s.mu.Unlock()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DataStore] 数据库快照序列化失败：%v\n", err)
		return
	}
	if err := s.flushDBSnapshot(snap, ver); err != nil {
		fmt.Fprintf(os.Stderr, "[DataStore] 严重：数据库写入失败（%v），本次变更未持久化，将在下次保存时重试\n", err)
		s.requeueMsgPending(snap.requeue)
		s.MarkDirty()
	}
}

func (s *DataStore) saveNowLocked() {
	if s.loadFailed {
		return
	}
	snap, ver, err := s.buildDBSnapshotLocked()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[DataStore] 数据库快照序列化失败：%v\n", err)
		return
	}
	if err := s.flushDBSnapshot(snap, ver); err != nil {
		fmt.Fprintf(os.Stderr, "[DataStore] 严重：数据库写入失败（%v），本次变更未持久化，将在下次保存时重试\n", err)
		s.requeueMsgPendingLocked(snap.requeue)
		s.MarkDirty()
	}
}

// MarkDirty 标记「所有表」需要在下次落盘时重建快照（保守路径，兼容无法确定改了哪张表的调用方）。
func (s *DataStore) MarkDirty() {
	s.markDirty(nil)
}

// MarkDirtyOf 只标记指定表为脏：消息等高频写入只重建对应表，显著降低 CPU 与内存分配。
func (s *DataStore) MarkDirtyOf(tables ...string) {
	if len(tables) == 0 {
		s.MarkDirty()
		return
	}
	s.markDirty(tables)
}

func (s *DataStore) markDirty(tables []string) {
	s.dirtyMu.Lock()
	defer s.dirtyMu.Unlock()
	if s.closing {
		return
	}
	if len(tables) == 0 {
		s.dirtyAll = true
	} else if !s.dirtyAll {
		if s.dirtyTables == nil {
			s.dirtyTables = make(map[string]bool, len(tables))
		}
		for _, t := range tables {
			s.dirtyTables[t] = true
		}
	}
	if s.dirtyTimer == nil {
		s.dirtyTimer = time.AfterFunc(750*time.Millisecond, func() {
			s.dirtyMu.Lock()
			s.dirtyTimer = nil
			closing := s.closing
			s.dirtyMu.Unlock()
			if !closing {
				s.SaveNow()
			}
		})
	}
}

// takeDirtyTables 取出并清空本轮脏表标记；all=true 表示所有表都要重建。
func (s *DataStore) takeDirtyTables() (all bool, set map[string]bool) {
	s.dirtyMu.Lock()
	defer s.dirtyMu.Unlock()
	all = s.dirtyAll
	set = s.dirtyTables
	s.dirtyAll = false
	s.dirtyTables = nil
	return
}

func (s *DataStore) Close() {
	s.persistMu.Lock()
	if s.closed {
		s.persistMu.Unlock()
		return
	}
	s.persistMu.Unlock()
	s.dirtyMu.Lock()
	s.closing = true
	if s.dirtyTimer != nil {
		s.dirtyTimer.Stop()
		s.dirtyTimer = nil
	}
	s.dirtyMu.Unlock()
	if !s.loadFailed {
		s.SaveNow()
	}
	s.persistMu.Lock()
	defer s.persistMu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	if s.db != nil {
		_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
		_ = s.db.Close()
		s.db = nil
	}
}
