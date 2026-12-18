package demo

import (
	"context"
	"errors"
	"fmt"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"os/exec"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const self = "905550000000@s.whatsapp.net"

type account struct {
	mu     sync.Mutex
	chats  []*wacli.Chat
	msgs   map[string][]wacli.Message
	detail map[string]wacli.Detail
	files  map[string]string
	people map[string]string
	events chan wacli.SyncEvent
	next   int
}

func New() (wacli.Backend, error) {
	a := &account{
		msgs:   map[string][]wacli.Message{},
		detail: map[string]wacli.Detail{},
		files:  map[string]string{},
		people: map[string]string{},
		events: make(chan wacli.SyncEvent, 64),
	}
	media, err := makeMedia()
	if err != nil {
		return nil, err
	}
	a.fill(media)
	return a, nil
}

func (a *account) emit(ev wacli.SyncEvent) {
	select {
	case a.events <- ev:
	default:
	}
}

func (a *account) chat(jid string) *wacli.Chat {
	for _, c := range a.chats {
		if c.JID == jid {
			return c
		}
	}
	return nil
}

func (a *account) find(chatJID, id string) *wacli.Message {
	list := a.msgs[chatJID]
	for i := range list {
		if list[i].ID == id {
			return &list[i]
		}
	}
	return nil
}

func (a *account) touch(jid string) {
	c, list := a.chat(jid), a.msgs[jid]
	if c == nil || len(list) == 0 {
		return
	}
	m := list[len(list)-1]
	c.LastTS, c.LastPreview, c.LastFromMe, c.LastTick = m.Timestamp, wacli.Describe(m), m.FromMe, m.Tick
	c.LastSender = ""
	if c.Kind == "group" {
		c.LastSender, _, _ = strings.Cut(m.SenderName, " ")
	}
}

func (a *account) add(m wacli.Message) string {
	a.next++
	if m.ID == "" {
		m.ID = fmt.Sprintf("D%05d", a.next)
	}
	if c := a.chat(m.ChatJID); c != nil {
		m.ChatName = c.Name
	}
	m.Text, m.Mentions = a.mentions(m.Text)
	if m.FromMe {
		m.SenderJID, m.SenderName = self, i18n.T("core.you")
		if m.Tick == wacli.TickNone {
			m.Tick = wacli.TickSent
		}
	} else {
		m.SenderName = a.people[m.SenderJID]
	}
	a.msgs[m.ChatJID] = append(a.msgs[m.ChatJID], m)
	a.touch(m.ChatJID)
	return m.ID
}

var mentionPattern = regexp.MustCompile(`@(\d{6,20})\b`)

func (a *account) mentions(text string) (string, []string) {
	var names []string
	text = mentionPattern.ReplaceAllStringFunc(text, func(tag string) string {
		if name := a.people[tag[1:]+"@s.whatsapp.net"]; name != "" {
			names = append(names, name)
			return "@" + name
		}
		return tag
	})
	return text, names
}

func (a *account) CheckStatus(context.Context) (wacli.Status, error) {
	return wacli.Status{Authenticated: true, Connected: true, LinkedJID: self}, nil
}

func (a *account) AuthCmd() *exec.Cmd { return exec.Command("cmd", "/c", "echo demo") }
func (a *account) Close() error       { return nil }

func (a *account) ListChats(_ context.Context, limit int) ([]wacli.Chat, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]wacli.Chat, 0, len(a.chats))
	for _, c := range a.chats {
		out = append(out, *c)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return out[i].LastTS.After(out[j].LastTS)
	})
	return out[:min(limit, len(out))], nil
}

func (a *account) ListMessages(_ context.Context, jid string, limit int) ([]wacli.Message, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	list := a.msgs[jid]
	list = slices.Clone(list[max(0, len(list)-limit):])
	for i := range list {
		list[i].Reactions = slices.Clone(list[i].Reactions)
	}
	return list, nil
}

func (a *account) MessageDetail(_ context.Context, jid, id string) (wacli.Detail, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := a.detail[id]
	d.MsgID = id
	if m := a.find(jid, id); m != nil {
		d.Reactions = slices.Clone(m.Reactions)
	}
	return d, nil
}

func (a *account) filter(limit int, keep func(wacli.Message) bool) []wacli.Message {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []wacli.Message
	for _, list := range a.msgs {
		for _, m := range list {
			if keep(m) {
				out = append(out, m)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Timestamp.After(out[j].Timestamp) })
	return out[:min(limit, len(out))]
}

func (a *account) SearchMessages(_ context.Context, q, jid string, limit int) ([]wacli.Message, error) {
	q = strings.ToLower(q)
	return a.filter(limit, func(m wacli.Message) bool {
		return (jid == "" || m.ChatJID == jid) && strings.Contains(strings.ToLower(m.Text), q)
	}), nil
}

func (a *account) ListStarred(_ context.Context, jid string, limit int) ([]wacli.Message, error) {
	return a.filter(limit, func(m wacli.Message) bool { return m.Starred && (jid == "" || m.ChatJID == jid) }), nil
}

func (a *account) ListCalls(context.Context, int) ([]wacli.CallEvent, error) {
	now := time.Now()
	return []wacli.CallEvent{
		{ID: "C1", ChatJID: deniz, CallerName: "Deniz Aksoy", Timestamp: now.Add(-3 * time.Hour), Duration: 372 * time.Second},
		{ID: "C2", ChatJID: anne, CallerName: "Annem", Timestamp: now.Add(-26 * time.Hour), Missed: true},
		{ID: "C3", ChatJID: ece, CallerName: "Ece Yıldız", Timestamp: now.Add(-50 * time.Hour), Video: true, Outgoing: true, Duration: 48 * time.Second},
	}, nil
}

func (a *account) ChatInfo(_ context.Context, jid, kind string) (wacli.ChatInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.chat(jid)
	if c == nil {
		return wacli.ChatInfo{}, errors.New("sohbet bulunamadı")
	}
	info := wacli.ChatInfo{JID: jid, Name: c.Name, Kind: kind, Messages: len(a.msgs[jid])}
	if kind == "dm" {
		info.Phone = wacli.FormatPhone(jid)
		return info, nil
	}
	info.Created = time.Now().AddDate(-1, -2, 0)
	info.Members = []wacli.Member{{Name: "Deniz Aksoy", JID: deniz, Admin: true}, {Name: "Ece Yıldız", JID: ece}, {Name: "Mert Can", JID: mert}, {Name: "Selin Kaya", JID: selin}, {Name: i18n.T("core.you"), JID: self}}
	return info, nil
}

func (a *account) deliver(jid, id string) {
	step := func(after time.Duration, fn func(*wacli.Message)) {
		time.Sleep(after)
		a.mu.Lock()
		if m := a.find(jid, id); m != nil {
			fn(m)
		}
		a.touch(jid)
		a.mu.Unlock()
		a.emit(wacli.SyncEvent{Type: wacli.EventChanged})
	}
	step(600*time.Millisecond, func(m *wacli.Message) { m.Tick, m.DeliveredCount = wacli.TickDelivered, 1 })
	step(1200*time.Millisecond, func(m *wacli.Message) {
		m.Tick, m.ReadCount = wacli.TickRead, 1
		a.detail[id] = wacli.Detail{ReadBy: []wacli.Receipt{{Name: "Deniz Aksoy", JID: deniz, At: time.Now()}}}
	})
	a.emit(wacli.SyncEvent{Type: wacli.EventTyping, ChatJID: jid, Sender: "Deniz Aksoy", Active: true})
	time.Sleep(2 * time.Second)
	a.emit(wacli.SyncEvent{Type: wacli.EventTyping, ChatJID: jid, Sender: "Deniz Aksoy"})
	a.mu.Lock()
	a.add(wacli.Message{ChatJID: jid, SenderJID: deniz, Timestamp: time.Now(), Text: "Tamamdır, gördüm"})
	if c := a.chat(jid); c != nil {
		c.Unread, c.UnreadCount = true, c.UnreadCount+1
	}
	a.mu.Unlock()
	a.emit(wacli.SyncEvent{Type: wacli.EventChanged})
}

func (a *account) send(ctx context.Context, m wacli.Message, replyTo string) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(400 * time.Millisecond):
	}
	a.mu.Lock()
	if a.chat(m.ChatJID) == nil {
		a.mu.Unlock()
		return errors.New("bu numara WhatsApp kullanmıyor")
	}
	m.FromMe, m.Timestamp = true, time.Now()
	if q := a.find(m.ChatJID, replyTo); q != nil {
		m.Quote = &wacli.Quote{ID: q.ID, Sender: q.SenderName, Text: wacli.Describe(*q)}
	}
	id := a.add(m)
	a.mu.Unlock()
	a.emit(wacli.SyncEvent{Type: wacli.EventChanged})
	go a.deliver(m.ChatJID, id)
	time.Sleep(2 * time.Second)
	return nil
}

func (a *account) SendText(ctx context.Context, to, text, replyToID, _ string, _ []string) error {
	if strings.Contains(text, "hata") {
		return errors.New("bağlantı yok")
	}
	return a.send(ctx, wacli.Message{ChatJID: to, Text: text}, replyToID)
}

func (a *account) SendFile(ctx context.Context, f wacli.OutgoingFile) error {
	m, err := outgoing(f)
	if err != nil {
		return err
	}
	return a.send(ctx, m, f.ReplyToID)
}

func (a *account) SendPoll(ctx context.Context, to, question string, options []string, multi int) error {
	p := &wacli.Poll{Question: question, Selectable: multi}
	for _, o := range options {
		p.Options = append(p.Options, wacli.PollOption{Text: o})
	}
	return a.send(ctx, wacli.Message{ChatJID: to, MediaType: wacli.MediaPoll, Poll: p}, "")
}

func (a *account) SendLocation(ctx context.Context, to string, lat, lng float64, name string) error {
	return a.send(ctx, wacli.Message{ChatJID: to, MediaType: wacli.MediaLocation, Location: &wacli.Location{Lat: lat, Lng: lng, Name: name}}, "")
}

func (a *account) change(jid, id string, fn func(*wacli.Message)) error {
	a.mu.Lock()
	m := a.find(jid, id)
	if m == nil {
		a.mu.Unlock()
		return errors.New("mesaj bulunamadı")
	}
	fn(m)
	a.touch(jid)
	a.mu.Unlock()
	a.emit(wacli.SyncEvent{Type: wacli.EventChanged})
	return nil
}

func (a *account) VotePoll(_ context.Context, jid, id, _ string, options []string) error {
	return a.change(jid, id, func(m *wacli.Message) {
		if m.Poll == nil {
			return
		}
		p := *m.Poll
		p.Options = slices.Clone(p.Options)
		for i := range p.Options {
			o := &p.Options[i]
			o.Voters = slices.DeleteFunc(slices.Clone(o.Voters), func(v string) bool { return v == i18n.T("core.you") })
			if o.Mine = slices.Contains(options, o.Text); o.Mine {
				o.Voters = append(o.Voters, i18n.T("core.you"))
			}
		}
		m.Poll = &p
	})
}

func (a *account) SendReaction(_ context.Context, jid, id, _, emoji string) error {
	return a.change(jid, id, func(m *wacli.Message) {
		m.Reactions = slices.DeleteFunc(slices.Clone(m.Reactions), func(r wacli.Reaction) bool { return r.FromMe })
		if emoji != "" {
			m.Reactions = append(m.Reactions, wacli.Reaction{Emoji: emoji, Sender: i18n.T("core.you"), SenderJID: self, FromMe: true, At: time.Now()})
		}
	})
}

func (a *account) EditMessage(_ context.Context, jid, id, text string) error {
	return a.change(jid, id, func(m *wacli.Message) { m.Text, m.Edited = text, true })
}

func (a *account) DeleteMessage(_ context.Context, jid, id string, forEveryone bool) error {
	if forEveryone {
		return a.change(jid, id, func(m *wacli.Message) {
			m.Revoked, m.Text, m.MediaType, m.Poll, m.Reactions = true, "", "", nil, nil
		})
	}
	a.mu.Lock()
	a.msgs[jid] = slices.DeleteFunc(slices.Clone(a.msgs[jid]), func(m wacli.Message) bool { return m.ID == id })
	a.touch(jid)
	a.mu.Unlock()
	a.emit(wacli.SyncEvent{Type: wacli.EventChanged})
	return nil
}

func (a *account) ForwardMessage(ctx context.Context, src, id, to string) error {
	a.mu.Lock()
	found := a.find(src, id)
	if found == nil {
		a.mu.Unlock()
		return errors.New("mesaj bulunamadı")
	}
	m := *found
	a.mu.Unlock()
	m.ID, m.ChatJID, m.IsForwarded, m.Quote, m.Reactions, m.Tick = "", to, true, nil, nil, wacli.TickNone
	return a.send(ctx, m, "")
}

func (a *account) DownloadMedia(ctx context.Context, jid, id string) (string, error) {
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(1200 * time.Millisecond):
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	m, path := a.find(jid, id), a.files[id]
	if m == nil || path == "" {
		return "", errors.New("dosya artık WhatsApp sunucusunda yok")
	}
	m.LocalPath = path
	return path, nil
}

func (a *account) row(jid string, fn func(*wacli.Chat)) error {
	a.mu.Lock()
	c := a.chat(jid)
	if c != nil {
		fn(c)
	}
	a.mu.Unlock()
	a.emit(wacli.SyncEvent{Type: wacli.EventChanged})
	return nil
}

func (a *account) MarkRead(_ context.Context, jid string, _ bool) error {
	return a.row(jid, func(c *wacli.Chat) { c.Unread, c.UnreadCount = false, 0 })
}
func (a *account) MarkUnread(_ context.Context, jid string) error {
	return a.row(jid, func(c *wacli.Chat) { c.Unread = true })
}
func (a *account) SetPinned(_ context.Context, jid string, on bool) error {
	return a.row(jid, func(c *wacli.Chat) { c.Pinned = on })
}
func (a *account) SetMuted(_ context.Context, jid string, on bool) error {
	return a.row(jid, func(c *wacli.Chat) { c.Muted = on })
}
func (a *account) SetArchived(_ context.Context, jid string, on bool) error {
	return a.row(jid, func(c *wacli.Chat) { c.Archived = on })
}

func (a *account) BackfillHistory(ctx context.Context, _ string, _ int) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(2 * time.Second):
		return nil
	}
}

func (a *account) ProfilePicture(ctx context.Context, jid string, full bool) (string, error) {
	if jid == anne || jid == kanal {
		return "", nil
	}
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case <-time.After(300 * time.Millisecond):
	}
	return avatar(jid, full)
}

func (a *account) SendTyping(context.Context, string, bool) error { return nil }

func (a *account) SubscribePresence(_ context.Context, jid string) error {
	a.emit(wacli.SyncEvent{Type: wacli.EventPresence, ChatJID: jid, Active: jid == deniz, LastSeen: time.Now().Add(-42 * time.Minute)})
	return nil
}

func (a *account) StartSync(ctx context.Context) (<-chan wacli.SyncEvent, error) {
	out := make(chan wacli.SyncEvent, 8)
	go func() {
		defer close(out)
		out <- wacli.SyncEvent{Type: wacli.EventConnected}
		for {
			select {
			case <-ctx.Done():
				return
			case ev := <-a.events:
				select {
				case out <- ev:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, nil
}
