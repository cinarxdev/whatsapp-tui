package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) openProfile(jid, name, kind string) {
	m.show(panel{kind: "info", scope: jid, title: display(name, jid), profileKind: kind})
	m.profileMembers(m.info[jid])
	m.loadInfo(jid, kind)
}
func (m *Model) loadInfo(jid, kind string) {
	if m.loadingInfo[jid] {
		return
	}
	m.loadingInfo[jid] = true
	b := m.b
	m.run(func(ctx context.Context) change {
		info, err := b.ChatInfo(ctx, jid, kind)
		return func(m *Model) {
			delete(m.loadingInfo, jid)
			if err != nil && m.popup.kind == "info" && m.popup.scope == jid {
				m.popup.profileError = true
			}
			if err == nil {
				m.info[jid] = info
				if jid == m.chat.JID && len(info.Members) > 0 {
					m.updateCompletions()
				}
				if m.popup.kind == "info" && m.popup.scope == jid {
					m.profileMembers(info)
				}
			}
		}
	})
}
func (m *Model) profileMembers(info wacli.ChatInfo) {
	p := &m.popup
	p.items = nil
	if info.Name != "" {
		p.title = display(info.Name, p.scope)
	}
	for _, u := range info.Members {
		label := display(u.Name, u.JID)
		if u.Admin {
			label += "  " + i18n.T("ui.admin")
		}
		p.items = append(p.items, item{label: label})
	}
}
func (m *Model) profileArea() rect {
	if m.l.chat.w == 0 {
		return m.l.side
	}
	return m.l.chat
}
func (m *Model) profilePictureRect() rect {
	r := m.profileArea()
	rows := min((r.w-4)/2, r.h-6-min(4, len(m.popup.items)))
	if !m.s.Avatars || rows < 2 {
		return rect{}
	}
	if p := m.pictures[pictureID{m.popup.scope, true}]; p != nil && !p.busy && p.frame.Cols == 0 {
		rows = min(3, rows)
	}
	return rect{r.x + r.w/2 - rows, 2, rows * 2, rows}
}
func (m *Model) profileLayout() (a rect, height, count int) {
	p, r := m.popup, m.profileArea()
	a = m.profilePictureRect()
	if pic := m.pictures[pictureID{p.scope, true}]; a.h > 3 && (pic == nil || pic.busy) {
		a.x, a.w, a.h = r.x+r.w/2-3, 6, 3
	}
	height = a.h + 2
	if a.h > 0 {
		height++
	}
	if !m.info[p.scope].Created.IsZero() {
		height++
	}
	count = min(len(p.items), max(0, r.h-height-2))
	return
}
func (m *Model) drawProfile() {
	s, t, p, r := m.canvas, m.t, m.popup, m.profileArea()
	a, height, count := m.profileLayout()
	s.fill(r, t.base)
	info, known := m.info[p.scope]
	subtitle := ""
	if p.profileKind == "dm" {
		subtitle = single(info.Phone)
		if subtitle == "" && strings.HasSuffix(p.scope, "@s.whatsapp.net") {
			subtitle = single(wacli.FormatPhone(p.scope))
		}
	}
	if p.profileError && !known && subtitle == "" {
		subtitle = i18n.T("ui.infoFailed")
	}
	if known {
		if p.profileKind == "group" {
			subtitle = plural("ui.members", len(p.items))
		}
		if subtitle != "" {
			subtitle += "   "
		}
		subtitle += plural("ui.messages", info.Messages)
	}
	created := ""
	if !info.Created.IsZero() {
		created = i18n.T("ui.created", day(info.Created, m.now, false))
	}
	y := max(1, (r.h-height-count)/2)
	if count == len(p.items) || y+height+count < r.h-1 {
		y += m.panelShift()
	}
	inner := rect{r.x + 2, y, max(1, r.w-4), height + count}
	s.mark(r, "outside", "", 0)
	m.button(r.right()-3, 0, "×", t.muted, t.base, "dismiss")
	if a.h > 0 {
		a.y = y
		s.mark(a, "panel", "", 0)
		m.avatar(a, r, p.scope, p.title, true)
		y += a.h + 1
	}
	s.mark(rect{inner.x, y, inner.w, inner.end() - y}, "panel", "", 0)
	s.center(inner, y, p.title, t.text, t.base)
	s.center(inner, y+1, subtitle, t.green, t.base)
	y += 2
	if created != "" {
		s.center(inner, y, created, t.dim, t.base)
		y++
	}
	start := clamp(p.pos, len(p.items)-count)
	for i := 0; i < count; i++ {
		s.center(inner, y+i, p.items[start+i].label, t.muted, t.base)
	}
	if count < len(p.items) {
		s.center(inner, r.end()-1, fmt.Sprintf("↑ ↓  %d–%d / %d", start+1, start+count, len(p.items)), t.dim, t.base)
	}
}
