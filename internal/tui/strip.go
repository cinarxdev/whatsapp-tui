package tui

import (
	"context"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) stripHeight() int {
	if m.recording() {
		return 0
	}
	if m.focus == selection {
		if m.details {
			return min(5, len(m.detailLines())+1)
		}
		return 0
	}
	n := 0
	if m.reply.ID != "" || m.edit.ID != "" {
		n++
	}
	if len(m.files) > 0 {
		n += 1 + min(3, len(m.files))*2
	}
	return n + min(4, len(m.suggestions())) + m.matches.height()
}
func (m *Model) drawStrip() {
	s, t, r := m.canvas, m.t, m.l.strip
	if r.h == 0 {
		return
	}
	s.fill(r, t.side)
	y, x := r.y, r.x+2
	if m.focus == selection {
		if m.details {
			lines := m.detailLines()
			start := clamp(m.detailOffset, len(lines)-r.h+1)
			for i := start; i < len(lines) && y < r.end()-1; i++ {
				s.put(x, y, cut(lines[i], r.w-4), t.muted, t.side, false)
				y++
			}
			if len(lines) > r.h-1 {
				m.button(r.right()-2, r.y, "↑", t.amber, t.side, "detailup")
				m.button(r.right()-2, r.end()-2, "↓", t.amber, t.side, "detaildown")
			}
		}
		y = r.end() - 1
		for _, a := range m.messageActions() {
			if a.key == "enter" || a.key == "q" {
				continue
			}
			if x+width(a.label)+2 >= r.right() {
				break
			}
			fg := t.text
			if m.hover.action == "act" && m.hover.id == a.key {
				fg = t.amber
			}
			s.put(x, y, a.label, fg, t.side, false)
			s.put(x+width(a.label)+1, y, a.key, t.amber, t.side, false)
			s.mark(rect{x, y, width(a.label) + 2, 1}, "act", a.key, 0)
			x += width(a.label) + 5
		}
		return
	}
	if m.edit.ID != "" || m.reply.ID != "" {
		title := i18n.T("ui.replying") + "  " + display(m.reply.SenderName, m.reply.SenderJID) + "  " + summary(m.reply)
		if m.edit.ID != "" {
			title = i18n.T("ui.edit") + "  " + summary(m.edit)
		}
		s.put(x, y, cut(title, r.w-7), t.muted, t.side, false)
		m.button(r.right()-4, y, " × ", t.amber, t.side, "dismiss")
		y++
	}
	m.drawCompletions(y)
	y += m.matches.height()
	options := m.suggestions()
	start := max(0, m.completion-3)
	for i := start; i < min(len(options), start+4) && y < r.end(); i++ {
		fg := t.muted
		if i == m.completion {
			fg = t.amber
		}
		s.put(x, y, cut(options[i]+"  "+syntax(options[i]), r.w-4), fg, t.side, false)
		s.mark(rect{x, y, r.w - 4, 1}, "complete", options[i], i)
		y++
	}
	if len(m.files) > 0 && y < r.end() {
		m.fileStrip(y, r)
	}
}
func (m *Model) updateDetail() {
	id := ref{m.chat.JID, m.selected}
	if m.focus != selection || !m.details || id.id == "" {
		m.detailKey = ref{}
		return
	}
	if id == m.detailKey {
		return
	}
	m.detailKey = id
	m.detailOffset = 0
	v := m.current()
	m.detail = wacli.Detail{Reactions: v.Reactions}
	if awaitingID(v) || v.Tick == wacli.TickFailed {
		return
	}
	b := m.b
	m.run(m.paneJob(func(ctx context.Context) change {
		d, err := b.MessageDetail(ctx, id.chat, id.id)
		return func(m *Model) {
			if m.detailKey != id || m.issue(err, i18n.T("ui.detailFailed")) {
				return
			}
			if len(d.Reactions) == 0 {
				d.Reactions = v.Reactions
			}
			d.MsgID = id.id
			m.detail = d
		}
	}))
}
func receipts(items []wacli.Receipt, dm bool) string {
	var names []string
	for _, v := range items {
		var name string
		if !dm {
			name = display(v.Name, v.JID)
		}
		if !v.At.IsZero() {
			name = strings.TrimSpace(name + " " + v.At.Local().Format("15:04"))
		}
		if name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, ", ")
}
func (m *Model) detailLines() []string {
	d, v := m.detail, m.current()
	w := max(1, m.paneWidth()-4)
	var lines, rx []string
	add := func(s string) { lines = append(lines, wrap(s, w)...) }
	field := func(label, value string) {
		if value == "" {
			add(label)
			return
		}
		gap := max(1, min(11-width(label), w-width(label)-width(value)))
		add(label + strings.Repeat(" ", gap) + value)
	}
	for _, r := range d.Reactions {
		if r.FromMe {
			rx = append([]string{i18n.T("ui.you") + " " + reactionEmoji(r.Emoji)}, rx...)
		} else {
			rx = append(rx, reactionEmoji(r.Emoji)+" "+display(r.Sender, r.SenderJID))
		}
	}
	if len(rx) > 0 {
		field(i18n.T("ui.reactions"), strings.Join(rx, ", "))
	} else if !v.FromMe {
		add(i18n.T("ui.noReactions"))
	}
	if !v.FromMe {
		at := v.Timestamp.Local()
		month, weekday := dateNames(at)
		add(i18n.T("ui.dateTime", at.Day(), month, at.Year(), weekday, at.Format("15:04")))
		return lines
	}
	dm := m.chat.Kind == "dm"
	switch {
	case len(d.ReadBy) > 0:
		field(i18n.T("ui.read"), receipts(d.ReadBy, dm))
	case v.Tick == wacli.TickRead:
		add(i18n.T("ui.read"))
	default:
		add(i18n.T("ui.notRead"))
	}
	if len(d.Delivered) > 0 {
		field(i18n.T("ui.delivered"), receipts(d.Delivered, dm))
	} else if dm && v.Tick == wacli.TickDelivered {
		add(i18n.T("ui.delivered"))
	}
	return lines
}
