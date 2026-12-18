package tui

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type action struct{ key, label string }

func (m *Model) operation(fail string, fn work) {
	b := m.b
	m.run(func(ctx context.Context) change {
		err := fn(ctx, b)
		return func(m *Model) {
			if !m.issue(err, fail) {
				m.refresh()
			}
		}
	})
}
func chatActions(c wacli.Chat) []action {
	a := []action{{"pin", i18n.T("ui.pin")}, {"mute", i18n.T("ui.mute")}, {"archive", i18n.T("ui.archive")}, {"unread", i18n.T("ui.markUnread")}, {"info", i18n.T("ui.info")}, {"history", i18n.T("ui.fetchHistory")}}
	if c.Pinned {
		a[0].label = i18n.T("ui.unpin")
	}
	if c.Muted {
		a[1].label = i18n.T("ui.unmute")
	}
	if c.Archived {
		a[2].label = i18n.T("ui.unarchive")
	}
	return append(a, action{"split", i18n.T("ui.split")})
}

var chatKeys = map[string]string{"alt+s": "pin", "alt+m": "mute", "alt+a": "archive", "alt+u": "unread", "alt+b": "info", "alt+g": "history"}

func (m *Model) listAction(c wacli.Chat, key string) {
	if key == "split" {
		m.split(c)
		return
	}
	if c.JID != m.chat.JID {
		if i := m.paneIndex(c.JID); i >= 0 {
			m.focusPane(i)
		} else {
			m.setFocus(list)
			m.preview(c)
		}
	}
	m.chatAction(key)
}

func (m *Model) chatAction(key string) {
	c := m.chat
	if c.JID == "" {
		return
	}
	if key == "info" {
		m.fetchInfo(true)
		return
	}
	if key == "unread" {
		m.opened = false
		m.needRead = false
	}
	if key == "history" {
		m.backfill(c)
		return
	}
	m.operation(i18n.T("ui.chatFailed"), func(ctx context.Context, b wacli.Backend) error {
		switch key {
		case "pin":
			return b.SetPinned(ctx, c.JID, !c.Pinned)
		case "mute":
			return b.SetMuted(ctx, c.JID, !c.Muted)
		case "archive":
			return b.SetArchived(ctx, c.JID, !c.Archived)
		case "unread":
			return b.MarkUnread(ctx, c.JID)
		}
		return nil
	})
}
func (m *Model) backfill(c wacli.Chat) {
	if m.backfilling {
		return
	}
	owner := m.pane
	m.backfilling = true
	m.startEffect("status", "", 140)
	b := m.b
	m.queue(m.task(100*time.Second, func(ctx context.Context) change {
		count := func() (int, error) {
			q, done := context.WithTimeout(ctx, 10*time.Second)
			defer done()
			info, err := localInfo(b, q, c.JID, c.Kind)
			return info.Messages, err
		}
		before, firstErr := count()
		pull, cancel := context.WithTimeout(ctx, 75*time.Second)
		defer cancel()
		err := b.BackfillHistory(pull, c.JID, 50)
		var after int
		var lastErr error
		if err == nil {
			after, lastErr = count()
		}
		return func(m *Model) {
			if owner.chat.JID == c.JID {
				owner.backfilling = false
			}
			if m.issue(err, i18n.T("ui.historyFailed")) {
				return
			}
			n := max(0, after-before)
			switch {
			case firstErr != nil || lastErr != nil:
				m.notify(i18n.T("ui.historyUnknown"), true)
			case n == 0:
				m.notify(i18n.T("ui.historyEnd"), false)
			default:
				m.notify(plural("ui.older", n), false)
			}
			m.inChat(c.JID, func() { m.limit += max(50, n) })
			m.refresh()
		}
	}))
}
func awaitingID(v wacli.Message) bool {
	return v.Tick == wacli.TickPending || v.Tick == wacli.TickSent && strings.HasPrefix(v.ID, "local:")
}
func (m *Model) messageActions() []action {
	v := m.current()
	a := []action{{"y", i18n.T("ui.reply")}, {"x", i18n.T("ui.react")}, {"f", i18n.T("ui.forward")}, {"c", i18n.T("ui.copy")}}
	if v.FromMe && v.Text != "" {
		a = append(a, action{"e", i18n.T("ui.edit")})
	}
	a = append(a, action{"d", i18n.T("ui.delete")}, action{"i", i18n.T("ui.details")})
	if v.Quote != nil {
		a = append(a, action{"q", i18n.T("ui.toQuote")})
	}
	if v.MediaType != "" && v.Poll == nil && v.Location == nil {
		a = append(a, action{"o", i18n.T("ui.external")}, action{"s", i18n.T("ui.saveAs")})
	}
	if v.Tick == wacli.TickFailed {
		return []action{{"enter", i18n.T("ui.retry")}, {"c", i18n.T("ui.copy")}, {"d", i18n.T("ui.delete")}}
	}
	if awaitingID(v) {
		return []action{{"c", i18n.T("ui.copy")}}
	}
	return a
}

var linkPattern = regexp.MustCompile("https?://[^\\s<>]+")

func (m *Model) primary(v wacli.Message) {
	switch {
	case v.Tick == wacli.TickFailed:
		m.retry(v.ID)
	case v.Revoked || v.Tick == wacli.TickPending:
		return
	case v.Poll != nil:
		m.votePanel(v)
	case v.MediaType == "audio" || film(v.MediaType):
		m.download(v, "play", -1)
	case photoType(v.MediaType):
		m.download(v, "photo", -1)
	case v.MediaType == "document":
		if m.path(v) == "" {
			m.download(v, "", -1)
		} else {
			m.download(v, "external", -1)
		}
	default:
		url := ""
		for _, part := range parseSpans(v.Text, v.Mentions) {
			if part.url != "" {
				url = part.url
				break
			}
		}
		if v.Location != nil {
			url = fmt.Sprintf("https://maps.google.com/?q=%f,%f", v.Location.Lat, v.Location.Lng)
		}
		if url != "" {
			m.run(func(ctx context.Context) change {
				err := media.OpenURL(url)
				return func(m *Model) { m.issue(err, i18n.T("ui.linkFailed")) }
			})
		} else {
			m.menu(wacli.Chat{}, -1, -1)
		}
	}
}
func (m *Model) act(key string) {
	v := m.current()
	id := m.chat.JID
	if v.ID == "" {
		return
	}
	if awaitingID(v) && key != "c" && key != "esc" {
		return
	}
	if v.Tick == wacli.TickFailed && key != "c" && key != "d" && key != "enter" && key != "esc" {
		return
	}
	switch key {
	case "esc":
		m.escape()
	case "enter":
		m.primary(v)
	case "i":
		m.details = !m.details
		if m.details && m.index(v.ID) >= 0 && m.visible(m.blocks[m.index(v.ID)]) {
			m.reveal = 1
		}
	case "y":
		m.restoreEdit()
		m.reply = v
		m.setFocus(box)
	case "e":
		if v.FromMe && v.Text != "" && len(m.files) == 0 {
			if m.beforeEdit == nil {
				original := m.draft
				m.draft = draft{beforeEdit: &original}
			}
			m.edit = v
			m.setInput(v.Text)
			m.setFocus(box)
		} else {
			m.notify(i18n.T("ui.editOwn"), true)
		}
	case "c":
		text := clean(v.Text)
		if text == "" {
			text = summary(v)
		}
		m.run(func(ctx context.Context) change {
			err := media.CopyText(text)
			return func(m *Model) {
				if !m.issue(err, i18n.T("ui.copyFailed")) {
					m.notify(i18n.T("ui.copied"), false)
				}
			}
		})
	case "q":
		if v.Quote != nil {
			m.goTo(v.Quote.ID)
		}
	case "x":
		m.reactions(false)
	case "f":
		m.quick(true)
	case "d":
		p := panel{kind: "delete", title: i18n.T("ui.deletePrompt"), items: []item{{label: i18n.T("ui.cancel")}}}
		if v.FromMe && v.Tick != wacli.TickFailed {
			p.items = append(p.items, item{label: i18n.T("ui.deleteAll"), run: func(m *Model) { m.deleteMessage(id, v, true) }})
		}
		p.items = append(p.items, item{label: i18n.T("ui.deleteMe"), run: func(m *Model) { m.deleteMessage(id, v, false) }})
		m.show(p)
	case "o", "s":
		if v.MediaType == "" || v.Location != nil || v.Poll != nil {
			if key == "o" {
				m.primary(v)
			}
			return
		}
		action := "external"
		if key == "s" {
			action = "save"
		}
		m.download(v, action, -1)
	}
}
func (m *Model) deleteMessage(jid string, v wacli.Message, all bool) {
	if v.Tick == wacli.TickFailed {
		for i, o := range m.pending[jid] {
			if o.msg.ID == v.ID {
				m.pending[jid] = append(m.pending[jid][:i], m.pending[jid][i+1:]...)
				m.combine()
				return
			}
		}
		return
	}
	m.operation(i18n.T("ui.deleteFailed"), func(ctx context.Context, b wacli.Backend) error { return b.DeleteMessage(ctx, jid, v.ID, all) })
}
func (m *Model) reactions(more bool) {
	if more {
		m.emojiPanel(true)
		return
	}
	v := m.current()
	p := panel{kind: "react", title: i18n.T("ui.react")}
	for _, icon := range strings.Fields("👍 ❤️ 😂 😮 😢 🙏 🔥") {
		p.items = append(p.items, m.reactionItem(v, icon))
	}
	p.items = append(p.items, item{label: "+", run: func(m *Model) { m.emojiPanel(true) }})
	m.show(p)
}
func (m *Model) votePanel(v wacli.Message) {
	poll, id := v.Poll, m.chat.JID
	p := panel{kind: "vote", title: single(poll.Question)}
	chosen := make([]bool, len(poll.Options))
	for i, o := range poll.Options {
		chosen[i] = o.Mine
		p.items = append(p.items, item{label: single(o.Text), chosen: o.Mine, run: func(m *Model) {
			if poll.Selectable > 0 && !chosen[i] {
				count := 0
				for _, on := range chosen {
					if on {
						count++
					}
				}
				if count >= poll.Selectable {
					clear(chosen)
				}
			}
			chosen[i] = !chosen[i]
			for j, on := range chosen {
				p.items[j].chosen = on
			}
			p.pos = i
			m.show(p)
		}})
	}
	p.items = append(p.items, item{label: i18n.T("ui.vote"), run: func(m *Model) {
		var votes []string
		for i, on := range chosen {
			if on {
				votes = append(votes, poll.Options[i].Text)
			}
		}
		m.operation(i18n.T("ui.voteFailed"), func(ctx context.Context, b wacli.Backend) error { return b.VotePoll(ctx, id, v.ID, v.SenderJID, votes) })
	}})
	m.show(p)
}
func (m *Model) fetchInfo(show bool) {
	c := m.chat
	if c.JID == "" {
		return
	}
	if show {
		m.openProfile(c.JID, c.Name, c.Kind)
	} else {
		m.loadInfo(c.JID, c.Kind)
	}
}
