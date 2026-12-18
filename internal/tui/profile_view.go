package tui

import (
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func (m *Model) drawProfile() {
	s, t, p, r := m.canvas, m.t, m.popup, m.profileArea()
	s.fill(r, t.base)
	s.mark(r, "outside", "", 0)
	s.mark(rect{r.x, r.y + 1, r.w, r.h - 1}, "panel", "", 0)
	button := "×"
	if p.parent != nil {
		button = "‹"
	}
	m.button(r.right()-3, 0, button, t.muted, t.base, "dismiss")
	page := p.page
	shift := m.panelShift()
	clip := page.rect.clip(r)
	if pic := m.profilePictureRect(); pic.h > 0 {
		pic.y += shift
		m.avatar(pic, clip, p.scope, p.title, true)
	}
	for _, row := range page.rows {
		row.y += page.y + shift - p.scroll
		area := row.rect.clip(clip)
		if area.h < 1 || area.w < 1 {
			continue
		}
		active := p.pos == row.index
		if row.action != "" {
			s.mark(area, "profile", row.action, row.index)
		}
		x, y := row.x, row.y
		switch row.kind {
		case "title":
			label := cut(row.label, row.w)
			s.put(x+(row.w-width(label))/2, y, label, t.text, t.base, true)
		case "sub", "presence":
			fg := t.muted
			if row.kind == "presence" {
				fg = t.green
			}
			s.center(area, y, row.label, fg, t.base)
		case "chip":
			fg, bg := t.green, t.field
			label := row.label
			if active {
				fg, bg = t.amber, t.panel
			}
			s.fill(area, bg)
			s.center(area, y, label, fg, bg)
		case "divider":
			s.put(x, y, strings.Repeat("─", row.w), t.field, t.base, false)
		case "field":
			s.put(x+1, y, cut(row.label, row.indent-1), t.muted, t.base, false)
			s.put(x+1+row.indent, y, cut(row.value, row.w-row.indent-2), t.text, t.base, false)
			s.put(row.right()-width(row.trailing)-3, y, row.trailing, t.text, t.base, false)
		case "section":
			s.put(x+1, y, cut(row.label, row.w-width(row.trailing)-3), t.muted, t.base, true)
			s.put(row.right()-width(row.trailing)-1, y, row.trailing, t.dim, t.base, false)
		case "stats":
			s.put(x+1, y, cut(row.label, row.w-2), t.muted, t.base, false)
		case "link":
			m.drawProfileLink(row, area, active)
		case "thumbs":
			s.mark(area, "profile", "media", row.index)
			for _, key := range page.thumbs {
				f := m.frames[key]
				cell := rect{x, y, key.cols, key.rows}
				s.fill(cell.clip(area), t.field)
				if f.Cols > 0 {
					img := rect{x + (key.cols-f.Cols)/2, y + (key.rows-f.Rows)/2, f.Cols, f.Rows}
					for n, line := range strings.Split(f.Text, "\n") {
						if area.contains(img.x, img.y+n) {
							s.put(img.x, img.y+n, line, t.text, t.base, false)
						}
					}
					s.image(img, area, f.Sixel)
				}
				x += key.cols + 1
			}
		}
	}
	if page.bottom() > 0 {
		h := max(1, page.h*page.h/page.height)
		y := page.y + (page.h-h)*p.scroll/page.bottom()
		for j := 0; j < h; j++ {
			s.put(r.right()-1, y+j, "▐", t.dim, t.base, false)
		}
	}
	if m.toastErr && m.toast != "" {
		s.center(r, r.end()-1, m.toast, t.red, t.base)
	} else if m.s.ShowHints {
		s.center(r, r.end()-1, i18n.T("profile.hint"), t.dim, t.base)
	}
}

func (m *Model) drawProfileLink(row profileRow, area rect, active bool) {
	s, t := m.canvas, m.t
	bg, accent := t.base, t.green
	if active {
		bg, accent = t.field, t.amber
		s.fill(area, bg)
		s.put(area.x, area.y, "▎", accent, bg, true)
	}
	x, y, end := row.x+1, row.y, row.right()-2
	if row.jid != "" && m.s.Avatars {
		m.avatar(rect{x, y, 4, 2}, area, row.jid, row.label, false)
		x += avatarGap
	}
	if area.contains(x, y) {
		s.put(end, y, "›", accent, bg, false)
		end -= 1 + width(row.trailing)
		s.put(end, y, row.trailing, accent, bg, false)
		if row.online {
			s.put(x, y, "●", t.green, bg, false)
			x += 2
		}
		s.put(x, y, cut(row.label, end-x-1), t.text, bg, active)
	}
	if row.value != "" && area.contains(x, y+1) {
		s.put(x, y+1, cut(row.value, row.right()-x-2), t.muted, bg, false)
	}
}
