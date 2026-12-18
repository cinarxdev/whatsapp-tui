package tui

import (
	"context"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type stagedProfile interface {
	LocalChatInfo(context.Context, string, string) (wacli.ChatInfo, error)
	LiveChatInfo(context.Context, wacli.ChatInfo) wacli.ChatInfo
}

func localInfo(b wacli.Backend, ctx context.Context, jid, kind string) (wacli.ChatInfo, error) {
	if client, ok := b.(stagedProfile); ok {
		return client.LocalChatInfo(ctx, jid, kind)
	}
	return b.ChatInfo(ctx, jid, kind)
}

func (m *Model) openProfile(jid, name, kind string) {
	p := panel{kind: "info", scope: jid, title: display(name, jid), profileKind: kind}
	if m.popup.kind == "info" && m.popup.profileKind == "group" && kind == "dm" {
		parent := m.popup
		p.parent = &parent
	}
	m.show(p)
	m.loadInfo(jid, kind)
	if kind == "dm" && m.presence[jid].online == "" {
		b := m.b
		m.run(func(ctx context.Context) change { _ = b.SubscribePresence(ctx, jid); return nil })
	}
}

func (m *Model) loadInfo(jid, kind string) {
	if m.loadingInfo[jid] {
		return
	}
	m.loadingInfo[jid] = true
	b := m.b
	m.run(func(ctx context.Context) change {
		info, err := localInfo(b, ctx, jid, kind)
		return func(m *Model) {
			delete(m.loadingInfo, jid)
			show := false
			for _, p := range m.panes {
				if p.popup.kind == "info" && p.popup.scope == jid {
					show = true
					p.popup.profileError = err != nil
				}
			}
			if err != nil {
				return
			}
			if !m.ready {
				return
			}
			m.info[jid] = info
			if len(info.Members) > 0 {
				m.inChat(jid, m.updateCompletions)
			}
			client, ok := b.(stagedProfile)
			if !show || !ok || kind != "dm" && kind != "group" {
				return
			}
			m.loadingInfo[jid] = true
			m.run(func(ctx context.Context) change {
				full := client.LiveChatInfo(ctx, info)
				return func(m *Model) {
					delete(m.loadingInfo, jid)
					if current, ok := m.info[jid]; ok {
						current.About, current.BusinessName, current.Business = full.About, full.BusinessName, full.Business
						current.Calls, current.LastCall = full.Calls, full.LastCall
						m.info[jid] = current
					}
				}
			})
		}
	})
}

func (m *Model) profileArea() rect {
	if m.l.chat.w == 0 {
		return m.l.side
	}
	return m.l.chat
}

func (m *Model) profilePictureRect() rect {
	r := m.profileArea()
	h := min(14, r.h/4, (r.w-4)/2)
	if !m.s.Avatars || h < 2 {
		return rect{}
	}
	if pic := m.pictures[pictureID{m.popup.scope, true}]; !media.SixelEnabled() && pic != nil && !pic.busy && pic.frame.Cols == 0 {
		h = min(h, 3)
	}
	return rect{r.x + r.w/2 - h, 1 - m.popup.scroll, 2 * h, h}
}

func (m *Model) profileChat() wacli.Chat {
	p := m.popup
	info, known := m.info[p.scope]
	c := wacli.Chat{JID: p.scope, Kind: p.profileKind, Name: p.title}
	if m.chat.JID == p.scope {
		c = m.chat
	}
	for _, v := range m.chats {
		if v.JID == p.scope {
			c = v
			break
		}
		if info.AlternateJID != "" && v.JID == info.AlternateJID {
			c = v
		}
	}
	if known {
		c.Pinned, c.Archived, c.Muted = info.Pinned, info.Archived, info.Muted
		if info.Name != "" {
			c.Name = info.Name
		}
	}
	return c
}

func (m *Model) backProfile() {
	if p := m.popup.parent; p != nil {
		m.popup = *p
	} else {
		m.popup = panel{}
	}
}

func (m *Model) profileKey(key string) {
	p := &m.popup
	switch key {
	case "esc", "backspace", "ctrl+h":
		m.backProfile()
	case "home":
		p.scroll, p.pos = 0, 0
	case "end":
		p.scroll = p.page.bottom()
		p.pos = len(p.page.actions) - 1
	case "pgup", "pgdown":
		d := max(1, p.page.h-2)
		if key == "pgup" {
			d = -d
		}
		m.scrollProfile(d)
	case "up", "left", "down", "right":
		d := 1
		if key == "up" || key == "left" {
			d = -1
		}
		current := p.page.actions[p.pos]
		if current.end() <= p.scroll || current.y >= p.scroll+p.page.h {
			m.scrollProfile(d)
			return
		}
		next := p.pos + d
		if next < 0 || next >= len(p.page.actions) {
			m.scrollProfile(d)
			return
		}
		row := p.page.actions[next]
		if row.y >= p.scroll+p.page.h+1 || row.end() <= p.scroll-1 {
			m.scrollProfile(d * max(1, p.page.h-2))
			return
		}
		p.pos = next
		p.scroll = max(0, min(row.y, max(p.scroll, row.end()-p.page.h)))
	case "enter", " ":
		if row := p.page.actions[p.pos]; row.end() > p.scroll && row.y < p.scroll+p.page.h {
			m.profileAction(p.pos)
		}
	case "ctrl+f":
		m.search(m.profileChat().JID, "")
	case "alt+m", "alt+s":
		m.toggleProfile(chatKeys[key])
	default:
		for i, row := range p.page.actions {
			if row.key != "" && row.key == key {
				m.profileAction(i)
				return
			}
		}
	}
}

func (m *Model) scrollProfile(delta int) {
	p := &m.popup
	p.scroll = clamp(p.scroll+delta, p.page.bottom())
	first, last := -1, -1
	for i, row := range p.page.actions {
		if row.end() > p.scroll && row.y < p.scroll+p.page.h {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if first >= 0 {
		p.pos = max(first, min(last, p.pos))
	}
}

func (m *Model) profileAction(index int) {
	p := m.popup
	if index < 0 || index >= len(p.page.actions) {
		return
	}
	row := p.page.actions[index]
	m.popup.pos = index
	c := m.profileChat()
	switch row.action {
	case "message":
		m.popup = panel{}
		m.openChat(c)
	case "find":
		m.search(c.JID, "")
	case "pin", "mute":
		m.toggleProfile(row.action)
	case "media":
		m.mediaResults(c.JID, 0)
	case "stars":
		m.starredIn(c.JID)
	case "group":
		m.popup = panel{}
		m.openChat(wacli.Chat{JID: row.jid, Name: row.label, Kind: "group"})
	case "member":
		m.openProfile(row.jid, row.label, "dm")
	}
}

func (m *Model) toggleProfile(action string) {
	c, jid, b := m.profileChat(), m.popup.scope, m.b
	m.run(func(ctx context.Context) change {
		var err error
		if action == "pin" {
			err = b.SetPinned(ctx, c.JID, !c.Pinned)
		} else {
			err = b.SetMuted(ctx, c.JID, !c.Muted)
		}
		return func(m *Model) {
			if m.issue(err, i18n.T("ui.chatFailed")) {
				return
			}
			info := m.info[jid]
			if action == "pin" {
				info.Pinned = !c.Pinned
			} else {
				info.Muted, info.MutedUntil = !c.Muted, time.Time{}
			}
			m.info[jid] = info
			m.loadChats()
		}
	})
}
