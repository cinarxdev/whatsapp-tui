package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type work func(context.Context, wacli.Backend) error
type outgoing struct {
	msg   wacli.Message
	send  work
	known map[string]bool
	match string
}

func (o *outgoing) matches(v wacli.Message) bool {
	since := o.msg.Timestamp.Add(-3 * time.Second)
	if o.known != nil {
		since = o.msg.Timestamp.Add(-2 * time.Minute)
	}
	if !v.FromMe || o.known[v.ID] || v.Timestamp.Before(since) {
		return false
	}
	if o.msg.IsForwarded {
		return true
	}
	if o.msg.MediaType == "" && o.msg.Poll == nil && o.msg.Location == nil {
		return v.MediaType == "" && strings.TrimSpace(v.Text) == strings.TrimSpace(o.msg.Text)
	}
	return v.MediaType != "" || v.Poll != nil || v.Location != nil
}

func (m *Model) settle() {
	for _, o := range append(m.justSent[:len(m.justSent):len(m.justSent)], m.pending[m.chat.JID]...) {
		if o.match != "" || o.msg.Tick == wacli.TickFailed {
			continue
		}
		for _, v := range m.stored {
			if !m.claimed[m.keyOf(v)] && o.matches(v) {
				o.match = v.ID
				m.transferSend(o.msg.ID, o.msg.Tick, v)
				m.claimed[m.keyOf(v)] = true
				if m.selected == o.msg.ID {
					m.selected = v.ID
				}
				break
			}
		}
	}
}

func (m *Model) enqueue(to string, v wacli.Message, send work) {
	m.serial++
	v.ChatJID, v.FromMe, v.Tick = to, true, wacli.TickPending
	v.SenderName, v.Timestamp = i18n.T("ui.you"), m.clock()
	v.ID = fmt.Sprintf("local:%d", m.serial)
	o := &outgoing{msg: v, send: send}
	m.pending[to] = append(m.pending[to], o)
	local := m.chat.JID == to
	m.inChat(to, func() {
		if m.loaded {
			o.known = make(map[string]bool)
			for _, s := range m.stored {
				o.known[s.ID] = s.FromMe
			}
		}
		delete(m.effects, effect{"scroll", ""})
		m.startEffect("send", v.ID, 240)
		if local && m.input != "" && m.enabled("composer") {
			lines := m.inputLines()
			m.clearing = lines[m.cursorLine(lines)].text
			m.startEffect("composer", "", 130)
		}
		m.follow = true
		m.combine()
	})
	m.sendNext(to)
}
func (m *Model) sendNext(to string) {
	if m.sending[to] {
		return
	}
	for _, o := range m.pending[to] {
		if o.msg.Tick == wacli.TickFailed {
			continue
		}
		m.sending[to] = true
		b := m.b
		m.queue(m.task(3*time.Minute, func(ctx context.Context) change {
			err := o.send(ctx, b)
			return func(m *Model) {
				delete(m.sending, to)
				if m.issue(err, i18n.T("ui.sendFailed")) {
					o.msg.Tick = wacli.TickFailed
					delete(m.claimed, ref{to, o.match})
					o.match = ""
				} else {
					items := m.pending[to]
					for i, v := range items {
						if v == o {
							m.pending[to] = append(items[:i], items[i+1:]...)
							break
						}
					}
					m.loadChats()
					m.inChat(to, func() {
						o.msg.Tick = wacli.TickSent
						if o.match == "" {
							m.startEffect("tick", o.msg.ID, 300)
						}
						m.justSent = append(m.justSent, o)
						m.loadMessages()
					})
				}
				m.inChat(to, func() {
					delete(m.cache, o.msg.ID)
					m.combine()
				})
				m.sendNext(to)
			}
		}))
		return
	}
}
func (m *Model) retry(id string) {
	for _, o := range m.pending[m.chat.JID] {
		if o.msg.ID == id && o.msg.Tick == wacli.TickFailed {
			o.msg.Tick = wacli.TickPending
			delete(m.cache, id)
			m.combine()
			m.sendNext(m.chat.JID)
		}
	}
}
func (m *Model) submit() {
	if m.recording() {
		m.finishRecord()
		return
	}
	text, to := strings.TrimSpace(m.input), m.chat.JID
	if to == "" && !strings.HasPrefix(text, "/yeni ") && !strings.HasPrefix(text, "/new ") {
		m.notify(i18n.T("ui.openChatFirst"), true)
		return
	}
	if text == "" && len(m.files) == 0 {
		return
	}
	if m.edit.ID != "" {
		id := m.edit.ID
		m.enqueue(to, wacli.Message{Text: text, Edited: true}, func(ctx context.Context, b wacli.Backend) error { return b.EditMessage(ctx, to, id, text) })
		m.restoreEdit()
		m.endTyping()
		return
	} else if len(m.files) > 0 {
		for i, f := range m.files {
			caption := ""
			if i == 0 {
				caption = text
			}
			m.sendFile(to, f, caption, m.asDoc, false, m.reply)
		}
	} else if strings.HasPrefix(text, "/") && m.command(text) {
		return
	} else {
		m.sendText(to, text, m.reply)
	}
	m.draft = draft{}
	m.endTyping()
}
func quote(v wacli.Message) *wacli.Quote {
	if v.ID == "" {
		return nil
	}
	name := display(v.SenderName, v.SenderJID)
	if v.FromMe {
		name = i18n.T("ui.you")
	}
	return &wacli.Quote{ID: v.ID, Sender: name, Text: summary(v)}
}
func (m *Model) sendText(to, text string, reply wacli.Message) {
	wire := text
	var ids, names []string
	if m.chat.JID == to && m.chat.Kind == "group" && len(m.tags) > 0 && text == strings.TrimSpace(m.input) {
		wire, ids, names = m.taggedText()
	}
	m.enqueue(to, wacli.Message{Text: text, Mentions: names, Quote: quote(reply)}, func(ctx context.Context, b wacli.Backend) error {
		return b.SendText(ctx, to, wire, reply.ID, reply.SenderJID, ids)
	})
}
func (m *Model) sendFile(to string, f media.FileInfo, caption string, doc, voice bool, reply wacli.Message) {
	file := wacli.OutgoingFile{To: to, Path: f.Path, Caption: caption, AsDocument: doc, Voice: voice, ReplyToID: reply.ID, ReplyToSender: reply.SenderJID}
	k := f.Kind
	if doc {
		k = "document"
	}
	msg := wacli.Message{MediaType: k, LocalPath: f.Path, Filename: f.Name, Size: f.Size, Text: caption, Quote: quote(reply)}
	m.enqueue(to, msg, func(ctx context.Context, b wacli.Backend) error {
		return b.SendFile(ctx, file)
	})
}
func fileDescription(f media.FileInfo) string {
	return kindLabel(f.Kind) + "  " + media.HumanSize(f.Size)
}
func (m *Model) removeFile(i int) {
	if i < 0 || i >= len(m.files) {
		return
	}
	m.files = append(m.files[:i], m.files[i+1:]...)
	if len(m.files) == 0 {
		m.asDoc = false
	}
	m.fileStart = clamp(m.fileStart, len(m.files)-1)
}
func (m *Model) addFiles(paths []string) {
	for _, path := range paths {
		f, err := media.Describe(path)
		if !m.issue(err, i18n.T("ui.attachFailed")) {
			m.files = append(m.files, f)
		}
	}
	m.fileStart = max(0, len(m.files)-3)
	m.setFocus(box)
}
func (m *Model) pick(clipboard bool) {
	if m.chat.JID == "" {
		m.notify(i18n.T("ui.openChatFirst"), true)
		return
	}
	if m.edit.ID != "" {
		m.notify(i18n.T("ui.finishEdit"), true)
		return
	}
	id := m.chat.JID
	fn := media.PickFiles
	if clipboard {
		fn = media.ClipboardFiles
	}
	m.queue(m.task(5*time.Minute, m.paneJob(func(ctx context.Context) change {
		paths, err := fn(ctx)
		return func(m *Model) {
			if m.issue(err, i18n.T("ui.pickFailed")) {
				return
			}
			if len(paths) == 0 {
				if clipboard {
					m.notify(i18n.T("ui.emptyClipboard"), true)
				}
				return
			}
			if id != m.chat.JID {
				m.notify(i18n.T("ui.chatChanged"), true)
				return
			}
			m.addFiles(paths)
		}
	})))
}

type slashCommand struct{ tr, en, key string }

var commands = []slashCommand{
	{"/dosya", "/file", "file"},
	{"/anket", "/poll", "poll"},
	{"/konum", "/location", "location"},
	{"/yeni", "/new", "new"},
	{"/ara", "/search", "search"},
	{"/gecmis", "/history", "history"},
	{"/bilgi", "/info", "info"},
	{"/aramalar", "/calls", "calls"},
	{"/yildizli", "/starred", "starred"},
	{"/yardim", "/help", "help"},
}

func commandName(v string) string {
	for _, c := range commands {
		if v == c.tr || v == c.en {
			return c.tr
		}
	}
	return v
}
func syntax(v string) string {
	for _, c := range commands {
		if v == c.tr || v == c.en {
			return i18n.T("ui.syntax." + c.key)
		}
	}
	return ""
}
func fileArgs(s string) (string, string) {
	if p := strings.Trim(s, "\"'"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, ""
		}
	}
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') {
		path, cap, _ := strings.Cut(s[1:], s[:1])
		return path, strings.TrimSpace(cap)
	}
	for i := len(s) - 1; i > 0; i-- {
		if s[i] == ' ' {
			if _, err := os.Stat(s[:i]); err == nil {
				return s[:i], strings.TrimSpace(s[i+1:])
			}
		}
	}
	return filepath.Clean(s), ""
}
func (m *Model) command(text string) bool {
	cmd, args, _ := strings.Cut(text, " ")
	args = strings.TrimSpace(args)
	to := m.chat.JID
	help := func() bool { m.notify(i18n.T("ui.usage", cmd, syntax(cmd)), true); return true }
	switch commandName(cmd) {
	case "/dosya":
		if args == "" {
			m.pick(false)
			break
		}
		path, cap := fileArgs(args)
		n := len(m.files)
		m.addFiles([]string{path})
		if len(m.files) > n {
			m.setInput(cap)
		}
		return true
	case "/anket":
		fields := strings.Split(args, "|")
		if len(fields) < 3 {
			return help()
		}
		for i := range fields {
			fields[i] = strings.TrimSpace(fields[i])
			if fields[i] == "" {
				return help()
			}
		}
		p := &wacli.Poll{Question: fields[0], Selectable: 1}
		for _, s := range fields[1:] {
			p.Options = append(p.Options, wacli.PollOption{Text: s})
		}
		m.enqueue(to, wacli.Message{Poll: p}, func(ctx context.Context, b wacli.Backend) error { return b.SendPoll(ctx, to, fields[0], fields[1:], 1) })
	case "/konum":
		f := strings.Fields(args)
		if len(f) < 2 {
			return help()
		}
		lat, e := strconv.ParseFloat(f[0], 64)
		lng, e2 := strconv.ParseFloat(f[1], 64)
		if e != nil || e2 != nil || !(lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180) {
			return help()
		}
		name := strings.Join(f[2:], " ")
		m.enqueue(to, wacli.Message{Location: &wacli.Location{Lat: lat, Lng: lng, Name: name}}, func(ctx context.Context, b wacli.Backend) error { return b.SendLocation(ctx, to, lat, lng, name) })
	case "/yeni":
		num, body, _ := strings.Cut(args, " ")
		num = strings.TrimPrefix(num, "+")
		if num == "" || strings.Trim(num, "0123456789") != "" || strings.TrimSpace(body) == "" {
			return help()
		}
		jid := num + "@s.whatsapp.net"
		m.draft = draft{}
		m.endTyping()
		m.openByID(jid)
		m.sendText(jid, body, wacli.Message{})
		return true
	case "/ara":
		m.search("", args)
	case "/gecmis":
		m.chatAction("history")
	case "/bilgi":
		m.fetchInfo(true)
	case "/aramalar":
		m.calls()
	case "/yildizli":
		m.starred()
	case "/yardim":
		m.help()
	default:
		return false
	}
	m.draft = draft{}
	m.endTyping()
	return true
}
