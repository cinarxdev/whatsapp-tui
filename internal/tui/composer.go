package tui

import (
	"fmt"
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func (m *Model) composer() {
	s, l, t := m.canvas, m.l, m.t
	r := l.box
	s.fill(r, t.field)
	y := r.y
	if m.h >= 30 {
		y++
	}
	if m.recording() {
		m.recordView(r, y)
	} else {
		s.mark(r, "box", "", 0)
		m.button(r.x+1, y, "+", t.muted, t.field, "pick")
		lines := m.inputLines()
		at := m.cursorLine(lines)
		first := max(0, at-5)
		x := r.x + 5
		clearing := m.input == "" && m.clearing != "" && m.progress("composer", "") < 1
		if clearing {
			s.put(x, y, cut(m.clearing, r.w-13), blend(t.text, t.field, m.progress("composer", "")), t.field, false)
		} else if m.input == "" {
			s.put(x+1, y, cut(i18n.T("ui.placeholder"), r.w-15), t.dim, t.field, false)
		}
		for i := first; i < min(len(lines), first+6); i++ {
			line, sy := lines[i], y+i-first
			s.put(x, sy, cut(line.text, r.w-13), t.text, t.field, false)
			s.mark(rect{x, sy, r.w - 13, 1}, "cursor", "", i)
			if !clearing && m.isActive() && m.focus == box && i == at && m.popup.kind == "" && m.photo == "" {
				pos := width(m.input[line.start:m.cursor])
				cur := m.input[m.cursor:next(m.input, m.cursor)]
				if cur == "" || cur == "\n" {
					cur = " "
				}
				s.put(x+pos, sy, cur, t.base, t.amber, false)
			}
		}
		if strings.TrimSpace(m.input) != "" || len(m.files) > 0 {
			m.button(r.right()-8, y, i18n.T("ui.send"), t.green, t.field, "submit")
		} else {
			m.button(r.right()-7, y, i18n.T("ui.record"), t.muted, t.field, "record")
		}
	}
	if l.hint < 0 {
		return
	}
	x := l.chat.x + 2
	if m.notice() != "" {
		color := m.noticeColor(t.base)
		notice := m.notice()
		if len(m.panes) == 1 && width(notice) > l.chat.w-3 && width(notice) <= m.w-24 {
			x = min(x, m.w-width(notice))
		}
		s.put(x, l.hint, cut(notice, l.chat.right()-x), color, t.base, false)
		return
	}
	hints := []string{i18n.T("ui.hint.select"), i18n.T("ui.hint.file"), i18n.T("ui.hint.paste"), i18n.T("ui.hint.record")}
	switch {
	case m.recording():
		hints = []string{i18n.T("ui.hint.send"), i18n.T("ui.hint.cancel")}
	case m.focus == selection && m.details:
		hints = []string{i18n.T("ui.hint.navigate"), i18n.T("ui.hint.open")}
		if m.current().Quote != nil {
			hints = append(hints, i18n.T("ui.hint.quote"))
		}
		hints = append(hints, i18n.T("ui.hint.close"))
	case m.focus == selection:
		hints = []string{i18n.T("ui.hint.open"), i18n.T("ui.hint.reply"), i18n.T("ui.hint.react"), i18n.T("ui.hint.info"), i18n.T("ui.hint.back")}
	case m.focus == list:
		hints = []string{i18n.T("ui.hint.preview"), i18n.T("ui.hint.open"), i18n.T("ui.hint.quick"), i18n.T("ui.hint.profile")}
	case len(m.files) > 0:
		hints = []string{i18n.T("ui.hint.send"), i18n.T("ui.hint.asDoc"), i18n.T("ui.hint.remove")}
	case m.input != "":
		hints = []string{i18n.T("ui.hint.send"), i18n.T("ui.hint.break"), i18n.T("ui.hint.file")}
	}
	if hint := m.updateHint(); hint != "" && m.s.ShowHints {
		hints = append([]string{hint}, hints...)
	}
	for _, h := range hints {
		if x+width(h) >= l.chat.right() {
			break
		}
		fg := t.dim
		key, _, _ := strings.Cut(h, " ")
		if m.focus == selection && !m.recording() {
			if key == "Enter" {
				key = "enter"
			}
			if key == "Esc" {
				key = "esc"
			}
			if key != "↑↓" {
				s.mark(rect{x, l.hint, width(h), 1}, "act", key, 0)
				if m.hover.action == "act" && m.hover.id == key {
					fg = t.amber
				}
			}
		}
		s.put(x, l.hint, h, fg, t.base, false)
		x += width(h) + 3
	}
}
func (m *Model) recordView(r rect, y int) {
	s, t := m.canvas, m.t
	if m.rec == nil {
		s.center(r, y, m.spinner()+" "+i18n.T("ui.microphone"), t.muted, t.field)
		return
	}
	s.put(r.x+1, y, "● "+duration(m.rec.Elapsed()), t.red, t.field, true)
	s.put(r.x+10, y, wave(m.rec.Levels(max(1, min(34, r.w-28)))), t.green, t.field, false)
	m.button(r.right()-16, y, i18n.T("ui.stop"), t.muted, t.field, "cancel")
	m.button(r.right()-9, y, i18n.T("ui.send"), t.green, t.field, "submit")
}
func (m *Model) fileStrip(y int, r rect) {
	s, t := m.canvas, m.t
	n := len(m.files)
	label := "○ " + i18n.T("ui.asDocument")
	if m.asDoc {
		label = "● " + i18n.T("ui.asDocument")
	}
	m.button(r.x+2, y, label, t.amber, t.side, "asdoc")
	slots := max(1, (r.end()-y-1)/2)
	start := clamp(m.fileStart, n-slots)
	if n > slots {
		m.button(r.right()-14, y, "↑", t.muted, t.side, "fileup")
		s.put(r.right()-12, y, fmt.Sprintf("%d/%d", start+1, n), t.muted, t.side, false)
		m.button(r.right()-3, y, "↓", t.muted, t.side, "filedown")
	}
	for i := start; i < min(n, start+slots); i++ {
		f := m.files[i]
		sy := y + 1 + 2*(i-start)
		if sy >= r.end() {
			break
		}
		x := r.x + 2
		if f.Kind == "image" {
			k := frameKey{f.Path, 8, 2, t.side}
			if fr := m.frames[k]; fr.Cols > 0 {
				for j, line := range strings.Split(fr.Text, "\n") {
					if sy+j < r.end() {
						s.put(x, sy+j, line, t.text, t.side, false)
					}
				}
				s.image(rect{x, sy, fr.Cols, fr.Rows}, r, fr.Sixel)
			}
			x += 9
		}
		s.put(x, sy, cut(single(f.Name), r.right()-x-5), t.text, t.side, true)
		if sy+1 < r.end() {
			s.put(x, sy+1, cut(fileDescription(f), r.right()-x-5), t.muted, t.side, false)
		}
		s.put(r.right()-4, sy, " × ", t.amber, t.side, true)
		s.mark(rect{r.right() - 4, sy, 3, 1}, "remove", "", i)
	}
}
