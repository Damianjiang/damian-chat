package main

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

/*
Locking rules:

  - Store.mu guards all persisted collections and indexes; callers use a.Store.Lock() / Unlock().
  - Internal locking, safe to call directly:
      SaveNow, MarkDirty, ClearConversationMessages, PruneOldMessages, PruneTransient,
      RegisterConnectionWithinCaps, MarkConnected, MarkDisconnected, KickConnections,
      ConnectionsOf, OnlineUsers, SaveNowAsync
  - All other methods require the caller to hold Store.Lock() (BindSession/EndSession/RemoveUser/
    AddMutualContact/GetOrCreatePairConversation/MarkRead/MsgIndexAdd/...).
  - Must hold lock and do not lock internally: saveNowLocked, EndAllSessions, RemoveUser, ClearConversationMessagesLocked.
*/

type StoreSnapshot struct {
	Users          []*User                    `json:"Users"`
	Contacts       map[string][]*Contact      `json:"Contacts"`
	Conversations  map[string]*Conversation   `json:"Conversations"`
	Messages       []*Message                 `json:"Messages"`
	Groups         []*Group                   `json:"Groups"`
	Moments        []*Moment                  `json:"Moments"`
	FriendRequests []*FriendRequest           `json:"FriendRequests"`
	Favorites      []*Favorite                `json:"Favorites"`
	Files          []*FileMeta                `json:"Files"`
	LoginSessions  map[string][]*LoginSession `json:"LoginSessions"`
}

type DataStore struct {
	// 读写锁：在线状态、会话、连接索引、消息历史等高频只读路径用 RLock，
	// 避免每个 API 请求与每条实时帧都排队抢独占锁造成聊天延迟。
	mu sync.RWMutex

	Users          map[string]*User
	Contacts       map[string][]*Contact
	Conversations  map[string]*Conversation
	Messages       []*Message
	Groups         map[string]*Group
	Moments        []*Moment
	FriendRequests []*FriendRequest
	Favorites      []*Favorite
	Files          map[string]*FileMeta
	LoginSessions  map[string][]*LoginSession

	RefreshTokens map[string]*RefreshToken
	Connections   map[string]*ConnectionState
	GroupLimits      *GroupConfig
	MaxLoginSessions int
	connByUser    map[string]map[string]struct{}

	msgIndex   map[string][]*Message
	msgUpsert  map[string]*Message
	msgRemove  map[string]bool
	msgById    map[string]*Message
	fileRefs   map[string]map[string]bool
	loginIndex map[string]string
	// lower(email) -> userId 的只读缓存；条目每次命中都用 Users 复核，
	// 改邮箱/删号等导致的脏条目会自动淘汰重建，无需在所有写路径手动维护。
	emailIdx sync.Map

	persistMu sync.Mutex
	saveSeq   uint64
	savedSeq  uint64

	dir        string
	db         *sql.DB
	dbPath     string
	legacyPath string
	savedRows    *dbSnapshot
	payloadCache map[string]*dbPayloadCache
	loadFailed bool
	dirtyTimer *time.Timer
	dirtyMu    sync.Mutex
	// 脏表标记：MarkDirty() 表示全部表需要重建快照；MarkDirtyOf(表名...) 只重建被修改的表，
	// 其余表直接复用上一次已落盘的快照，避免每 750ms 把整库（所有用户/联系人/会话/登录态）重新序列化+加密。
	dirtyAll    bool
	dirtyTables map[string]bool
	closing    bool
	closed     bool

	FileRemovedHook func(*FileMeta)
}

func NewDataStore() *DataStore {
	wd := workingDir()
	s := &DataStore{
		Users:         map[string]*User{},
		Contacts:      map[string][]*Contact{},
		Conversations: map[string]*Conversation{},
		Groups:        map[string]*Group{},
		Files:         map[string]*FileMeta{},
		LoginSessions: map[string][]*LoginSession{},
		RefreshTokens: map[string]*RefreshToken{},
		Connections:   map[string]*ConnectionState{},
		connByUser:    map[string]map[string]struct{}{},
		GroupLimits:   LoadGroupConfig(),
		msgIndex:      map[string][]*Message{},
		msgById:       map[string]*Message{},
		fileRefs:      map[string]map[string]bool{},
		loginIndex:    map[string]string{},
		dir:           filepath.Join(wd, "data"),
	}
	s.initStorage()
	if !s.loadFailed {
		s.PruneOldMessages(7 * 24 * time.Hour)
	}
	return s
}

func (s *DataStore) Lock()    { s.mu.Lock() }
func (s *DataStore) Unlock()  { s.mu.Unlock() }
func (s *DataStore) RLock()   { s.mu.RLock() }
func (s *DataStore) RUnlock() { s.mu.RUnlock() }

func newConversation(id string) *Conversation {
	return &Conversation{
		Id:           id,
		Kind:         "private",
		Members:      []string{},
		UserFlags:    map[string]UserConvFlags{},
		ReadMarks:    map[string]Time{},
		UnreadCounts: map[string]int{},
	}
}

func newGroupConversation(id string) *Conversation {
	c := newConversation(id)
	c.Kind = "group"
	c.MemberId = id
	return c
}

func (g *Group) normalize() {
	if g.JoinPolicy == "" {
		g.JoinPolicy = "approve"
	}
	if g.Members == nil {
		g.Members = []GroupMember{}
	}
	// 统一成员角色：历史数据里普通成员可能为空串，统一规范为 member；群主以 OwnerId 为准，避免空角色绕过成员权限检查。
	for i := range g.Members {
		m := &g.Members[i]
		if g.OwnerId != "" && m.UserId == g.OwnerId {
			m.Role = "owner"
		} else if m.Role != "admin" {
			m.Role = "member"
		}
	}
	if g.JoinRequests == nil {
		g.JoinRequests = []JoinRequest{}
	}
	if g.NoticeReadAt == nil {
		g.NoticeReadAt = map[string]Time{}
	}
	if g.Polls == nil {
		g.Polls = []Poll{}
	}
	if g.Solitaires == nil {
		g.Solitaires = []Solitaire{}
	}
}

func (m *Moment) normalize() {
	if m.Scope == "" {
		m.Scope = "all"
	}
	if m.Images == nil {
		m.Images = []string{}
	}
	if m.Likes == nil {
		m.Likes = []string{}
	}
	if m.Comments == nil {
		m.Comments = []MomentComment{}
	}
}

const hexChars = "0123456789abcdef"

func randHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)[:n]
}

func newID() string { return randHex(32) }

func newGUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func HashRefreshToken(token string) string {
	if token == "" {
		return token
	}
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func isHashedRefresh(token string) bool {
	if len(token) != 64 {
		return false
	}
	for _, c := range token {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func (s *DataStore) maxSessions() int {
	if s.MaxLoginSessions <= 0 {
		return 5
	}
	return s.MaxLoginSessions
}

func (s *DataStore) BindSession(userId, sid, refreshToken, ua, ip string) []string {
	tokenHash := HashRefreshToken(refreshToken)
	list := s.LoginSessions[userId]
	if list == nil {
		list = []*LoginSession{}
		s.LoginSessions[userId] = list
	}
	var sess *LoginSession
	for _, x := range list {
		if x.Id == sid {
			sess = x
			break
		}
	}
	var kicked []string
	if sess == nil {
		sess = &LoginSession{Id: sid, RefreshToken: tokenHash, Device: ua, LastIp: ip, CreatedAt: Now(), LastSeen: Now()}
		list = append(list, sess)
		for len(list) > s.maxSessions() {
			oldest := list[0]
			for _, x := range list[1:] {
				if x.LastSeen.Before(oldest.LastSeen.Time) {
					oldest = x
				}
			}
			delete(s.loginIndex, oldest.RefreshToken)
			delete(s.RefreshTokens, oldest.RefreshToken)
			kicked = append(kicked, oldest.Id)
			nl := make([]*LoginSession, 0, len(list)-1)
			for _, x := range list {
				if x != oldest {
					nl = append(nl, x)
				}
			}
			list = nl
		}
		s.LoginSessions[userId] = list
	}
	sess.LastSeen = Now()
	if ip != "" {
		sess.LastIp = ip
	}
	if ua != "" {
		sess.Device = ua
	}
	sess.RefreshToken = tokenHash
	sess.RefreshExpiresAt = Time{Time: Now().Add(refreshTokenTTL)}
	s.loginIndex[tokenHash] = sid
	s.MarkDirtyOf("login_sessions")
	return kicked
}

func (s *DataStore) FindSessionIdByToken(refreshToken string) string {
	return s.loginIndex[HashRefreshToken(refreshToken)]
}

func (s *DataStore) TryFindSessionByToken(refreshToken string) (userId, sid string, ok bool) {
	h := HashRefreshToken(refreshToken)
	for uid, list := range s.LoginSessions {
		for _, x := range list {
			if x.RefreshToken == h {
				return uid, x.Id, true
			}
		}
	}
	return "", "", false
}

func (s *DataStore) RebindSessionToken(userId, oldToken, newToken string) {
	oldHash := HashRefreshToken(oldToken)
	sid, ok := s.loginIndex[oldHash]
	if !ok {
		return
	}
	var sess *LoginSession
	for _, x := range s.LoginSessions[userId] {
		if x.Id == sid {
			sess = x
			break
		}
	}
	if sess == nil {
		delete(s.loginIndex, oldHash)
		return
	}
	sess.RefreshToken = HashRefreshToken(newToken)
	delete(s.loginIndex, oldHash)
	s.loginIndex[sess.RefreshToken] = sid
	s.MarkDirtyOf("login_sessions")
}

func (s *DataStore) SessionActive(userId, sid string) bool {
	if userId == "" || sid == "" {
		return false
	}
	for _, x := range s.LoginSessions[userId] {
		if x.Id == sid {
			return true
		}
	}
	return false
}

func (s *DataStore) EndSession(userId, sid string) bool {
	list := s.LoginSessions[userId]
	for i, x := range list {
		if x.Id == sid {
			s.LoginSessions[userId] = append(append([]*LoginSession{}, list[:i]...), list[i+1:]...)
			delete(s.loginIndex, x.RefreshToken)
			delete(s.RefreshTokens, x.RefreshToken)
			s.MarkDirtyOf("login_sessions")
			return true
		}
	}
	return false
}

func (s *DataStore) EndAllSessionsExcept(userId, keepSid string) int {
	list := s.LoginSessions[userId]
	if list == nil {
		return 0
	}
	n := 0
	keep := make([]*LoginSession, 0, len(list))
	for _, x := range list {
		if x.Id != keepSid {
			delete(s.loginIndex, x.RefreshToken)
			delete(s.RefreshTokens, x.RefreshToken)
			n++
		} else {
			keep = append(keep, x)
		}
	}
	s.LoginSessions[userId] = keep
	if n > 0 {
		s.MarkDirtyOf("login_sessions")
	}
	return n
}

func (s *DataStore) EndAllSessions(userId string) {
	list := s.LoginSessions[userId]
	if list == nil {
		return
	}
	for _, x := range list {
		delete(s.loginIndex, x.RefreshToken)
		delete(s.RefreshTokens, x.RefreshToken)
	}
	delete(s.LoginSessions, userId)
	s.MarkDirtyOf("login_sessions")
}

func (s *DataStore) EndSessionByToken(userId, refreshToken string) {
	sid, ok := s.loginIndex[HashRefreshToken(refreshToken)]
	if !ok {
		return
	}
	s.EndSession(userId, sid)
}

func (s *DataStore) SetClearWatermark(conversationId, userId string, at Time) {
	conv := s.Conversations[conversationId]
	if conv == nil {
		return
	}
	uf := s.ConvFlagsFor(conv, userId)
	uf.ClearBeforeAt = at
	conv.UserFlags[userId] = uf
	conv.UnreadCounts[userId] = 0
	s.MarkDirtyOf("conversations")
}

func (s *DataStore) ClearConversationViewState(conversationId string) {
	conv := s.Conversations[conversationId]
	if conv == nil {
		return
	}
	conv.UnreadCounts = map[string]int{}
	conv.ReadMarks = map[string]Time{}
	conv.LastAt = nil
	s.MarkDirtyOf("conversations")
}

func (s *DataStore) GenerateUniqueWxIdLocked() string {
	for i := 0; i < 20; i++ {
		id := "wx" + newID()[:8]
		if !s.identifierTakenByOtherLocked(id, "") {
			return id
		}
	}
	return "wx" + newID()[:12]
}

// identifierTakenByOtherLocked 判断候选标识（不区分大小写）是否已被其它用户用作
// 注册账号（Phone）、绑定邮箱或大面号。excludeUserId 用于排除当前用户自身。
func (s *DataStore) identifierTakenByOtherLocked(candidate, excludeUserId string) bool {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return false
	}
	for _, u := range s.Users {
		if u == nil || u.Id == excludeUserId {
			continue
		}
		if strings.EqualFold(u.Phone, candidate) ||
			strings.EqualFold(u.WxId, candidate) ||
			(u.Email != "" && strings.EqualFold(u.Email, candidate)) {
			return true
		}
	}
	return false
}

// identifierConflictLocked 校验注册账号 / 邮箱是否与其它用户冲突，返回可展示的提示。
// 所有比较均不区分大小写，避免通过大小写差异注册出可互相顶替的账号。
func (s *DataStore) identifierConflictLocked(account, email, excludeUserId string) string {
	account = strings.TrimSpace(account)
	email = normalizeEmail(email)
	for _, u := range s.Users {
		if u == nil || u.Id == excludeUserId {
			continue
		}
		if account != "" {
			if u.Phone != "" && strings.EqualFold(u.Phone, account) {
				return "该账号已被注册"
			}
			if u.WxId != "" && strings.EqualFold(u.WxId, account) {
				return "该账号已被用作大面号，请更换账号后重试"
			}
			if u.Email != "" && strings.EqualFold(u.Email, account) {
				return "该账号已被注册"
			}
		}
		if email != "" {
			if u.Email != "" && strings.EqualFold(u.Email, email) {
				return "该邮箱已被注册，请直接登录"
			}
			if (u.Phone != "" && strings.EqualFold(u.Phone, email)) || (u.WxId != "" && strings.EqualFold(u.WxId, email)) {
				return "该邮箱不可用，请更换邮箱后重试"
			}
		}
	}
	return ""
}

// wxIdConflictLocked 校验大面号是否被其它用户占用（同时禁止与其它用户的登录账号 / 邮箱重名）。
func (s *DataStore) wxIdConflictLocked(wxId, excludeUserId string) string {
	for _, x := range s.Users {
		if x == nil || x.Id == excludeUserId {
			continue
		}
		if x.WxId != "" && strings.EqualFold(x.WxId, wxId) {
			return "该大面号已被使用"
		}
		if (x.Phone != "" && strings.EqualFold(x.Phone, wxId)) || (x.Email != "" && strings.EqualFold(x.Email, wxId)) {
			return "该大面号不可用"
		}
	}
	return ""
}

// findUserByLoginAccountLocked 按「注册账号 → 绑定邮箱 → 大面号」顺序查找登录用户，
// 账号与邮箱匹配不区分大小写；精确匹配的注册账号优先，兼容历史大小写混存数据。
func (s *DataStore) findUserByLoginAccountLocked(account string) *User {
	account = strings.TrimSpace(account)
	if account == "" {
		return nil
	}
	for _, u := range s.Users {
		if u != nil && u.Phone != "" && u.Phone == account {
			return u
		}
	}
	for _, u := range s.Users {
		if u != nil && u.Phone != "" && strings.EqualFold(u.Phone, account) {
			return u
		}
	}
	if strings.Contains(account, "@") {
		for _, u := range s.Users {
			if u != nil && u.Email != "" && strings.EqualFold(u.Email, account) {
				return u
			}
		}
	}
	for _, u := range s.Users {
		if u != nil && u.WxId != "" && strings.EqualFold(u.WxId, account) {
			return u
		}
	}
	return nil
}

func (s *DataStore) RegisterUser(account, password string) *User {
	return s.RegisterUserHashed(account, HashPassword(password))
}

func (s *DataStore) RegisterUserHashed(account, passwordHash string) *User {
	wxid := strings.ToLower(account)
	if strings.Contains(account, "@") {
		wxid = s.GenerateUniqueWxIdLocked()
	}
	u := &User{
		Id:         "u-" + newID()[:12],
		Phone:      account,
		Password:   passwordHash,
		Nickname:   account,
		WxId:       wxid,
		WxIdCustom: !strings.Contains(account, "@"),
		Privacy:    map[string]bool{},
		Gender:     "unknown",
		CreatedAt:  Now(),
	}
	s.Users[u.Id] = u
	if _, ok := s.Contacts[u.Id]; !ok {
		s.Contacts[u.Id] = []*Contact{}
	}
	return u
}

func (s *DataStore) RemoveUser(userId string) UserDeleteSummary {
	summary := UserDeleteSummary{UserId: userId}
	if userId == "" {
		return summary
	}
	for uid, list := range s.Contacts {
		out := list[:0]
		for _, c := range list {
			if c.OtherUserId == userId {
				summary.RemovedContacts++
			} else {
				out = append(out, c)
			}
		}
		s.Contacts[uid] = out
	}
	for cid, c := range s.Conversations {
		if containsStr(c.Members, userId) {
			s.ClearConversationMessagesLocked(cid)
			delete(s.Conversations, cid)
			summary.RemovedConversations++
		}
	}
	for gid, g := range s.Groups {
		idx := -1
		for i, m := range g.Members {
			if m.UserId == userId {
				idx = i
				break
			}
		}
		if idx < 0 {
			continue
		}
		g.Members = append(g.Members[:idx], g.Members[idx+1:]...)
		summary.RemovedGroupMemberships++
		if len(g.Members) == 0 {
			s.ClearConversationMessagesLocked(gid)
			delete(s.Conversations, gid)
			delete(s.Groups, gid)
			summary.RemovedGroups++
		} else if g.OwnerId == userId {
			next := 0
			for i, m := range g.Members {
				if u, ok := s.Users[m.UserId]; ok && !u.Banned {
					next = i
					break
				}
			}
			g.OwnerId = g.Members[next].UserId
			g.Members[next].Role = "owner"
		}
	}
	keptMoments := s.Moments[:0]
	for _, m := range s.Moments {
		if m.AuthorId == userId {
			summary.RemovedMoments++
		} else {
			out := m.Likes[:0]
			for _, x := range m.Likes {
				if x != userId {
					out = append(out, x)
				}
			}
			m.Likes = out
			cout := m.Comments[:0]
			for _, c := range m.Comments {
				if c.UserId != userId {
					cout = append(cout, c)
				}
			}
			m.Comments = cout
			keptMoments = append(keptMoments, m)
		}
	}
	s.Moments = keptMoments
	fr := s.FriendRequests[:0]
	for _, r := range s.FriendRequests {
		if r.FromUserId == userId || r.ReceiverId == userId {
			summary.RemovedFriendRequests++
		} else {
			fr = append(fr, r)
		}
	}
	s.FriendRequests = fr
	fav := s.Favorites[:0]
	for _, f := range s.Favorites {
		if f.UserId == userId {
			summary.RemovedFavorites++
		} else {
			fav = append(fav, f)
		}
	}
	s.Favorites = fav
	s.EndAllSessions(userId)
	for k, rt := range s.RefreshTokens {
		if rt.UserId == userId {
			delete(s.RefreshTokens, k)
			summary.RemovedRefreshTokens++
		}
	}
	if set := s.connByUser[userId]; len(set) > 0 {
		for k := range set {
			delete(s.Connections, k)
		}
		delete(s.connByUser, userId)
	}
	referenced := map[string]bool{}
	for _, m := range s.Messages {
		if m.ImageId != nil && *m.ImageId != "" {
			referenced[*m.ImageId] = true
		}
		if m.ForwardFileIds != nil && *m.ForwardFileIds != "" {
			for _, id := range strings.Split(*m.ForwardFileIds, ",") {
				referenced[id] = true
			}
		}
	}
	for _, mo := range s.Moments {
		for _, img := range mo.Images {
			if img != "" {
				referenced[img] = true
			}
		}
	}
	for _, fc := range s.Favorites {
		if fc.ImageUrl != nil && *fc.ImageUrl != "" {
			referenced[*fc.ImageUrl] = true
		}
	}
	for _, u := range s.Users {
		if u.Avatar != "" {
			referenced[u.Avatar] = true
		}
	}
	for _, g := range s.Groups {
		if g.Avatar != "" {
			referenced[g.Avatar] = true
		}
	}
	for _, f := range s.Files {
		if f.UploaderId != userId {
			continue
		}
		stillRef := referenced[f.Id]
		delete(s.Files, f.Id)
		if s.FileRemovedHook != nil {
			s.FileRemovedHook(f)
		}
		if !stillRef && f.Path != "" {
			_ = os.Remove(f.Path)
		}
		summary.RemovedFiles++
	}
	delete(s.Users, userId)
	delete(s.Contacts, userId)
	s.saveNowLocked()
	return summary
}

func (s *DataStore) AddMutualContact(a, b string) {
	if s.Contacts[a] == nil {
		s.Contacts[a] = []*Contact{}
	}
	if s.Contacts[b] == nil {
		s.Contacts[b] = []*Contact{}
	}
	has := false
	for _, c := range s.Contacts[a] {
		if c.OtherUserId == b {
			has = true
			break
		}
	}
	if !has {
		s.Contacts[a] = append(s.Contacts[a], &Contact{Id: newID(), OtherUserId: b, FirstLetter: s.firstLetterOf(b), Groups: []string{}})
	}
	has = false
	for _, c := range s.Contacts[b] {
		if c.OtherUserId == a {
			has = true
			break
		}
	}
	if !has {
		s.Contacts[b] = append(s.Contacts[b], &Contact{Id: newID(), OtherUserId: a, FirstLetter: s.firstLetterOf(a), Groups: []string{}})
	}
}

func (s *DataStore) firstLetterOf(userId string) string {
	nick := ""
	if u, ok := s.Users[userId]; ok {
		nick = strings.TrimSpace(u.Nickname)
	}
	if nick == "" {
		return "#"
	}
	for _, r := range nick {
		up := strings.ToUpper(string(r))
		if up >= "A" && up <= "Z" {
			return up
		}
		return "#"
	}
	return "#"
}

func (s *DataStore) IsContact(me, other string) bool {
	for _, c := range s.Contacts[me] {
		if c.OtherUserId == other {
			return true
		}
	}
	return false
}

func (s *DataStore) IsBlocked(me, other string) bool {
	for _, c := range s.Contacts[me] {
		if c.OtherUserId == other && c.Blocked {
			return true
		}
	}
	return false
}

func (s *DataStore) RemoveFriend(me, other string) {
	if me == other {
		return
	}
	if mine := s.Contacts[me]; mine != nil {
		out := mine[:0]
		for _, c := range mine {
			if c.OtherUserId != other {
				out = append(out, c)
			}
		}
		s.Contacts[me] = out
	}
	if theirs := s.Contacts[other]; theirs != nil {
		out := theirs[:0]
		for _, c := range theirs {
			if c.OtherUserId != me {
				out = append(out, c)
			}
		}
		s.Contacts[other] = out
	}
}

func (s *DataStore) BlockedUserIds(me string) []string {
	out := []string{}
	for _, c := range s.Contacts[me] {
		if c.Blocked {
			out = append(out, c.OtherUserId)
		}
	}
	return out
}

func (s *DataStore) GetContact(me, other string) *Contact {
	for _, c := range s.Contacts[me] {
		if c.OtherUserId == other {
			return c
		}
	}
	return nil
}

func (s *DataStore) GetOrCreatePairConversation(a, b string) *Conversation {
	key := a + "|" + b
	if a > b {
		key = b + "|" + a
	}
	h := sha256.Sum256([]byte(key))
	hs := hex.EncodeToString(h[:])
	n := 30
	if len(hs) < n {
		n = len(hs)
	}
	cid := "c-" + hs[:n]
	if c, ok := s.Conversations[cid]; ok {
		return c
	}
	conv := newConversation(cid)
	conv.Kind = "private"
	conv.Members = []string{a, b}
	conv.MemberId = b
	s.Conversations[cid] = conv
	return conv
}

// FindUserByEmail 按规范化邮箱查用户：命中缓存 O(1)，冷启动/脏条目退化为一次全表扫描并回填。
// 返回的是 Store 内部指针，调用方须在 RLock 期间使用，不要跨锁持有。
func (s *DataStore) FindUserByEmail(email string) *User {
	em := normalizeEmail(email)
	if em == "" {
		return nil
	}
	if v, ok := s.emailIdx.Load(em); ok {
		if uid, ok := v.(string); ok {
			if u := s.Users[uid]; u != nil && strings.EqualFold(u.Email, em) {
				return u
			}
		}
		s.emailIdx.Delete(em)
	}
	for _, u := range s.Users {
		if u != nil && strings.EqualFold(u.Email, em) {
			s.emailIdx.Store(em, u.Id)
			return u
		}
	}
	return nil
}

func (s *DataStore) CanAccessConversation(conversationId, userId string) bool {
	if conversationId == systemNoticeConvID {
		return userId != ""
	}
	conv := s.Conversations[conversationId]
	if conv == nil {
		return false
	}
	if conv.Kind == "private" {
		return containsStr(conv.Members, userId)
	}
	g := s.Groups[conv.MemberId]
	if g == nil {
		return false
	}
	for _, m := range g.Members {
		if m.UserId == userId {
			return true
		}
	}
	return false
}

func (s *DataStore) ConvFlagsFor(conv *Conversation, userId string) UserConvFlags {
	var f UserConvFlags
	if uf, ok := conv.UserFlags[userId]; ok {
		f = uf
	} else {
		f = UserConvFlags{Pinned: conv.Pinned, Muted: conv.Muted, Folded: conv.Folded}
	}
	if conv.Kind == "system" {
		f.Muted = false
		f.Folded = false
	}
	return f
}

func (s *DataStore) MarkRead(conversationId, userId string) {
	conv := s.Conversations[conversationId]
	if conv != nil {
		conv.ReadMarks[userId] = Now()
		conv.UnreadCounts[userId] = 0
	}
}

func (s *DataStore) ClearConversationMessages(conversationId string) {
	s.mu.Lock()
	s.ClearConversationMessagesLocked(conversationId)
	s.saveNowLocked()
	s.mu.Unlock()
}

func (s *DataStore) ClearConversationMessagesLocked(conversationId string) {
	if convMsgs := s.msgIndex[conversationId]; convMsgs != nil {
		for _, m := range convMsgs {
			delete(s.msgById, m.Id)
			s.markMsgRemoveLocked(m.Id)
		}
	}
	kept := s.Messages[:0]
	for _, m := range s.Messages {
		if m.ConversationId != conversationId {
			kept = append(kept, m)
		}
	}
	s.Messages = kept
	delete(s.msgIndex, conversationId)
	for fid, set := range s.fileRefs {
		delete(set, conversationId)
		if len(set) == 0 {
			delete(s.fileRefs, fid)
		}
	}
}

func (s *DataStore) MsgIndexAdd(m *Message) {
	if m.ConversationId == "" {
		return
	}
	s.msgIndex[m.ConversationId] = append(s.msgIndex[m.ConversationId], m)
	s.msgById[m.Id] = m
	// 已撤回消息不得再建立文件引用，否则撤回内容的附件仍对会话成员可读。
	if m.Recalled {
		return
	}
	addFileRef := func(fid string) {
		if fid == "" {
			return
		}
		set := s.fileRefs[fid]
		if set == nil {
			set = map[string]bool{}
			s.fileRefs[fid] = set
		}
		set[m.ConversationId] = true
	}
	if m.ImageId != nil {
		addFileRef(*m.ImageId)
	}
	if m.ForwardFileIds != nil && *m.ForwardFileIds != "" {
		for _, fid := range strings.Split(*m.ForwardFileIds, ",") {
			addFileRef(fid)
		}
	}
}

func (s *DataStore) MsgIndexRemove(m *Message) {
	if m.ConversationId == "" {
		delete(s.msgById, m.Id)
		return
	}
	list := s.msgIndex[m.ConversationId]
	if list != nil {
		out := make([]*Message, 0, len(list))
		for _, x := range list {
			if x != m {
				out = append(out, x)
			}
		}
		s.msgIndex[m.ConversationId] = out
		list = out
	}
	delete(s.msgById, m.Id)
	fileIds := map[string]bool{}
	if m.ImageId != nil && *m.ImageId != "" {
		fileIds[*m.ImageId] = true
	}
	if m.ForwardFileIds != nil && *m.ForwardFileIds != "" {
		for _, id := range strings.Split(*m.ForwardFileIds, ",") {
			fileIds[id] = true
		}
	}
	for fid := range fileIds {
		still := false
		if list != nil {
			for _, x := range list {
				if x == nil || x.Recalled {
					continue
				}
				if x.ImageId != nil && *x.ImageId == fid {
					still = true
					break
				}
				if x.ForwardFileIds != nil {
					for _, id := range strings.Split(*x.ForwardFileIds, ",") {
						if id == fid {
							still = true
							break
						}
					}
				}
				if still {
					break
				}
			}
		}
		if set := s.fileRefs[fid]; set != nil {
			if still {
				set[m.ConversationId] = true
			} else {
				delete(set, m.ConversationId)
				if len(set) == 0 {
					delete(s.fileRefs, fid)
				}
			}
		}
	}
}

func (s *DataStore) RebuildFileRefsForConversationLocked(convId string) {
	if convId == "" {
		return
	}
	for fid, set := range s.fileRefs {
		delete(set, convId)
		if len(set) == 0 {
			delete(s.fileRefs, fid)
		}
	}
	addFileRef := func(fid string) {
		if fid == "" {
			return
		}
		set := s.fileRefs[fid]
		if set == nil {
			set = map[string]bool{}
			s.fileRefs[fid] = set
		}
		set[convId] = true
	}
	for _, m := range s.msgIndex[convId] {
		if m == nil || m.Recalled {
			continue
		}
		if m.ImageId != nil {
			addFileRef(*m.ImageId)
		}
		if m.ForwardFileIds != nil && *m.ForwardFileIds != "" {
			for _, fid := range strings.Split(*m.ForwardFileIds, ",") {
				addFileRef(fid)
			}
		}
	}
}

func (s *DataStore) PruneOldMessages(retention time.Duration) int {
	return s.PruneByPolicy(int(retention / (24 * time.Hour)), 0)
}

func (s *DataStore) PruneByPolicy(retentionDays, maxPerConv int) int {
	cutoff := time.Time{}
	if retentionDays > 0 {
		cutoff = time.Now().UTC().AddDate(0, 0, -retentionDays)
	}
	s.mu.Lock()
	keep := make([]*Message, 0, len(s.Messages))
	drop := make(map[string]bool, 0)
	perConv := map[string]int{}
	for i := len(s.Messages) - 1; i >= 0; i-- {
		m := s.Messages[i]
		if m == nil {
			continue
		}
		system := m.ConversationId == systemNoticeConvID
		expired := !cutoff.IsZero() && !m.CreatedAt.IsZero() && m.CreatedAt.Before(cutoff)
		overLimit := !system && maxPerConv > 0 && perConv[m.ConversationId] >= maxPerConv
		if !system && (expired || overLimit) {
			if m.Id != "" {
				drop[m.Id] = true
			}
			continue
		}
		if !system && maxPerConv > 0 {
			perConv[m.ConversationId]++
		}
		keep = append(keep, m)
	}
	if len(drop) == 0 {
		s.mu.Unlock()
		return 0
	}
	for i, j := 0, len(keep)-1; i < j; i, j = i+1, j-1 {
		keep[i], keep[j] = keep[j], keep[i]
	}
	s.Messages = keep
	s.msgIndex = map[string][]*Message{}
	s.fileRefs = map[string]map[string]bool{}
	s.msgById = map[string]*Message{}
	for _, m := range keep {
		s.MsgIndexAdd(m)
	}
	for id := range drop {
		s.markMsgRemoveLocked(id)
	}
	s.mu.Unlock()
	s.SaveNow()
	return len(drop)
}

func (s *DataStore) MessagesOf(conversationId string) []*Message {
	if list, ok := s.msgIndex[conversationId]; ok {
		return list
	}
	return nil
}

func (s *DataStore) GetMessageById(messageId string) *Message {
	if messageId == "" {
		return nil
	}
	return s.msgById[messageId]
}

func (s *DataStore) unreadTargets(conv *Conversation, m *Message) []string {
	if conv.Kind == "system" {
		if m.TargetUserId != "" {
			return []string{m.TargetUserId}
		}
		out := make([]string, 0, len(s.Users))
		for uid := range s.Users {
			if uid != m.SenderId {
				out = append(out, uid)
			}
		}
		return out
	}
	if conv.Kind == "private" {
		out := []string{}
		for _, mem := range conv.Members {
			if mem != m.SenderId {
				out = append(out, mem)
			}
		}
		return out
	}
	g := s.Groups[conv.MemberId]
	if g == nil {
		return nil
	}
	out := []string{}
	for _, gm := range g.Members {
		if gm.UserId != m.SenderId {
			out = append(out, gm.UserId)
		}
	}
	return out
}

func (s *DataStore) OnNewMessage(m *Message) {
	if m == nil || m.ConversationId == "" {
		return
	}
	if conv := s.Conversations[m.ConversationId]; conv != nil {
		for _, uid := range s.unreadTargets(conv, m) {
			conv.UnreadCounts[uid]++
		}
	}
}

func (s *DataStore) OnMessageUncounted(m *Message) {
	if m == nil || m.ConversationId == "" {
		return
	}
	if conv := s.Conversations[m.ConversationId]; conv != nil {
		for _, uid := range s.unreadTargets(conv, m) {
			if conv.UnreadCounts[uid] > 0 {
				conv.UnreadCounts[uid]--
			}
		}
	}
}

func (s *DataStore) UnreadFor(conversationId, userId string) int {
	conv := s.Conversations[conversationId]
	if conv == nil {
		return 0
	}
	if c, ok := conv.UnreadCounts[userId]; ok {
		if c < 0 {
			return 0
		}
		return c
	}
	marked := conv.ReadMarks[userId]
	n := 0
	for _, m := range s.MessagesOf(conversationId) {
		if m.TargetUserId != "" && m.TargetUserId != userId {
			continue
		}
		if !m.Recalled && m.SenderId != userId && m.CreatedAt.After(marked.Time) {
			n++
		}
	}
	conv.UnreadCounts[userId] = n
	return n
}

func (s *DataStore) PruneTransient() (int, int) {
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	tokens, requests := 0, 0
	for k, rt := range s.RefreshTokens {
		if !rt.ExpiresAt.Time.After(now) {
			delete(s.RefreshTokens, k)
			tokens++
		}
	}
	threshold := now.Add(-72 * time.Hour)
	fr := s.FriendRequests[:0]
	for _, r := range s.FriendRequests {
		if r.Status != "pending" && r.CreatedAt.Before(threshold) {
			requests++
			continue
		}
		fr = append(fr, r)
	}
	s.FriendRequests = fr
	if requests > 0 {
		s.MarkDirtyOf("friend_requests")
	}
	return tokens, requests
}

func (s *DataStore) CanReadFile(fileId, uploaderId, me string) bool {
	if fileId == "" {
		return uploaderId == me
	}
	if uploaderId == me {
		return true
	}
	convs := s.fileRefs[fileId]
	for c := range convs {
		if s.CanAccessConversation(c, me) {
			return true
		}
	}
	return false
}

func (s *DataStore) connIndexAddLocked(connectionId, userId string) {
	if s.connByUser == nil {
		s.connByUser = map[string]map[string]struct{}{}
	}
	set := s.connByUser[userId]
	if set == nil {
		set = map[string]struct{}{}
		s.connByUser[userId] = set
	}
	set[connectionId] = struct{}{}
}

func (s *DataStore) connIndexRemoveLocked(connectionId, userId string) {
	set := s.connByUser[userId]
	if set == nil {
		return
	}
	delete(set, connectionId)
	if len(set) == 0 {
		delete(s.connByUser, userId)
	}
}

func (s *DataStore) RegisterConnectionWithinCaps(connectionId, userId string, maxTotal, maxPerUser int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.Connections[connectionId]; !ok {
		return false
	}
	cnt := len(s.connByUser[userId])
	if len(s.Connections) > maxTotal || cnt > maxPerUser {
		delete(s.Connections, connectionId)
		s.connIndexRemoveLocked(connectionId, userId)
		return false
	}
	return true
}

func (s *DataStore) MarkConnected(connectionId, userId string, abort func(), sid string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := Now()
	if prev, ok := s.Connections[connectionId]; ok {
		if prev.Abort != nil && abort == nil {
			abort = prev.Abort
		}
		if prev.UserId != userId {
			s.connIndexRemoveLocked(connectionId, prev.UserId)
		}
	}
	s.Connections[connectionId] = &ConnectionState{
		ConnectionId: connectionId,
		UserId:       userId,
		ConnectedAt:  now,
		LastActive:   now,
		Abort:        abort,
		Sid:          sid,
	}
	s.connIndexAddLocked(connectionId, userId)
}

func (s *DataStore) MarkDisconnected(connectionId string) {
	s.mu.Lock()
	if c, ok := s.Connections[connectionId]; ok {
		s.connIndexRemoveLocked(connectionId, c.UserId)
	}
	delete(s.Connections, connectionId)
	s.mu.Unlock()
}

func (s *DataStore) KickConnections(userId string) int {
	if userId == "" {
		return 0
	}
	s.mu.Lock()
	var aborts []func()
	kicked := 0
	if set := s.connByUser[userId]; len(set) > 0 {
		for k := range set {
			if c, ok := s.Connections[k]; ok {
				if c.Abort != nil {
					aborts = append(aborts, c.Abort)
				}
				kicked++
			}
			delete(s.Connections, k)
		}
		delete(s.connByUser, userId)
	}
	s.mu.Unlock()
	for _, ab := range aborts {
		ab()
	}
	return kicked
}

func (s *DataStore) ConnectionsOf(userId string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	set := s.connByUser[userId]
	if len(set) == 0 {
		return []string{}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		if _, ok := s.Connections[k]; ok {
			out = append(out, k)
		}
	}
	return out
}

func (s *DataStore) AllConnectionIDs() []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]string, 0, len(s.Connections))
	for k := range s.Connections {
		out = append(out, k)
	}
	return out
}

func (s *DataStore) userOnlineLocked(userId string) bool {
	for id := range s.connByUser[userId] {
		if _, ok := s.Connections[id]; ok {
			return true
		}
	}
	return false
}

func (s *DataStore) IsUserOnline(userId string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.userOnlineLocked(userId)
}

// presenceAudienceLocked 返回可以看到目标在线状态的用户（互为联系人且双方均未拉黑）。
func (s *DataStore) presenceAudienceLocked(userId string) []string {
	seen := map[string]bool{}
	out := []string{}
	add := func(uid string) {
		if uid == "" || uid == userId || seen[uid] {
			return
		}
		if _, ok := s.Users[uid]; !ok {
			return
		}
		if s.IsBlocked(userId, uid) || s.IsBlocked(uid, userId) {
			return
		}
		seen[uid] = true
		out = append(out, uid)
	}
	for _, c := range s.Contacts[userId] {
		add(c.OtherUserId)
	}
	for uid, list := range s.Contacts {
		if uid == userId {
			continue
		}
		for _, c := range list {
			if c.OtherUserId == userId {
				add(uid)
				break
			}
		}
	}
	return out
}

// visibleOnlineLocked 仅在 viewer 与 target 为联系人、未互相拉黑且 target 允许展示在线状态时返回 true。
func (s *DataStore) visibleOnlineLocked(viewer, target string) bool {
	if viewer == target {
		return s.userOnlineLocked(target)
	}
	if !s.IsContact(viewer, target) {
		return false
	}
	if s.IsBlocked(viewer, target) || s.IsBlocked(target, viewer) {
		return false
	}
	u, ok := s.Users[target]
	if !ok || !privacyOn(u, "showOnline") {
		return false
	}
	return s.userOnlineLocked(target)
}

func (s *DataStore) OnlineUsers() []OnlineUser {
	s.mu.RLock()
	defer s.mu.RUnlock()
	latest := map[string]Time{}
	first := map[string]Time{}
	for _, c := range s.Connections {
		if prev, ok := latest[c.UserId]; !ok || c.LastActive.After(prev.Time) {
			latest[c.UserId] = c.LastActive
		}
		if prev, ok := first[c.UserId]; !ok || c.ConnectedAt.Before(prev.Time) {
			first[c.UserId] = c.ConnectedAt
		}
	}
	out := make([]OnlineUser, 0, len(latest))
	for uid, la := range latest {
		out = append(out, OnlineUser{UserId: uid, LastActive: la, ConnectedAt: first[uid]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LastActive.After(out[j].LastActive.Time) })
	return out
}

func (s *DataStore) RelatedUserIds(userId string) []string {
	set := map[string]bool{userId: true}
	for _, c := range s.Contacts[userId] {
		set[c.OtherUserId] = true
	}
	for uid, list := range s.Contacts {
		if uid == userId {
			continue
		}
		for _, c := range list {
			if c.OtherUserId == userId {
				set[uid] = true
				break
			}
		}
	}
	for _, g := range s.Groups {
		mine := false
		for _, m := range g.Members {
			if m.UserId == userId {
				mine = true
				break
			}
		}
		if mine {
			for _, m := range g.Members {
				set[m.UserId] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	return out
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func removeStr(list []string, s string) []string {
	out := make([]string, 0, len(list))
	for _, x := range list {
		if x != s {
			out = append(out, x)
		}
	}
	return out
}
