package tui

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

type tag struct {
	Start int    `json:"start"`
	Name  string `json:"name"`
	JID   string `json:"jid"`
}

func (t tag) end() int { return t.Start + 1 + len(t.Name) }
func (t tag) user() string {
	user, _, _ := strings.Cut(t.JID, "@")
	user, _, _ = strings.Cut(user, ":")
	return user
}

func (d *draft) replace(start, end int, value string) {
	delta := len(value) - (end - start)
	kept := d.tags[:0]
	for _, t := range d.tags {
		switch {
		case t.end() <= start:
		case t.Start >= end:
			t.Start += delta
		default:
			continue
		}
		kept = append(kept, t)
	}
	d.tags = kept
	d.input = d.input[:start] + value + d.input[end:]
	d.cursor = start + len(value)
	d.completion = 0
	d.dismissed = false
}
func (d *draft) erase(back bool) {
	a, b := d.cursor, d.cursor
	if back {
		a = prev(d.input, a)
	} else {
		b = next(d.input, b)
	}
	for _, t := range d.tags {
		if back && a == t.end() && d.input[a:b] == " " || a < t.end() && b > t.Start {
			a = min(a, t.Start)
			b = max(b, t.end())
			break
		}
	}
	d.replace(a, b, "")
}

func (d draft) taggedText() (string, []string, []string) {
	var wire strings.Builder
	var ids, names []string
	start := 0
	for _, t := range d.tags {
		wire.WriteString(d.input[start:t.Start])
		wire.WriteString("@" + t.user())
		start = t.end()
		if !slices.Contains(ids, t.JID) {
			ids = append(ids, t.JID)
			names = append(names, t.Name)
		}
	}
	wire.WriteString(d.input[start:])
	return strings.TrimSpace(wire.String()), ids, names
}

type suggestion struct{ value, jid string }
type completionList struct {
	start int
	items []suggestion
}

func (c completionList) emoji() bool {
	return len(c.items) > 0 && c.items[0].jid == ""
}

func (c completionList) height() int {
	if c.emoji() {
		return 1
	}
	return min(4, len(c.items))
}

func (m *Model) updateCompletions() {
	m.matches = completionList{}
	if m.focus != box || m.dismissed || m.cursor == 0 {
		return
	}
	for _, t := range m.tags {
		if m.cursor > t.Start && m.cursor <= t.end() {
			return
		}
	}
	before := m.input[:m.cursor]
	start := strings.LastIndexAny(before, ":@")
	if start < 0 {
		return
	}
	left, _ := utf8.DecodeLastRuneInString(before[:start])
	if word(left) {
		return
	}
	query := before[start+1:]
	if query == "" || strings.IndexFunc(query, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsMark(r) }) >= 0 {
		return
	}
	m.matches.start = start
	if before[start] == ':' {
		if utf8.RuneCountInString(query) < 2 {
			return
		}
		for _, e := range emojiMatches(query) {
			m.matches.items = append(m.matches.items, suggestion{value: e.icon})
		}
	} else if m.chat.Kind == "group" && m.edit.ID == "" && len(m.files) == 0 {
		info := m.info[m.chat.JID]
		if len(info.Members) == 0 {
			m.loadInfo(m.chat.JID, m.chat.Kind)
			return
		}
		query = fold(query)
		for _, member := range info.Members {
			name := display(member.Name, member.JID)
			if member.JID != "" && strings.Contains(fold(name), query) {
				m.matches.items = append(m.matches.items, suggestion{name, member.JID})
			}
		}
	}
	m.completion = clamp(m.completion, len(m.matches.items)-1)
}

func (m *Model) pickCompletion(i int) {
	if i < 0 || i >= len(m.matches.items) {
		return
	}
	opt := m.matches.items[i]
	start := m.matches.start
	if opt.jid != "" {
		m.replace(start, m.cursor, "@"+opt.value+" ")
		at := slices.IndexFunc(m.tags, func(t tag) bool { return t.Start > start })
		if at < 0 {
			at = len(m.tags)
		}
		m.tags = slices.Insert(m.tags, at, tag{start, opt.value, opt.jid})
	} else {
		m.replace(start, m.cursor, opt.value)
		m.rememberEmoji(opt.value)
	}
	m.matches = completionList{}
	m.startedTyping()
}

func (m *Model) completionKey(key string) bool {
	n := len(m.matches.items)
	if n == 0 || m.focus != box {
		return false
	}
	if m.matches.emoji() {
		switch key {
		case "left":
			key = "up"
		case "right":
			key = "down"
		}
	}
	switch key {
	case "tab", "enter":
		m.pickCompletion(m.completion)
	case "esc":
		m.dismissed = true
		m.completion = 0
		m.matches = completionList{}
	case "up":
		m.completion = (m.completion + n - 1) % n
	case "down":
		m.completion = (m.completion + 1) % n
	default:
		return false
	}
	return true
}

func (m *Model) drawCompletions(y int) {
	r, t, s := m.l.strip, m.t, m.canvas
	opts := m.matches.items
	if y >= r.end() || len(opts) == 0 {
		return
	}
	if m.matches.emoji() {
		slots := max(1, (r.w-4)/4)
		start := clamp(m.completion-slots+1, len(opts)-slots)
		for i := start; i < min(start+slots, len(opts)); i++ {
			a := rect{r.x + 2 + 4*(i-start), y, 4, 1}
			bg := t.side
			if i == m.completion {
				bg = t.amber
			}
			s.fill(a, bg)
			s.center(a, y, opts[i].value, t.text, bg)
			s.mark(a, "suggestion", "", i)
		}
		return
	}
	slots := min(4, r.end()-y)
	start := max(0, m.completion-slots+1)
	for i := start; i < min(start+slots, len(opts)); i++ {
		v := opts[i]
		number := single(tag{JID: v.jid}.user())
		label := cut("@"+v.value, max(6, r.w-6-width(number))) + "  " + number
		fg := t.muted
		if i == m.completion {
			fg = t.amber
		}
		s.put(r.x+2, y, cut(label, r.w-4), fg, t.side, i == m.completion)
		s.mark(rect{r.x + 1, y, r.w - 2, 1}, "suggestion", "", i)
		y++
	}
}
