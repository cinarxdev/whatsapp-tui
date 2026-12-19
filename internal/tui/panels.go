package tui

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

var trueColor = regexp.MustCompile("(?:38|48);2;[0-9]+;[0-9]+;[0-9]+")

func (s *screen) dim(t theme, area rect, amount float64) {
	if amount <= 0 {
		return
	}
	base, _ := strconv.ParseUint(t.base[1:], 16, 32)
	faded := map[string]string{}
	fade := func(code string) string {
		if v, ok := faded[code]; ok {
			return v
		}
		c := strings.Split(code, ";")
		for i := 2; i < 5; i++ {
			n, _ := strconv.Atoi(c[i])
			bg := int(base >> ((4 - i) * 8) & 255)
			c[i] = strconv.Itoa(int(float64(n) + float64(bg-n)*amount + 0.5))
		}
		v := strings.Join(c, ";")
		faded[code] = v
		return v
	}
	area = area.clip(s.rect)
	styles := map[string]string{}
	for _, line := range s.rows[area.y:area.end()] {
		for i, p := range line {
			if p.x < area.x || p.x >= area.right() {
				continue
			}
			style, ok := styles[p.style]
			if !ok {
				style = trueColor.ReplaceAllStringFunc(p.style, fade)
				styles[p.style] = style
			}
			line[i].style = style
			if strings.Contains(p.s, "\x1b") {
				line[i].s = trueColor.ReplaceAllStringFunc(p.s, fade)
			}
		}
	}
}
func (m *Model) panelBase(r rect) {
	s, t := m.canvas, m.t
	s.fill(r, t.panel)
	s.mark(r, "panel", "", 0)
	s.put(r.x, r.y, strings.Repeat("▄", r.w), t.panel, t.base, false)
	s.put(r.x, r.end()-1, strings.Repeat("▀", r.w), t.panel, t.base, false)
}
func (m *Model) drawPopup() {
	p, s, t := &m.popup, m.canvas, m.t
	if p.kind == "emoji" {
		m.drawEmoji()
		return
	}
	if p.kind == "info" {
		m.drawProfile()
		return
	}
	options := p.options()
	if p.kind == "react" && m.w >= 32 {
		m.reactionRow(options)
		return
	}
	w := 66
	switch p.kind {
	case "settings":
		w = 80
	case "help":
		w = 70
	case "menu", "delete":
		w = 34
	}
	w = max(1, min(w, m.w-2))
	head := 2
	if p.input() {
		head++
	}
	rows := len(options)
	if p.kind == "quick" {
		rows = min(rows, 14)
	}
	if p.kind == "folder" || p.kind == "color" {
		rows = 0
	} else if rows == 0 {
		rows = 1
	}
	descW := max(1, w-38)
	showDesc := w >= 52
	if p.kind == "settings" && showDesc {
		for _, v := range options {
			if width(v.desc) > descW {
				rows++
			}
		}
	}
	h := max(1, min(m.h-2, head+rows+1))
	x, y := (m.w-w)/2, (m.h-h)/2
	if p.kind == "menu" && p.x >= 0 {
		x = clamp(p.x, m.w-w)
		y = clamp(p.y, m.h-h)
	}
	y = min(y+m.panelShift(), m.h-h)
	r := rect{x, y, w, h}
	m.panelBase(r)
	left, right := x+2, r.right()-2
	cap := max(1, h-head-1)
	p.pos = clamp(p.pos, len(options)-1)
	titleEnd := right - 2
	if len(options) > cap {
		pos := fmt.Sprintf("%d / %d", p.pos+1, len(options))
		titleEnd -= width(pos) + 1
		s.put(titleEnd, y+1, pos, t.muted, t.panel, false)
	}
	title := p.title
	if p.kind == "color" && p.invalid {
		title = i18n.T("ui.invalidColor")
	}
	s.put(left, y+1, cut(single(title), titleEnd-left-1), t.text, t.panel, true)
	m.button(right-1, y+1, "×", t.muted, t.panel, "dismiss")
	if p.input() {
		q := strings.ReplaceAll(clean(p.query), "\n", " ")
		if width(q) > w-7 {
			q = q[byteAt(q, width(q)-max(0, w-8)):]
		}
		s.put(left, y+2, cut("› "+q+"▏", w-4), t.amber, t.panel, false)
	}
	if p.kind == "folder" || p.kind == "color" {
		return
	}
	if len(options) == 0 {
		label := i18n.T("ui.noResults")
		if p.kind == "calls" || p.kind == "stars" || p.kind == "shared" {
			label = i18n.T("ui.loading")
		}
		if p.kind == "search" && p.query == "" {
			label = i18n.T("ui.searchPrompt")
		}
		s.center(r, y+head, label, t.muted, t.panel)
		return
	}
	height := func(v item) int {
		if p.kind == "help" && v.right == "" {
			return len(wrap(v.label, w-4))
		}
		if p.kind == "settings" && showDesc && width(v.desc) > descW {
			return 2
		}
		return 1
	}
	start, used := p.pos, height(options[p.pos])
	for start > 0 && used+height(options[start-1]) <= cap {
		start--
		used += height(options[start])
	}
	sy := y + head
	for i := start; i < len(options) && sy < r.end()-1; i++ {
		v := options[i]
		rh := min(height(v), r.end()-1-sy)
		area := rect{x + 1, sy, w - 2, rh}
		bg, fg := t.panel, t.text
		if i == p.pos {
			bg, fg = t.field, t.amber
			if m.s.Theme == "acik" {
				bg = t.inSel
			}
		}
		s.fill(area, bg)
		if i == p.pos {
			for j := 0; j < rh; j++ {
				s.put(area.x, sy+j, "▎", t.amber, bg, true)
			}
		}
		s.mark(area, "option", "", i)
		end := right
		if v.right != "" {
			color := t.muted
			if p.kind == "settings" && v.right == i18n.T("ui.on") {
				color = t.green
			}
			value := cut(single(v.right), w-6)
			end -= width(value)
			s.put(end, sy, value, color, bg, false)
			end -= 2
		}
		if v.badge != "" {
			end -= width(v.badge)
			s.put(end, sy, v.badge, t.green, bg, true)
			end -= 2
		}
		if v.desc != "" && showDesc {
			end = left + 23
			desc := wrap(single(v.desc), descW)
			for j := 0; j < min(rh, len(desc)); j++ {
				line := desc[j]
				if j == rh-1 && len(desc) > rh {
					line = cut(strings.Join(desc[j:], " "), descW)
				}
				s.put(end+2, sy+j, line, t.muted, bg, false)
			}
		}
		label := single(v.label)
		if v.chosen {
			label = "✓ " + label
		}
		if p.kind == "help" && v.right == "" {
			for j, line := range wrap(label, w-4)[:rh] {
				s.put(left, sy+j, line, t.green, bg, true)
			}
		} else if v.count > 0 {
			s.tabLabel(left, sy, end-left, label, v.count, fg, bg, t, i == p.pos)
		} else {
			s.put(left, sy, cut(label, end-left), fg, bg, i == p.pos)
		}
		sy += rh
	}
}
func (m *Model) reactionRow(options []item) {
	s, t := m.canvas, m.t
	w := 32
	x, y := (m.w-w)/2, m.h/2
	for _, h := range s.hits {
		if h.action == "message" && h.id == m.selected && m.l.chat.contains(h.x, h.y) {
			x = clamp(h.x, m.w-w)
			y = h.y - 3
			if y < 0 {
				y = h.end()
			}
		}
	}
	y = clamp(y+m.panelShift(), m.h-3)
	m.panelBase(rect{x, y, w, 3})
	for i, v := range options {
		bg, fg := t.panel, t.text
		if i == m.popup.pos {
			bg, fg = t.amber, t.base
		}
		if v.chosen {
			bg = t.green
		}
		a := rect{x + i*4, y + 1, 4, 1}
		s.fill(a, bg)
		s.center(a, y+1, v.label, fg, bg)
		s.mark(a, "option", "", i)
	}
}
