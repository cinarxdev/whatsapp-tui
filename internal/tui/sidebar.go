package tui

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func ringBell() tea.Msg { _, _ = os.Stdout.WriteString("\a"); return nil }

func tabs() []string {
	return []string{i18n.T("ui.all"), i18n.T("ui.contacts"), i18n.T("ui.groups"), i18n.T("ui.channels"), i18n.T("ui.archived")}
}

type totals [5]int

func unreadMessages(c wacli.Chat) int {
	if unread(c) {
		return max(1, c.UnreadCount)
	}
	return 0
}
func tabCounts(chats []wacli.Chat) (n totals) {
	for _, c := range chats {
		v := unreadMessages(c)
		if c.Archived {
			n[4] += v
			continue
		}
		n[0] += v
		switch c.Kind {
		case "dm":
			n[1] += v
		case "group":
			n[2] += v
		case "channel":
			n[3] += v
		}
	}
	return
}
func (n totals) rest(start int) int {
	sum := 0
	for _, v := range n[start:] {
		sum += v
	}
	return sum
}
func countWidth(n int) int {
	if n == 0 {
		return 0
	}
	return 3 + len(strconv.Itoa(n))
}

func (n totals) fit(w int) int {
	used, best := 2, 1
	for i, label := range tabs() {
		if i > 0 && used+width(i18n.T("ui.more"))+countWidth(n.rest(i))+1 <= w {
			best = i
		}
		used += width(label) + countWidth(n[i]) + 2
	}
	if used-1 <= w {
		return len(tabs())
	}
	return best
}
func (s *screen) tabLabel(x, y, w int, label string, n int, fg, bg string, t theme, bold bool) int {
	start := x
	put := func(v, color string) {
		v = cut(v, w-(x-start))
		s.put(x, y, v, color, bg, bold)
		x += width(v)
	}
	put(label, fg)
	if n > 0 {
		put(" (", t.dim)
		put(strconv.Itoa(n), t.green)
		put(")", t.dim)
	}
	return x - start
}

func (m *Model) listChat() wacli.Chat {
	if m.focus == list && m.listChoice != "" {
		if i := m.paneIndex(m.listChoice); i >= 0 {
			return m.panes[i].chat
		}
	}
	return m.chat
}
func (m *Model) chatIndex() int {
	id := m.listChat().JID
	return slices.IndexFunc(m.filtered, func(c wacli.Chat) bool { return c.JID == id })
}
func (m *Model) filter(reset bool) {
	m.filtered = m.filtered[:0]
	for _, c := range m.chats {
		if m.tab == unreadTab && !unread(c) || c.Archived != (m.tab == 4) || m.tab > 0 && m.tab < 4 && c.Kind != [...]string{"", "dm", "group", "channel"}[m.tab] {
			continue
		}
		if m.query != "" && !strings.Contains(fold(c.Name+" "+c.JID), fold(m.query)) {
			continue
		}
		m.filtered = append(m.filtered, c)
	}
	if reset {
		m.first = 0
		m.setFocus(list)
	}
	if reset || m.chatIndex() < 0 && (m.chat.JID == "" || len(m.panes) == 1 && !(m.tab == unreadTab && m.opened)) {
		c := wacli.Chat{}
		if len(m.filtered) > 0 {
			c = m.filtered[0]
		}
		m.preview(c)
	}
	m.first = clamp(m.first, len(m.filtered)-m.capacity())
}
func (m *Model) capacity() int {
	return max(1, (m.h-m.l.listY-1)/max(1, m.l.step))
}
func (m *Model) keepChatVisible() {
	i := m.chatIndex()
	m.first = max(0, min(i, max(m.first, i-m.capacity()+1)))
}
func (m *Model) moveChat(n int) {
	if len(m.filtered) == 0 {
		return
	}
	m.preview(m.filtered[clamp(m.chatIndex()+n, len(m.filtered)-1)])
	m.keepChatVisible()
}
func (s *screen) underline(x, y, w int) {
	if y < 0 || y >= s.h {
		return
	}
	for i, part := range s.rows[y] {
		left, right := max(0, x-part.x), min(part.w, x+w-part.x)
		if left < right {
			s.rows[y][i].s = ansi.Cut(part.s, 0, left) + "\x1b[4m" + ansi.Cut(part.s, left, right) + "\x1b[24m" + ansi.Cut(part.s, right, part.w)
		}
	}
}
func (m *Model) sidebar() {
	s, t, l := m.canvas, m.t, m.l
	w, h := l.side.w, l.side.h
	now := m.now
	s.fill(l.side, t.side)
	x, y := 2, 0
	buttonY := 1
	if l.step == 3 {
		buttonY = 0
	}
	m.button(0, buttonY, "≡", t.muted, t.side, "toggleList")
	s.mark(rect{0, 0, 2, 2}, "toggleList", "", 0)
	if l.step == 3 {
		y = 1
	}
	counts := tabCounts(m.chats)
	end, inline := counts.tabLayout(w)
	tabProgress := m.progress("tabs", "")
	var from, to rect
	tabColor := func(i, x, y int, label, action string) string {
		matches := func(tab int) bool {
			return tab == i || action == "moreTabs" && tab >= i && tab != unreadTab
		}
		r := rect{x, y, width(label), 1}
		active := 0.
		if matches(m.previousTab) {
			from = r
			active += 1 - tabProgress
		}
		if matches(m.tab) {
			to = r
			active += tabProgress
		}
		if m.hover.action == action && m.hover.index == i {
			return t.amber
		}
		return blend(t.dim, t.amber, active)
	}
	unreadLabel := i18n.T("ui.unreadTab")
	drawUnread := func(x, y int) int {
		col := tabColor(unreadTab, x, y, unreadLabel, "tab")
		n := s.tabLabel(x, y, w-x-1, unreadLabel, counts[0], col, t.side, t, m.tab == unreadTab)
		s.mark(rect{x, y, n, 1}, "tab", "", unreadTab)
		return n
	}
	s.put(2, y+1, cut(i18n.T("ui.chats"), w-width(unreadLabel)-countWidth(counts[0])-5), t.text, t.side, true)
	if !inline {
		drawUnread(max(2, w-2-width(unreadLabel)-countWidth(counts[0])), y+1)
	}
	for i, label := range tabs() {
		action, n := "tab", counts[i]
		selected := m.tab == i
		if i == end {
			label, action, n, selected = i18n.T("ui.more"), "moreTabs", counts.rest(i), m.tab >= i && m.tab != unreadTab
		}
		col := tabColor(i, x, y, label, action)
		start := x
		colors := t
		colors.green = m.pulse(action, strconv.Itoa(i))
		x += s.tabLabel(x, y, w-x-1, label, n, col, t.side, colors, selected)
		s.mark(rect{start, y, x - start, 1}, action, "", i)
		if i == end {
			break
		}
		x += 2
		if i == 0 && inline {
			x += drawUnread(x, y) + 2
		}
	}
	if tabProgress < 1 && from.w > 0 && to.w > 0 && from != to {
		s.underline(interpolate(from.x, to.x, tabProgress), interpolate(from.y, to.y, tabProgress), interpolate(from.w, to.w, tabProgress))
	}
	y = l.listY - 2
	s.fill(rect{1, y, max(0, w-2), 1}, t.field)
	s.mark(rect{1, y, w - 2, 1}, "filter", "", 0)
	label, fg := i18n.T("ui.search"), t.dim
	if m.query != "" || m.searchFocus {
		label, fg = m.query, t.text
		if m.searchFocus {
			label += "▏"
		}
	}
	s.put(2, y, cut(label, w-11), fg, t.field, false)
	if w >= 14 {
		m.button(w-8, y, "Ctrl+K", t.muted, t.field, "quick")
	}
	barProgress := m.progress("bar", "")
	barY := -2
	if barProgress < 1 {
		if i := m.chatIndex(); i >= m.first && i < m.listEnd() {
			barY = l.listY + interpolate(m.previousRow*l.step, (i-m.first)*l.step, barProgress)
		}
	}
	for i, end := m.first, m.listEnd(); i < end; i++ {
		c := m.filtered[i]
		y = l.listY + (i-m.first)*l.step

		bg := t.side
		active := c.JID == m.listChat().JID
		if active {
			bg = blend(t.side, t.field, barProgress)
			if barProgress == 1 {
				barY = y
			}
		} else if i-m.first == m.previousRow {
			bg = blend(t.field, t.side, barProgress)
		}
		if m.hover.id == c.JID {
			bg = t.field
		}
		bg = blend(bg, t.green, .14*(1-m.progress("row", c.JID)))
		s.fill(rect{0, y, w, 2}, bg)
		s.mark(rect{0, y, w, 2}, "chat", c.JID, i)
		for j := max(y, barY); j < min(y+l.step, barY+2); j++ {
			fill := bg
			if j == y+2 {
				fill = t.side
			}
			s.put(0, j, "▎", t.amber, fill, true)
		}
		stamp := ""
		if !c.LastTS.IsZero() {
			stamp = day(c.LastTS, now, true)
		}
		color := t.dim
		if unread(c) {
			color = t.green
		}
		x = w - width(stamp) - 2
		if x >= 2 {
			s.put(x, y, stamp, color, bg, false)
		}
		signs := ""
		if c.Pinned {
			signs += " 📌"
		}
		if c.Muted {
			signs += " 🔕"
		}
		left := 2
		if m.s.Avatars && w >= 12 {
			m.avatar(rect{left, y, 4, 2}, l.side, c.JID, c.Name, false)
			left += avatarGap
		}
		s.put(left, y, cut(display(c.Name, c.JID), x-left-1-width(signs))+cut(signs, x-left-1), t.text, bg, unread(c))
		x = w - 2
		if unread(c) {
			count := fmt.Sprintf(" %d ", c.UnreadCount)
			if c.UnreadCount == 0 {
				count = " • "
			}
			x -= width(count)
			s.put(x, y+1, count, t.base, m.pulse("badge", c.JID), true)
			x--
		}
		preview := single(c.LastPreview)
		col := t.muted
		if draft := m.previewDraft(c.JID); draft != "" {
			label := cut(i18n.T("ui.draft"), x-left)
			s.put(left, y+1, label, t.amber, bg, true)
			left += width(label)
			preview = draft
		} else if v := m.presence[c.JID].typing; v != "" {
			preview, col = m.typingLabel(v, x-left), t.green
		} else if c.LastFromMe {
			tick, fg := m.tickStyle(c.LastTick, "preview", c.JID, bg)
			s.put(left, y+1, tick, fg, bg, false)
			if tick != "" {
				left += width(tick) + 1
			}
		} else if c.LastSender != "" {
			preview = single(c.LastSender) + ": " + preview
		}
		s.put(left, y+1, cut(preview, x-left), col, bg, false)
	}
	y = h - 1
	if h >= 30 {
		y--
	}
	if (l.chat.w == 0 || m.listOverlay) && m.notice() != "" {
		s.put(1, y, cut(m.notice(), w-2), m.noticeColor(t.side), t.side, false)
	} else if hint := m.updateHint(); hint != "" {
		m.button(2, y, cut(hint, w-4), t.amber, t.side, "settings")
		if x := width(hint) + 5; x+width(i18n.T("ui.helpButton")) < w {
			m.button(x, y, i18n.T("ui.helpButton"), t.muted, t.side, "help")
		}
	} else {
		m.button(2, y, cut(i18n.T("ui.settingsButton"), w-2), t.muted, t.side, "settings")
		m.button(15, y, cut(i18n.T("ui.helpButton"), w-15), t.muted, t.side, "help")
	}
}
func (m *Model) moreTabs(x, y int) {
	p := panel{kind: "menu", title: i18n.T("ui.more"), x: x, y: y + 1}
	counts := tabCounts(m.chats)
	start, _ := counts.tabLayout(m.l.side.w)
	labels := tabs()
	for i := start; i < len(labels); i++ {
		p.items = append(p.items, item{label: labels[i], count: counts[i], chosen: i == m.tab, run: func(m *Model) {
			m.tab = i
			m.query = ""
			m.filter(true)
		}})
	}
	m.show(p)
}

const unreadTab = 5

var tabOrder = []int{0, unreadTab, 1, 2, 3, 4}

func (m *Model) nextUnread(dir int) {
	start := slices.IndexFunc(m.chats, func(c wacli.Chat) bool { return c.JID == m.chat.JID })
	for i := 1; i <= len(m.chats); i++ {
		c := m.chats[(start+dir*i+2*len(m.chats))%len(m.chats)]
		if c.JID != m.chat.JID && unread(c) && c.Archived == (m.tab == 4) {
			if m.tab != unreadTab && !c.Archived {
				m.tab = 0
			}
			m.query = ""
			m.choose(c, true)
			m.filter(false)
			m.keepChatVisible()
			return
		}
	}
}

func (n totals) tabLayout(w int) (int, bool) {
	end := n.fit(w)
	extra := width(i18n.T("ui.unreadTab")) + countWidth(n[0]) + 2
	need := width(i18n.T("ui.all")) + countWidth(n[0]) + width(i18n.T("ui.more")) + countWidth(n.rest(1)) + 5
	if compact := n.fit(w - extra); w-extra >= need && (end < len(n) || compact == end) {
		return compact, true
	}
	return end, false
}
