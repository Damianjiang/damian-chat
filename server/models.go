package main

import (
	"encoding/json"
	"strings"
	"time"
)

type Time struct {
	time.Time
}

func Now() Time { return Time{Time: time.Now().UTC()} }

func (t Time) IsZero() bool {
	return t.Time.IsZero() || t.Time.Equal(time.Time{}) || t.Time.Year() <= 1
}

func (t Time) MarshalJSON() ([]byte, error) {
	if t.IsZero() {
		return []byte(`"0001-01-01T00:00:00Z"`), nil
	}
	return json.Marshal(t.Time.UTC().Format("2006-01-02T15:04:05.999999999Z07:00"))
}

func (t *Time) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		t.Time = time.Time{}
		return nil
	}
	var str string
	if err := json.Unmarshal(b, &str); err != nil {
		var f float64
		if e2 := json.Unmarshal(b, &f); e2 == nil {
			t.Time = time.UnixMilli(int64(f)).UTC()
			return nil
		}
		return nil
	}
	str = strings.TrimSpace(str)
	if str == "" || strings.HasPrefix(str, "0001-01-01") {
		t.Time = time.Time{}
		return nil
	}
	layouts := []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02T15:04:05.999999999",
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02",
	}
	for _, l := range layouts {
		if v, err := time.Parse(l, str); err == nil {
			t.Time = v.UTC()
			return nil
		}
	}
	t.Time = time.Time{}
	return nil
}

type User struct {
	Id                string
	Phone             string
	Password          string
	Nickname          string
	Avatar            string
	WxId              string
	WxIdCustom        bool
	WxIdChangedAt     Time
	Email             string
	WxIdPrompted      bool
	Signature         string
	Region            string
	Gender            string
	Remark            *string
	Banned            bool
	IsBot             bool
	Privacy           map[string]bool
	CreatedAt         Time
	PasswordChangedAt Time
	CacheKey          string
}

type Contact struct {
	Id          string
	OtherUserId string
	FirstLetter string
	Groups      []string
	Remark      *string
	Blocked     bool
}

type LoginSession struct {
	Id               string
	Device           string
	LastIp           string
	LastSeen         Time
	CreatedAt        Time
	RefreshToken     string
	RefreshExpiresAt Time
}

type UserConvFlags struct {
	Pinned        bool
	Muted         bool
	Folded        bool
	Hidden        bool
	ClearBeforeAt Time
}

type Conversation struct {
	Id           string
	Kind         string
	Members      []string
	MemberId     string
	Pinned       bool
	Muted        bool
	Folded       bool
	UserFlags    map[string]UserConvFlags
	ReadMarks    map[string]Time
	UnreadCounts map[string]int
	LastAt       *Time
}

type Message struct {
	Id             string
	ConversationId string
	SenderId       string
	Type           string
	Content        string
	ImageId        *string
	VoiceSeconds   *int
	FileName       *string
	FileSize       *int64
	StickerEmoji   *string
	QuoteJson      *string
	ForwardJson    *string
	ForwardFileIds *string
	Pat            bool
	PatTarget      *string
	ClientMsgId    *string
	Publisher      string
	TargetUserId   string
	Recalled       bool
	CreatedAt      Time

	cachedPayload  []byte
	cachedRecalled bool
	cachedContent  string
}

type Group struct {
	Id              string
	Name            string
	Avatar          string
	Notice          string
	OwnerId         string
	Members         []GroupMember
	JoinPolicy      string
	JoinRequests    []JoinRequest
	NoticeReadAt    map[string]Time
	NoticeUpdatedAt Time
	Polls           []Poll
	Solitaires      []Solitaire
	JoinQuestion    string
	JoinAnswer      string
	MuteAll         bool
}

type Poll struct {
	Id        string
	Title     string
	Options   []PollOption
	Multi     bool
	Closed    bool
	CreatedBy string
	CreatedAt Time
}

type PollOption struct {
	Text    string
	UserIds []string
}

type Solitaire struct {
	Id        string
	Title     string
	Note      string
	CreatedBy string
	CreatedAt Time
	Closed    bool
	Entries   []SolitaireEntry
}

type SolitaireEntry struct {
	UserId   string
	Nickname string
	Note     string
	At       Time
}

type GroupMember struct {
	UserId     string
	Role       string
	Muted      bool
	MutedUntil *Time
	Nickname   string
	Title      string
}

type JoinRequest struct {
	UserId   string
	Nickname string
	At       Time
	Note     string
}

type Moment struct {
	Id        string
	AuthorId  string
	Text      string
	Images    []string
	Scope     string
	Likes     []string
	Comments  []MomentComment
	CreatedAt Time
}

type MomentComment struct {
	Id        string
	UserId    string
	Text      string
	CreatedAt Time
}

type FriendRequest struct {
	Id         string
	FromUserId string
	ReceiverId string
	Message    string
	Status     string
	CreatedAt  Time
}

type FileMeta struct {
	Id          string
	FileName    string
	Size        int64
	ContentType string
	Path        string
	UploaderId  string
	Kind        string
	Hash        string
	CreatedAt   Time
	// Scope 区分文件用途：chat（聊天/资料/头像）/ moment（朋友圈图片）。
	// 老数据为空，按 chat 处理，路径不变。
	Scope string
}

type Favorite struct {
	Id         string
	UserId     string
	TargetType string
	TargetId   string
	Title      string
	Preview    string
	ImageUrl   *string
	CreatedAt  Time
}

type UserDeleteSummary struct {
	UserId                  string
	RemovedContacts         int
	RemovedConversations    int
	RemovedGroupMemberships int
	RemovedGroups           int
	RemovedMoments          int
	RemovedFriendRequests   int
	RemovedFavorites        int
	RemovedRefreshTokens    int
	KickedConnections       int
	RemovedFiles            int
}

type OnlineUser struct {
	UserId      string
	LastActive  Time
	ConnectedAt Time
}

type RefreshToken struct {
	Value     string
	UserId    string
	ExpiresAt Time
}

type ConnectionState struct {
	ConnectionId string
	UserId       string
	Sid          string
	ConnectedAt  Time
	LastActive   Time
	Abort        func()
}

type PublicProfile struct {
	Id        string
	Nickname  string
	Avatar    string
	Phone     string
	WxId      string
	Signature string
	Region    string
	Gender    string
}

type SelfProfile struct {
	Id            string
	Nickname      string
	Avatar        string
	Phone         string
	WxId          string
	Signature     string
	Region        string
	Gender        string
	WxIdCustom    bool
	WxIdChangedAt Time
	WxIdPrompted  bool
	Email         string
	CreatedAt     Time
}
