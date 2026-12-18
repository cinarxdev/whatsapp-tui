package tui

import (
	"context"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) search(jid, q string) {
	title := i18n.T("ui.findHere")
	if jid == "" {
		title = i18n.T("ui.findAll")
	}
	m.show(panel{kind: "search", scope: jid, title: title, query: q})
	if q == "" {
		return
	}
	b := m.b
	m.run(m.paneJob(func(ctx context.Context) change {
		rows, err := b.SearchMessages(ctx, q, jid, 100)
		return func(m *Model) {
			if m.popup.kind != "search" || m.popup.query != q || m.popup.scope != jid {
				return
			}
			m.results(rows, err)
		}
	}))
}
func (m *Model) starred() {
	m.starredIn("")
}
func (m *Model) starredIn(jid string) {
	m.show(panel{kind: "stars", scope: jid, title: i18n.T("ui.starred")})
	b := m.b
	m.run(m.paneJob(func(ctx context.Context) change {
		rows, err := b.ListStarred(ctx, jid, 100)
		return func(m *Model) {
			if m.popup.kind == "stars" && m.popup.scope == jid {
				m.results(rows, err)
			}
		}
	}))
}
func (m *Model) mediaResults(jid string, offset int) {
	m.show(panel{kind: "shared", scope: jid, title: i18n.T("profile.media")})
	b := m.b
	m.run(m.paneJob(func(ctx context.Context) change {
		const size = 100
		rows, err := b.ListMedia(ctx, jid, size+1, offset)
		return func(m *Model) {
			if m.popup.kind != "shared" || m.popup.scope != jid {
				return
			}
			m.results(rows[:min(size, len(rows))], err)
			if err != nil {
				return
			}
			if offset > 0 {
				m.popup.items = append([]item{{label: i18n.T("profile.newer"), run: func(m *Model) { m.mediaResults(jid, offset-size) }}}, m.popup.items...)
				m.popup.pos = 1
			}
			if len(rows) > size {
				m.popup.items = append(m.popup.items, item{label: i18n.T("profile.older"), run: func(m *Model) { m.mediaResults(jid, offset+size) }})
			}
		}
	}))
}
func (m *Model) results(rows []wacli.Message, err error) {
	if m.issue(err, i18n.T("ui.messagesFailed")) {
		m.popup = panel{}
		return
	}
	m.popup.items = nil
	for _, v := range rows {
		label := display(v.ChatName, v.ChatJID) + "  " + summary(v)
		if m.popup.kind == "shared" {
			label = day(v.Timestamp, m.now, true) + "  " + wacli.Describe(v)
		}
		m.popup.items = append(m.popup.items, item{label: label, run: func(m *Model) {
			if v.ChatJID != "" && (v.ChatJID != m.chat.JID || !m.opened) {
				m.openByID(v.ChatJID)
			}
			m.goTo(v.ID)
		}})
	}
	if len(rows) == 0 {
		m.popup.items = []item{{label: i18n.T("ui.noResults")}}
	}
}
func (m *Model) openByID(id string) {
	m.openChat(wacli.Chat{JID: id, Kind: "dm"})
}
func (m *Model) openChat(fallback wacli.Chat) {
	for _, c := range m.chats {
		if c.JID == fallback.JID {
			m.query = ""
			m.tab = 0
			if c.Archived {
				m.tab = 4
			}
			m.filter(false)
			m.choose(c, true)
			m.keepChatVisible()
			return
		}
	}
	m.choose(fallback, true)
}
func (m *Model) calls() {
	m.show(panel{kind: "calls", title: i18n.T("ui.calls")})
	b := m.b
	m.run(m.paneJob(func(ctx context.Context) change {
		rows, err := b.ListCalls(ctx, 100)
		return func(m *Model) {
			if m.popup.kind != "calls" {
				return
			}
			if m.issue(err, i18n.T("ui.callsFailed")) {
				m.popup = panel{}
				return
			}
			for _, c := range rows {
				label := i18n.T("ui.incoming")
				if c.Outgoing {
					label = i18n.T("ui.outgoing")
				}
				if c.Missed {
					label = i18n.T("ui.missed")
				}
				if c.Video {
					label = i18n.T("ui.videoCall", label)
				}
				label += "  " + display(c.CallerName, c.ChatJID) + "  " + day(c.Timestamp, time.Now(), true) + "  " + duration(c.Duration)
				m.popup.items = append(m.popup.items, item{label: label, run: func(m *Model) { m.openByID(c.ChatJID) }})
			}
			if len(rows) == 0 {
				m.popup.items = []item{{label: i18n.T("ui.noCalls")}}
			}
		}
	}))
}
