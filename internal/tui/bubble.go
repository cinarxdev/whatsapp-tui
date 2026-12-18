package tui

import (
	"fmt"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type piece struct {
	decoration
	x                    int
	value, color, action string
	bold                 bool
	emoji                string
	mine, tick           bool
}
type row struct {
	picture              *media.Frame
	parts                []piece
	waveStart, waveWidth int
	w                    int
	action               string
}

func (r *row) add(v, fg, action string, bold bool) {
	if v == "" {
		return
	}
	r.parts = append(r.parts, piece{x: r.w, value: v, color: fg, action: action, bold: bold})
	r.w += width(v)
}

type bubble struct {
	rows     []row
	w, limit int
	group    bool
}

func (b *bubble) topPad() int {
	if b.group {
		return 1
	}
	return 0
}
func (b *bubble) height() int { return b.topPad() + len(b.rows) + 1 }
func (b *bubble) line(v, fg, action string, bold bool) {
	r := row{action: action}
	r.add(cut(v, b.limit), fg, "", bold)
	b.push(r)
}
func (b *bubble) push(r row) {
	b.w = min(b.limit, max(b.w, r.w))
	b.rows = append(b.rows, r)
}
func (t theme) tick(tick wacli.Tick) (string, string) {
	switch tick {
	case wacli.TickPending:
		return "◷", t.muted
	case wacli.TickFailed:
		return "!", t.red
	case wacli.TickRead:
		return "✓✓", t.blue
	case wacli.TickDelivered:
		return "✓✓", t.muted
	case wacli.TickSent:
		return "✓", t.muted
	}
	return "", t.muted
}
func summary(msg wacli.Message) string {
	if msg.Revoked {
		return i18n.T("ui.deleted")
	}
	if v := single(msg.Text); v != "" {
		return v
	}
	if msg.Poll != nil {
		return single(msg.Poll.Question)
	}
	if msg.Filename != "" {
		return single(msg.Filename)
	}
	return kindLabel(msg.MediaType)
}
func kindLabel(k string) string {
	switch k {
	case "image":
		return i18n.T("ui.image")
	case "sticker":
		return i18n.T("ui.sticker")
	case "audio":
		return i18n.T("ui.voice")
	case "video":
		return i18n.T("ui.video")
	case "gif":
		return i18n.T("ui.gif")
	case "location":
		return i18n.T("ui.location")
	case "poll":
		return i18n.T("ui.poll")
	}
	return i18n.T("ui.document")
}
func (m *Model) bubbleFor(msg wacli.Message, group bool) *bubble {
	id, t, w := msg.ID, m.t, m.maxWidth()
	if m.groupAvatar(msg) {
		w = min(w, m.paneWidth()-avatarGap-6)
	}
	dynamic := m.active == m.keyOf(msg) || m.loading(msg)
	if b := m.cache[id]; b != nil && b.limit == w && b.group == group && !dynamic {
		return b
	}
	b := &bubble{group: group, limit: w}
	if group && m.chat.Kind == "group" && !msg.FromMe {
		b.line(display(msg.SenderName, msg.SenderJID), t.member(msg.SenderJID), "", true)
	}
	if msg.IsForwarded {
		b.line(i18n.T("ui.forwarded"), t.muted, "", false)
	}
	if msg.Revoked {
		b.line(i18n.T("ui.deleted"), t.muted, "", false)
	} else {
		if q := msg.Quote; q != nil {
			b.line("│ "+display(q.Sender, ""), t.muted, "quote", true)
			b.line("│ "+single(q.Text), t.muted, "quote", false)
		}
		switch {
		case msg.Poll != nil:
			p := msg.Poll
			for _, v := range wrap(p.Question, w) {
				b.line(v, t.text, "vote", true)
			}
			for _, o := range p.Options {
				check := "○ "
				fg := t.text
				if o.Mine {
					check = "● "
					fg = t.green
				}
				count := fmt.Sprintf("  %d", len(o.Voters))
				b.line(check+cut(single(o.Text), w-width(count)-2)+count, fg, "vote", false)
			}
		case msg.Location != nil:
			l := msg.Location
			b.line(strings.TrimSpace(i18n.T("ui.location")+"  "+single(l.Name)), t.text, "", true)
			if l.Address != "" {
				b.line(single(l.Address), t.muted, "", false)
			}
			b.line(fmt.Sprintf("%.5f, %.5f", l.Lat, l.Lng), t.muted, "", false)
		case msg.MediaType != "":
			m.mediaRows(b, msg)
		}
		if msg.Text != "" && (msg.Poll == nil || msg.Poll.Question != msg.Text) {
			b.formatted(msg, t)
		}
	}
	if msg.Tick == wacli.TickFailed {
		b.line(i18n.T("ui.sendRetry"), t.red, "retry", true)
	}
	if len(msg.Reactions) > 0 {
		b.reactions(msg.Reactions, t)
	}
	b.stamp(msg, t)
	if !dynamic {
		m.cache[id] = b
	}
	return b
}
func reactionEmoji(s string) string {
	s = single(s)
	if s == "❤" {
		return "❤️"
	}
	return s
}
func (b *bubble) reactions(rx []wacli.Reaction, t theme) {
	counts := map[string]int{}
	mine := ""
	var order []string
	for _, v := range rx {
		e := reactionEmoji(v.Emoji)
		if v.FromMe {
			mine = e
		}
		if e == "" {
			continue
		}
		if counts[e] == 0 {
			order = append(order, e)
		}
		counts[e]++
	}
	r := row{action: "details"}
	for _, e := range order {
		item := fmt.Sprintf("%s %d", e, counts[e])
		if e == mine && counts[e] == 1 {
			item = e + " " + i18n.T("ui.you")
		}
		if r.w > 0 && r.w+2+width(item) > b.limit {
			b.push(r)
			r = row{action: "details"}
		}
		if r.w > 0 {
			r.w += 2
		}
		r.add(cut(item, b.limit), t.text, "details", e == mine)
		chip := &r.parts[len(r.parts)-1]
		chip.emoji, chip.mine = e, e == mine
	}
	if r.w > 0 {
		b.push(r)
	}
}
func (b *bubble) stamp(msg wacli.Message, t theme) {
	clock := msg.Timestamp.Local().Format("15:04")
	if msg.Edited {
		clock = i18n.T("ui.edited") + "  " + clock
	}
	if msg.Starred {
		clock = i18n.T("ui.star") + "  " + clock
	}
	tick, color := t.tick(msg.Tick)
	if tick != "" {
		tick = " " + tick
	}
	n := width(clock) + width(tick)
	if len(b.rows) == 0 || b.rows[len(b.rows)-1].w+2+n > b.limit {
		b.push(row{})
	}
	r := &b.rows[len(b.rows)-1]
	if r.w > 0 {
		r.w += 2
	}
	b.w = min(b.limit, max(b.w, r.w+n))
	r.w = max(0, b.w-n)
	r.add(cut(clock, b.w-width(tick)), t.muted, "", false)
	if value := cut(tick, b.w-r.w); value != "" {
		r.add(value, color, "", false)
		r.parts[len(r.parts)-1].tick = true
	}
}
func (m *Model) bubbleColor(msg wacli.Message, strength float64) string {
	if msg.ID == m.hover.id {
		strength = 1
	}
	if msg.FromMe {
		return blend(m.t.out, m.t.outSel, strength)
	}
	return blend(m.t.field, m.t.inSel, strength)
}
func (m *Model) bg(msg wacli.Message) string {
	if msg.ID == m.selected || msg.ID == m.flash {
		return m.bubbleColor(msg, 1)
	}
	return m.bubbleColor(msg, 0)
}
func (m *Model) drawBlock(i int) {
	msg, bl, s, t, v := m.messages[i], m.blocks[i], m.canvas, m.t, m.l.view
	b := bl.b
	shift, eighths := m.bubblePosition(i)
	y := v.y + bl.top - m.offset
	above := y - 1
	if m.progress("open", "") < .55 {
		above++
	}
	if msg.ID == m.unreadID && m.unreadID != "" {
		if above >= v.y && above < v.end() {
			s.center(v, above, plural("ui.unread", m.dividerCount), t.green, t.base)
		}
		above--
	}
	if bl.day && above >= v.y && above < v.end() {
		s.center(v, above, day(msg.Timestamp, m.now, false), t.dim, t.base)
	}
	strength := m.selectionStrength(msg.ID)
	bg := m.bubbleColor(msg, strength)
	y += shift
	if msg.FromMe {
		bg = blend(t.field, bg, m.progress("send", msg.ID))
		if shift > 0 && m.progress("send", msg.ID) < 1 {
			v.h = m.l.box.end() - v.y
		}
	}
	w := min(v.w, b.w+2)
	pad := min(2, max(0, (v.w-w)/2))
	x, bar := v.x+pad, v.x+pad-1
	if m.groupAvatar(msg) {
		x = v.x + 1 + avatarGap
		bar = x - 1
		if b.group {
			a := m.senderRect(i)
			m.avatar(a, v, msg.SenderJID, msg.SenderName, false)
			if msg.SenderJID != "" {
				s.mark(a.clip(v), "sender", msg.SenderJID, i)
			}
		}
	}
	if msg.FromMe {
		x = v.right() - pad - w
		bar = x + w
	}
	r := rect{x, y, w, bl.end - bl.top}
	area := r.clip(v)
	if area.h <= 0 {
		return
	}
	s.mark(area.clip(m.l.view), "message", msg.ID, i)
	for sy := area.y; sy < area.end(); sy++ {
		if strength > 0 {
			s.put(bar, sy, "▏", blend(t.base, t.amber, strength), t.base, true)
		}
		if sy == y && b.group || sy == r.end()-1 {
			edge := "▄"
			if sy == r.end()-1 {
				edge = "▀"
			}
			edgeColor := bg
			if msg.ID == m.flash {
				edgeColor = t.amber
			}
			back := t.base
			if eighths != 0 {
				edge = [...]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}[4-eighths]
				if sy == r.end()-1 {
					edgeColor, back = back, edgeColor
				}
			}
			s.put(x, sy, strings.Repeat(edge, w), edgeColor, back, false)
			continue
		}
		line := b.rows[sy-y-b.topPad()]
		s.fill(rect{x, sy, w, 1}, bg)
		if sy < m.l.view.end() && line.action != "" && line.action != "details" {
			s.mark(rect{x + 1, sy, w - 2, 1}, line.action, msg.ID, i)
		}
		if sy < m.l.view.end() && line.waveWidth > 0 {
			start, n := line.waveStart, line.waveWidth
			s.mark(rect{x + 1 + start, sy, min(w-2-start, n), 1}, "wave", msg.ID, i)
		}
		for _, p := range line.parts {
			value := cut(p.value, w-2-p.x)
			fg, fill := p.color, bg
			if p.mine {
				fill = blend(bg, "#FFFFFF", 0.14)
				fg = t.amber
			}
			if p.emoji != "" {
				pop := m.progress("chip:"+p.emoji, msg.ID)
				fill = blend(fill, t.amber, .38*(1-pop))
				if pop > .1 && pop < .85 {
					s.put(x+p.x, sy, " ", fill, fill, false)
					s.put(x+1+p.x+width(value), sy, " ", fill, fill, false)
				}
			}
			if p.tick {
				label, color := m.tickStyle(msg.Tick, "tick", msg.ID, bg)
				value, fg = cut(" "+label, w-2-p.x), color
			}
			if p.code {
				fill = blend(bg, t.text, .10)
			}
			s.putStyled(x+1+p.x, sy, value, fg, fill, p.bold, p.decoration)
			if sy < m.l.view.end() && p.action != "" {
				s.mark(rect{x + 1 + p.x, sy, width(value), 1}, p.action, msg.ID, i)
			}
		}
	}
	for k, row := range b.rows {
		if f := row.picture; f != nil {
			top := y + b.topPad() + k
			s.image(rect{x + 1, top, f.Cols, f.Rows}, area.clip(v), f.Sixel)
		}
	}
	if !msg.FromMe {
		s.dim(t, rect{v.x, area.y, v.w, area.h}, 1-m.progress("incoming", msg.ID))
	}
}
func (b *bubble) picture(f media.Frame, action string, t theme) {
	for i, line := range strings.Split(f.Text, "\n") {
		b.line(line, t.text, action, false)
		if i == 0 {
			b.rows[len(b.rows)-1].picture = &f
		}
	}
}
