package wacli

import (
	"context"
	"os/exec"
	"time"
)

type Backend interface {
	CheckStatus(ctx context.Context) (Status, error)
	AuthCmd() *exec.Cmd

	ListChats(ctx context.Context, limit int) ([]Chat, error)
	ListMessages(ctx context.Context, chatJID string, limit int) ([]Message, error)
	MessageDetail(ctx context.Context, chatJID, msgID string) (Detail, error)
	SearchMessages(ctx context.Context, query, chatJID string, limit int) ([]Message, error)
	ListStarred(ctx context.Context, chatJID string, limit int) ([]Message, error)
	ListMedia(ctx context.Context, chatJID string, limit, offset int) ([]Message, error)
	ListCalls(ctx context.Context, limit int) ([]CallEvent, error)
	ChatInfo(ctx context.Context, jid, kind string) (ChatInfo, error)

	SendText(ctx context.Context, to, text, replyToID, replyToSender string, mentions []string) error
	SendFile(ctx context.Context, f OutgoingFile) error
	SendPoll(ctx context.Context, to, question string, options []string, multi int) error
	VotePoll(ctx context.Context, chatJID, msgID, senderJID string, options []string) error
	SendLocation(ctx context.Context, to string, lat, lng float64, name string) error
	SendReaction(ctx context.Context, to, msgID, senderJID, reaction string) error
	EditMessage(ctx context.Context, chatJID, msgID, newText string) error
	DeleteMessage(ctx context.Context, chatJID, msgID string, forEveryone bool) error
	ForwardMessage(ctx context.Context, srcChatJID, msgID, targetTo string) error
	DownloadMedia(ctx context.Context, chatJID, msgID string) (string, error)

	MarkRead(ctx context.Context, chatJID string, receipts bool) error
	MarkUnread(ctx context.Context, chatJID string) error
	SetPinned(ctx context.Context, chatJID string, on bool) error
	SetMuted(ctx context.Context, chatJID string, on bool) error
	SetArchived(ctx context.Context, chatJID string, on bool) error
	BackfillHistory(ctx context.Context, chatJID string, count int) error
	SendTyping(ctx context.Context, to string, typing bool) error
	ProfilePicture(ctx context.Context, jid string, full bool) (string, error)
	SubscribePresence(ctx context.Context, to string) error

	StartSync(ctx context.Context) (<-chan SyncEvent, error)
	Close() error
}

type Status struct {
	StoreDir        string `json:"store_dir"`
	Authenticated   bool   `json:"authenticated"`
	SessionRevoked  bool   `json:"session_revoked"`
	Connected       bool   `json:"connected"`
	ConnectionState string `json:"connection_state"`
	LinkedJID       string `json:"linked_jid"`
	StoreError      string `json:"store_error"`
}

type Tick int

const (
	TickNone Tick = iota
	TickPending
	TickFailed
	TickSent
	TickDelivered
	TickRead
)

type Chat struct {
	JID         string
	Name        string
	Kind        string
	LastTS      time.Time
	LastPreview string
	LastSender  string
	LastFromMe  bool
	LastTick    Tick
	UnreadCount int
	Unread      bool
	Pinned      bool
	Archived    bool
	Muted       bool
}

type Reaction struct {
	Emoji     string
	Sender    string
	SenderJID string
	FromMe    bool
	At        time.Time
}

type Receipt struct {
	Name string
	JID  string
	At   time.Time
}

type Detail struct {
	MsgID     string
	Reactions []Reaction
	ReadBy    []Receipt
	Delivered []Receipt
	Edits     int
}

type Quote struct {
	ID     string
	Sender string
	Text   string
}

type Location struct {
	Lat, Lng float64
	Name     string
	Address  string
}

type PollOption struct {
	Text   string
	Voters []string
	Mine   bool
}

type Poll struct {
	Question   string
	Options    []PollOption
	Selectable int
}

const (
	MediaImage    = "image"
	MediaVideo    = "video"
	MediaGIF      = "gif"
	MediaAudio    = "audio"
	MediaSticker  = "sticker"
	MediaDocument = "document"
	MediaLocation = "location"
	MediaPoll     = "poll"
)

type Message struct {
	ID             string
	ChatJID        string
	ChatName       string
	SenderJID      string
	SenderName     string
	FromMe         bool
	Timestamp      time.Time
	Text           string
	MediaType      string
	Filename       string
	MimeType       string
	LocalPath      string
	Size           int64
	Edited         bool
	Revoked        bool
	IsForwarded    bool
	Starred        bool
	Quote          *Quote
	Location       *Location
	Poll           *Poll
	Reactions      []Reaction
	Mentions       []string
	DeliveredCount int
	ReadCount      int
	Tick           Tick
}

type OutgoingFile struct {
	To            string
	Path          string
	Caption       string
	AsDocument    bool
	Voice         bool
	ReplyToID     string
	ReplyToSender string
}

type Member struct {
	Name, JID, AlternateJID, Label string
	Admin, Self                    bool
}

type CommonGroup struct {
	JID, Name string
	Members   int
}

type MediaStats struct {
	Photos, Videos, Documents, Audio, Links int
	Recent                                  []Message
}

func (s MediaStats) Total() int {
	return s.Photos + s.Videos + s.Documents + s.Audio + s.Links
}

type BusinessInfo struct {
	Description, Category, Address, Email, Website string
}

type ChatInfo struct {
	JID, Name, Kind, AlternateJID                              string
	Phone, LID, PushName, SavedName, BusinessName, Note, About string
	Business                                                   BusinessInfo
	Tags, Labels                                               []string
	Pinned, Archived, Muted                                    bool
	MutedUntil, FirstMessage                                   time.Time
	Messages, Mine, Theirs, Starred                            int
	Media                                                      MediaStats
	CommonGroups                                               []CommonGroup
	StatusCount, Calls                                         int
	LastStatus                                                 Message
	LastCall                                                   CallEvent
	Created                                                    time.Time
	Owner, Community, MyRole                                   string
	AdminCount                                                 int
	Members                                                    []Member
}

func (i *ChatInfo) AddCalls(calls []CallEvent) {
	for _, call := range calls {
		if call.ChatJID == "" || call.ChatJID != i.JID && call.ChatJID != i.AlternateJID {
			continue
		}
		i.Calls++
		if i.Calls == 1 || call.Timestamp.After(i.LastCall.Timestamp) {
			i.LastCall = call
		}
	}
}

type CallEvent struct {
	ID         string
	ChatJID    string
	CallerName string
	Timestamp  time.Time
	Video      bool
	Outgoing   bool
	Missed     bool
	Duration   time.Duration
}

const (
	EventChanged   = "changed"
	EventTyping    = "typing"
	EventPresence  = "presence"
	EventConnected = "connected"
	EventOffline   = "offline"
	EventLoggedOut = "logged_out"
	EventBacklog   = "backlog"
)

type SyncEvent struct {
	Type      string
	ChatJID   string
	Sender    string
	Active    bool
	Recording bool
	LastSeen  time.Time
	Text      string
	Done      int
	Total     int
}
