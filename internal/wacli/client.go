package wacli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/proc"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

type Client struct {
	bin    string
	global []string

	mu    sync.Mutex
	store *store
}

type Options struct {
	Account string
	Store   string
	Binary  string
}

func NewClient(o Options) (*Client, error) {
	c := &Client{bin: o.Binary}
	if o.Account != "" {
		c.global = append(c.global, "--account", o.Account)
	}
	if o.Store != "" {
		c.global = append(c.global, "--store", o.Store)
	}
	if c.bin != "" {
		if _, err := os.Stat(c.bin); err != nil {
			return nil, errors.New(i18n.T("core.wacli_missing"))
		}
		return c, nil
	}
	if p, err := exec.LookPath("wacli"); err == nil {
		c.bin = p
		return c, nil
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, "AppData", "Local", "Programs", "wacli", "wacli.exe"),
		filepath.Join(home, "go", "bin", "wacli"),
		filepath.Join(home, ".local", "bin", "wacli"),
	} {
		if _, err := os.Stat(p); err == nil {
			c.bin = p
			return c, nil
		}
	}
	return nil, errors.New(i18n.T("core.wacli_missing"))
}

func (c *Client) command(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, c.bin, append(append([]string(nil), c.global...), args...)...)
}

func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.store != nil {
		c.store.close()
		c.store = nil
	}
	return nil
}

func (c *Client) extras() *store {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.store
}

type envelope struct {
	Data  json.RawMessage `json:"data"`
	Error json.RawMessage `json:"error"`
}

func (c *Client) run(ctx context.Context, args ...string) (json.RawMessage, error) {
	cmd := c.command(ctx, append([]string{"--json"}, args...)...)
	proc.Hide(cmd)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	runErr := cmd.Run()
	if ctx.Err() != nil {
		return nil, errors.New(i18n.T("core.timeout"))
	}
	var env envelope
	for _, out := range [][]byte{stdout.Bytes(), stderr.Bytes()} {
		i := bytes.IndexByte(out, '{')
		if i < 0 || json.Unmarshal(bytes.TrimSpace(out[i:]), &env) != nil {
			continue
		}
		if msg := errorText(env.Error); msg != "" {
			return env.Data, errors.New(msg)
		}
		if runErr == nil {
			return env.Data, nil
		}
	}
	if runErr == nil {
		return nil, nil
	}
	if msg := strings.TrimSpace(stderr.String()); msg != "" {
		return nil, errors.New(msg)
	}
	return nil, runErr
}

func (c *Client) do(ctx context.Context, args ...string) error {
	_, err := c.run(ctx, args...)
	return err
}

func errorText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) == nil {
		if s := firstString(m, "message", "error", "detail"); s != "" {
			return s
		}
	}
	return string(raw)
}

func (c *Client) CheckStatus(ctx context.Context) (Status, error) {
	var st Status
	data, err := c.run(ctx, "doctor")
	if len(data) > 0 {
		_ = json.Unmarshal(data, &st)
	}
	if st.StoreDir == "" {
		return st, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.store == nil && st.Authenticated {
		c.store = openStore(st.StoreDir, st.LinkedJID)
	}
	return st, nil
}

func (c *Client) AuthCmd() *exec.Cmd { return c.command(context.Background(), "auth") }

func (c *Client) ListChats(ctx context.Context, limit int) ([]Chat, error) {
	data, err := c.run(ctx, "chats", "list", "--limit", strconv.Itoa(limit))
	if err != nil {
		return nil, err
	}
	s := c.extras()
	var chats []Chat
	for _, m := range records(data, "chats") {
		jid := firstString(m, "jid")
		if jid == "" || jid == "status@broadcast" {
			continue
		}
		ch := Chat{
			JID:         jid,
			Name:        firstString(m, "name"),
			Kind:        kindOf(jid),
			LastTS:      timeOf(m, "last_message_ts"),
			UnreadCount: intOf(m, "unread_count"),
			Pinned:      boolOf(m, "pinned"),
			Archived:    boolOf(m, "archived"),
		}
		ch.Unread = boolOf(m, "unread") || ch.UnreadCount > 0
		until := intOf(m, "muted_until")
		ch.Muted = until < 0 || int64(until) > time.Now().Unix()
		switch {
		case ch.Kind == "dm":
			ch.Name = s.display(jid, ch.Name)
		case ch.Name == "" || strings.Contains(ch.Name, "@"):
			ch.Name = i18n.T("core.unnamed_" + ch.Kind)
		}
		if s != nil {
			s.preview(ctx, &ch)
		}
		chats = append(chats, ch)
	}
	sort.SliceStable(chats, func(i, j int) bool {
		if chats[i].Pinned != chats[j].Pinned {
			return chats[i].Pinned
		}
		return chats[i].LastTS.After(chats[j].LastTS)
	})
	return chats, nil
}

func kindOf(jid string) string {
	switch {
	case strings.HasSuffix(jid, "@g.us"):
		return "group"
	case strings.HasSuffix(jid, "@newsletter"):
		return "channel"
	}
	return "dm"
}

func (c *Client) ListMessages(ctx context.Context, chatJID string, limit int) ([]Message, error) {
	data, err := c.run(ctx, "messages", "list", "--chat", chatJID, "--limit", strconv.Itoa(limit))
	if err != nil {
		return nil, err
	}
	msgs, reactions := c.parse(data)
	slices.Reverse(msgs)
	s := c.extras()
	if s != nil {
		if all, err := s.reactions(ctx, chatJID, ""); err == nil {
			reactions = all
		}
	}
	for i := range msgs {
		msgs[i].Reactions = reactions[msgs[i].ID]
	}
	if s == nil || len(msgs) == 0 {
		return msgs, nil
	}
	group, members := kindOf(chatJID) == "group", 0
	if group {
		members = s.memberCount(ctx, chatJID)
	}
	polls := s.polls(ctx, chatJID)
	sizes := s.fileSizes(ctx, chatJID, msgs[0].Timestamp)
	for i := range msgs {
		m := &msgs[i]
		m.Tick = tick(m.FromMe, m.DeliveredCount, m.ReadCount, members, group)
		m.Size = sizes[m.ID]
		if p := polls[m.ID]; p != nil && !m.Revoked {
			m.Poll, m.MediaType, m.Text = p, MediaPoll, ""
		}
		if m.MediaType == MediaLocation {
			m.Location = s.location(ctx, chatJID, m.ID)
		}
	}
	return msgs, nil
}

func (c *Client) parse(data json.RawMessage) ([]Message, map[string][]Reaction) {
	s := c.extras()
	items := records(data, "messages")
	reactions := map[string][]Reaction{}
	for _, m := range slices.Backward(items) {
		if target := firstString(m, "ReactionToID"); target != "" {
			jid := firstString(m, "SenderJID")
			reactions[target] = applyReaction(reactions[target], Reaction{
				Emoji: firstString(m, "ReactionEmoji"), Sender: s.display(jid, firstString(m, "SenderName")),
				SenderJID: jid, FromMe: boolOf(m, "FromMe"), At: timeOf(m, "Timestamp"),
			})
		}
	}
	msgs := make([]Message, 0, len(items))
	for _, m := range items {
		if firstString(m, "ReactionToID") == "" && !boolOf(m, "DeletedForMe") {
			msgs = append(msgs, s.message(m))
		}
	}
	return msgs, reactions
}

func (s *store) message(m map[string]any) Message {
	msg := Message{
		ID:             firstString(m, "MsgID"),
		ChatJID:        firstString(m, "ChatJID"),
		ChatName:       firstString(m, "ChatName"),
		SenderJID:      firstString(m, "SenderJID"),
		SenderName:     i18n.T("core.you"),
		FromMe:         boolOf(m, "FromMe"),
		Timestamp:      timeOf(m, "Timestamp"),
		MediaType:      strings.ToLower(firstString(m, "MediaType")),
		Filename:       firstString(m, "Filename"),
		MimeType:       firstString(m, "MimeType"),
		LocalPath:      firstString(m, "LocalPath"),
		Edited:         boolOf(m, "Edited"),
		Revoked:        boolOf(m, "Revoked"),
		IsForwarded:    boolOf(m, "IsForwarded"),
		Starred:        boolOf(m, "Starred"),
		DeliveredCount: intOf(m, "DeliveredTo"),
		ReadCount:      intOf(m, "ReadBy"),
	}
	switch msg.MediaType {
	case "ptt":
		msg.MediaType = MediaAudio
	case "live_location":
		msg.MediaType = MediaLocation
	}
	if msg.LocalPath != "" {
		if _, err := os.Stat(msg.LocalPath); err != nil {
			msg.LocalPath = ""
		}
	}
	if !msg.FromMe {
		msg.SenderName = s.display(msg.SenderJID, firstString(m, "SenderName"))
	}
	msg.Tick = tick(msg.FromMe, msg.DeliveredCount, msg.ReadCount, 0, kindOf(msg.ChatJID) == "group")
	if msg.Revoked {
		return msg
	}
	msg.Text = firstString(m, "MediaCaption")
	if msg.Text == "" {
		msg.Text = cleanText(msg.MediaType, firstString(m, "Text"))
	}
	if msg.Text == "" && msg.MediaType == "" {
		msg.Text = firstString(m, "DisplayText")
		if msg.Text == "" || msg.Text == "(message)" {
			msg.Text = i18n.T("core.unsupported")
		}
	}
	msg.Text, msg.Mentions = s.mentions(msg.Text)
	if id := firstString(m, "quoted_msg_id"); id != "" {
		sender := firstString(m, "quoted_sender_jid")
		msg.Quote = &Quote{ID: id, Sender: i18n.T("core.you"), Text: cleanText("", firstString(m, "quoted_text"))}
		if !s.isSelf(sender) {
			msg.Quote.Sender = s.display(sender, firstString(m, "quoted_sender_name"))
		}
		if msg.Quote.Text == "" {
			msg.Quote.Text = i18n.T("core.message")
		}
	}
	return msg
}

var mediaKeys = map[string]string{
	MediaImage: "core.photo", MediaVideo: "core.video", MediaGIF: "core.gif", MediaAudio: "core.voice", "ptt": "core.voice",
	MediaSticker: "core.sticker", MediaDocument: "core.document", MediaLocation: "core.location", "live_location": "core.live_location", MediaPoll: "core.poll",
}

func mediaLabel(kind string) string {
	if k, ok := mediaKeys[kind]; ok {
		return i18n.T(k)
	}
	return ""
}

func cleanText(media, text string) string {
	kind := strings.ToLower(strings.TrimSpace(text))
	if k, ok := strings.CutPrefix(kind, "sent "); ok {
		kind = k
	} else if strings.HasPrefix(kind, "[") && strings.HasSuffix(kind, "]") {
		kind = strings.Trim(kind, "[]")
	} else {
		return text
	}
	label := mediaLabel(kind)
	switch {
	case label == "":
		return text
	case media != "":
		return ""
	}
	return label
}

func describe(media, text, file string) string {
	label := mediaLabel(media)
	if media == MediaDocument && file != "" {
		label = file
	}
	switch {
	case label == "" && text == "":
		return i18n.T("core.message")
	case label == "":
		return text
	case text == "" || text == label:
		return label
	}
	return label + ": " + text
}

func Describe(m Message) string {
	if m.Revoked {
		return i18n.T("core.deleted")
	}
	text := m.Text
	if m.Poll != nil {
		text = m.Poll.Question
	}
	return strings.Join(strings.Fields(describe(m.MediaType, text, m.Filename)), " ")
}

func (c *Client) MessageDetail(ctx context.Context, chatJID, msgID string) (Detail, error) {
	s := c.extras()
	if s == nil {
		return Detail{MsgID: msgID}, errors.New(i18n.T("core.no_db_detail"))
	}
	return s.detail(ctx, chatJID, msgID)
}

func (c *Client) SearchMessages(ctx context.Context, query, chatJID string, limit int) ([]Message, error) {
	args := []string{"messages", "search", "--limit", strconv.Itoa(limit)}
	if chatJID != "" {
		args = append(args, "--chat", chatJID)
	}
	return c.messageList(ctx, append(args, "--", query)...)
}

func (c *Client) ListStarred(ctx context.Context, chatJID string, limit int) ([]Message, error) {
	args := []string{"messages", "starred", "--limit", strconv.Itoa(limit)}
	if chatJID != "" {
		args = append(args, "--chat", chatJID)
	}
	return c.messageList(ctx, args...)
}

func (c *Client) messageList(ctx context.Context, args ...string) ([]Message, error) {
	data, err := c.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	msgs, _ := c.parse(data)
	for i := range msgs {
		if kindOf(msgs[i].ChatJID) == "dm" {
			msgs[i].ChatName = c.extras().display(msgs[i].ChatJID, msgs[i].ChatName)
		}
	}
	return msgs, nil
}

func (c *Client) ListCalls(ctx context.Context, limit int) ([]CallEvent, error) {
	data, err := c.run(ctx, "calls", "list", "--limit", strconv.Itoa(limit))
	if err != nil {
		return nil, err
	}
	var out []CallEvent
	for _, m := range records(data, "calls") {
		chat := firstString(m, "chat_jid")
		name := firstString(m, "chat_name")
		if kindOf(chat) == "dm" {
			name = c.extras().display(chat, name)
		}
		out = append(out, CallEvent{
			ID:         firstString(m, "call_id"),
			ChatJID:    chat,
			CallerName: name,
			Timestamp:  timeOf(m, "timestamp"),
			Video:      firstString(m, "media") == "video",
			Outgoing:   firstString(m, "direction") == "outbound",
			Missed:     slices.Contains([]string{"missed", "rejected", "unavailable"}, firstString(m, "outcome")),
			Duration:   time.Duration(intOf(m, "duration_secs")) * time.Second,
		})
	}
	return out, nil
}

func (c *Client) ChatInfo(ctx context.Context, jid, kind string) (ChatInfo, error) {
	info := ChatInfo{JID: jid, Kind: kind}
	s := c.extras()
	if s != nil {
		info.Messages = s.count(ctx, `SELECT COUNT(*) FROM messages WHERE chat_jid = ? AND COALESCE(reaction_to_id,'') = ''`, jid)
	}
	if kind != "group" {
		info.Name = s.display(jid, "")
		if strings.HasSuffix(jid, "@s.whatsapp.net") {
			info.Phone = FormatPhone(jid)
		}
		return info, nil
	}
	if s == nil {
		return info, errors.New(i18n.T("core.no_db_group"))
	}
	if info.Members = s.members(ctx, jid); len(info.Members) == 0 {
		if err := c.do(ctx, "groups", "info", "--jid", jid); err != nil {
			return info, err
		}
		info.Members = s.members(ctx, jid)
	}
	var created int64
	_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(name,''), COALESCE(created_ts,0) FROM groups WHERE jid = ?`, jid).Scan(&info.Name, &created)
	if created > 0 {
		info.Created = time.Unix(created, 0)
	}
	sort.SliceStable(info.Members, func(i, j int) bool {
		a, b := info.Members[i], info.Members[j]
		if a.Admin != b.Admin {
			return a.Admin
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return info, nil
}

func reply(args []string, id, sender string) []string {
	if id != "" {
		args = append(args, "--reply-to", id)
		if sender != "" {
			args = append(args, "--reply-to-sender", sender)
		}
	}
	return args
}

func (c *Client) SendText(ctx context.Context, to, text, replyToID, replyToSender string, mentions []string) error {
	args := []string{"send", "text", "--to", to, "--message", text}
	for _, jid := range mentions {
		args = append(args, "--mention", jid)
	}
	return c.do(ctx, reply(args, replyToID, replyToSender)...)
}

func (c *Client) SendFile(ctx context.Context, f OutgoingFile) error {
	args := []string{"send", "file", "--to", f.To, "--file", f.Path}
	if f.Voice {
		args = []string{"send", "voice", "--to", f.To, "--file", f.Path}
	} else {
		if f.AsDocument {
			args = append(args, "--as", "document")
		}
		if f.Caption != "" {
			args = append(args, "--caption", f.Caption)
		}
	}
	return c.do(ctx, reply(args, f.ReplyToID, f.ReplyToSender)...)
}

func withOptions(args, options []string) []string {
	for _, o := range options {
		args = append(args, "--option", o)
	}
	return args
}

func (c *Client) SendPoll(ctx context.Context, to, question string, options []string, multi int) error {
	args := []string{"send", "poll", "--to", to, "--question", question}
	if multi > 1 {
		args = append(args, "--multi", strconv.Itoa(multi))
	}
	return c.do(ctx, withOptions(args, options)...)
}

func (c *Client) VotePoll(ctx context.Context, chatJID, msgID, senderJID string, options []string) error {
	args := []string{"poll", "vote", "--to", chatJID, "--id", msgID}
	if senderJID != "" {
		args = append(args, "--sender", senderJID)
	}
	return c.do(ctx, withOptions(args, options)...)
}

func (c *Client) SendLocation(ctx context.Context, to string, lat, lng float64, name string) error {
	args := []string{"send", "location", "--to", to,
		"--latitude", strconv.FormatFloat(lat, 'f', 6, 64), "--longitude", strconv.FormatFloat(lng, 'f', 6, 64)}
	if name != "" {
		args = append(args, "--name", name)
	}
	return c.do(ctx, args...)
}

func (c *Client) SendReaction(ctx context.Context, to, msgID, senderJID, reaction string) error {
	args := []string{"send", "react", "--to", to, "--id", msgID, "--reaction", reaction}
	if senderJID != "" {
		args = append(args, "--sender", senderJID)
	}
	return c.do(ctx, args...)
}

func (c *Client) EditMessage(ctx context.Context, chatJID, msgID, newText string) error {
	return c.do(ctx, "messages", "edit", "--chat", chatJID, "--id", msgID, "--message", newText)
}

func (c *Client) DeleteMessage(ctx context.Context, chatJID, msgID string, forEveryone bool) error {
	if forEveryone {
		return c.do(ctx, "messages", "revoke", "--chat", chatJID, "--id", msgID)
	}
	return c.do(ctx, "messages", "delete", "--chat", chatJID, "--id", msgID, "--for-me")
}

func (c *Client) ForwardMessage(ctx context.Context, srcChatJID, msgID, targetTo string) error {
	return c.do(ctx, "messages", "forward", "--chat", srcChatJID, "--id", msgID, "--to", targetTo)
}

func (c *Client) DownloadMedia(ctx context.Context, chatJID, msgID string) (string, error) {
	data, err := c.run(ctx, "media", "download", "--chat", chatJID, "--id", msgID, "--retry-on-phone")
	if err != nil {
		return "", err
	}
	var m map[string]any
	_ = json.Unmarshal(data, &m)
	path := firstString(m, "path", "local_path", "LocalPath", "file", "output")
	if s := c.extras(); path == "" && s != nil {
		_ = s.db.QueryRowContext(ctx, `SELECT COALESCE(local_path,'') FROM messages WHERE chat_jid = ? AND msg_id = ?`, chatJID, msgID).Scan(&path)
	}
	if path == "" {
		return "", errors.New(i18n.T("core.download_lost"))
	}
	return path, nil
}

func (c *Client) MarkRead(ctx context.Context, chatJID string, receipts bool) error {
	args := []string{"chats", "mark-read", "--chat", chatJID}
	if receipts {
		args = append(args, "--receipts")
	}
	return c.do(ctx, args...)
}

func (c *Client) MarkUnread(ctx context.Context, chatJID string) error {
	return c.do(ctx, "chats", "mark-unread", "--chat", chatJID)
}

func (c *Client) setState(ctx context.Context, chatJID, command string, on bool) error {
	if !on {
		command = "un" + command
	}
	return c.do(ctx, "chats", command, "--chat", chatJID)
}

func (c *Client) SetPinned(ctx context.Context, chatJID string, on bool) error {
	return c.setState(ctx, chatJID, "pin", on)
}

func (c *Client) SetMuted(ctx context.Context, chatJID string, on bool) error {
	return c.setState(ctx, chatJID, "mute", on)
}

func (c *Client) SetArchived(ctx context.Context, chatJID string, on bool) error {
	return c.setState(ctx, chatJID, "archive", on)
}

func (c *Client) BackfillHistory(ctx context.Context, chatJID string, count int) error {
	return c.do(ctx, "history", "backfill", "--chat", chatJID, "--count", strconv.Itoa(count), "--wait", "25s", "--idle-exit", "3s")
}

func (c *Client) SendTyping(ctx context.Context, to string, typing bool) error {
	sub := "paused"
	if typing {
		sub = "typing"
	}
	return c.do(ctx, "presence", sub, "--to", to)
}

func (c *Client) SubscribePresence(ctx context.Context, to string) error {
	return c.do(ctx, "presence", "subscribe", "--to", to, "--wait", "0")
}
