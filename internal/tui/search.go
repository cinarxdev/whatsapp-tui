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
	m.run(func(ctx context.Context) change {
		rows, err := b.SearchMessages(ctx, q, jid, 100)
		return func(m *Model) {
			if m.popup.kind != "search" || m.popup.query != q || m.popup.scope != jid {
				return
			}
			m.results(rows, err)
		}
	})
}
func (m *Model) starred() {
	m.show(panel{kind: "stars", title: i18n.T("ui.starred")})
	b := m.b
	m.run(func(ctx context.Context) change {
		rows, err := b.ListStarred(ctx, "", 100)
		return func(m *Model) {
			if m.popup.kind == "stars" {
				m.results(rows, err)
			}
		}
	})
}
func (m *Model) results(rows []wacli.Message, err error) {
	if m.issue(err, i18n.T("ui.messagesFailed")) {
		m.popup = panel{}
		return
	}
	m.popup.items = nil
	for _, v := range rows {
		label := display(v.ChatName, v.ChatJID) + "  " + summary(v)
		m.popup.items = append(m.popup.items, item{label: label, run: func(m *Model) {
			if v.ChatJID != "" && v.ChatJID != m.chat.JID {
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
	for _, c := range m.chats {
		if c.JID == id {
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
	m.choose(wacli.Chat{JID: id, Kind: "dm"}, true)
}
func (m *Model) calls() {
	m.show(panel{kind: "calls", title: i18n.T("ui.calls")})
	b := m.b
	m.run(func(ctx context.Context) change {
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
	})
}
