package tui

import (
	"context"
	"strings"
	"time"
	"unicode"

	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const avatarGap = 5

type pictureID struct {
	jid  string
	full bool
}

type portrait struct {
	path       string
	cols, rows int
	frame      media.Frame
	busy       bool
	fails      int
	retry      time.Time
}

const maxPictureTries = 4

type avatars struct {
	pictures map[pictureID]*portrait
	fetching int
}

func (m *Model) requestPicture(id pictureID, cols, rows int) {
	if id.jid == "" || m.fetching >= 2 || cols < 1 || rows < 1 {
		return
	}
	p, known := m.pictures[id]
	again := known && p.fails > 0 && p.fails < maxPictureTries && time.Now().After(p.retry)
	if known && !again && (p.busy || p.path == "" || p.cols == cols && p.rows == rows) {
		return
	}
	if !known {
		p = &portrait{}
		m.pictures[id] = p
	}
	fetch := !known || again
	p.busy = true
	m.fetching++
	b, path, bg := m.b, p.path, m.t.base
	m.run(func(ctx context.Context) change {
		var err error
		if fetch {
			path, err = b.ProfilePicture(ctx, id.jid, id.full)
		}
		var f media.Frame
		if path != "" {
			f, _ = media.RenderImage(path, cols, rows, bg)
		}
		return func(m *Model) {
			m.fetching--
			fails := 0
			if err != nil && path == "" {
				fails = p.fails + 1
				delay := time.Duration(fails*fails) * 10 * time.Second
				m.after(delay, func(*Model) {})
				*p = portrait{cols: cols, rows: rows, fails: fails, retry: time.Now().Add(delay)}
				return
			}
			*p = portrait{path: path, cols: cols, rows: rows, frame: f, fails: fails}
		}
	})
}

func (m *Model) headerAvatar() bool {
	return m.s.Avatars && m.l.view.y == 3 && m.l.chat.w >= 26 && m.chat.JID != ""
}
func (m *Model) groupAvatar(v wacli.Message) bool {
	return m.s.Avatars && m.chat.Kind == "group" && !v.FromMe && m.paneWidth() >= 20
}
func (m *Model) senderRect(i int) rect {
	v, b := m.l.view, m.blocks[i]
	return rect{v.x + 1, v.y + b.top - m.offset + 1 + m.bubbleShift(i), 4, 2}
}
func (m *Model) listEnd() int {
	if m.l.side.w == 0 || m.h < m.l.listY+3 {
		return 0
	}
	return min(len(m.filtered), m.first+m.capacity())
}
func (m *Model) visibleAvatars() {
	if !m.s.Avatars || m.fetching >= 2 {
		return
	}
	small := func(jid string) { m.requestPicture(pictureID{jid, false}, 4, 2) }
	if m.popup.kind == "info" {
		r := m.profilePictureRect()
		if r.end() > 0 {
			m.requestPicture(pictureID{m.popup.scope, true}, r.w, r.h)
		}
		for _, row := range m.popup.page.actions {
			if row.jid != "" && row.end() > m.popup.scroll && row.y < m.popup.scroll+m.popup.page.h {
				small(row.jid)
			}
			if m.fetching >= 2 {
				break
			}
		}
	} else if m.popup.kind != "" {
		return
	} else if m.l.chat.w > 0 && m.photo == "" {
		if m.headerAvatar() {
			small(m.chat.JID)
		}
		for i := m.firstVisible(); i < len(m.blocks) && m.visible(m.blocks[i]) && m.fetching < 2; i++ {
			v := m.messages[i]
			if m.groupAvatar(v) && m.blocks[i].b.group && m.senderRect(i).clip(m.l.view).h > 0 {
				small(v.SenderJID)
			}
		}
	}
	if m.l.side.w < 12 || m.l.chat.w == 0 && m.popup.kind == "info" {
		return
	}
	for i, end := m.first, m.listEnd(); i < end && m.fetching < 2; i++ {
		small(m.filtered[i].JID)
	}
}

func (m *Model) redrawPictures() {
	for _, p := range m.pictures {
		if !p.busy {
			p.cols, p.rows, p.frame = 0, 0, media.Frame{}
		}
	}
	clear(m.frames)
	m.eachPane(func() { clear(m.cache) })
}

func initials(name, jid string) string {
	words := strings.Fields(display(name, jid))
	var s string
	for _, word := range words[:min(2, len(words))] {
		s += word[:next(word, 0)]
	}
	return strings.ToUpperSpecial(unicode.TurkishCase, s)
}

func (m *Model) avatar(r, clip rect, jid, name string, full bool) {
	s, t := m.canvas, m.t
	area := r.clip(clip)
	if area.h == 0 || area.w == 0 {
		return
	}
	if s.holdPictures && media.SixelEnabled() {
		s.fill(area, t.base)
		return
	}
	p := m.pictures[pictureID{jid, full}]
	if p != nil && p.frame.Cols > 0 && p.cols == r.w && p.rows == r.h {
		f := p.frame
		x, y := r.x+(r.w-f.Cols)/2, r.y+(r.h-f.Rows)/2
		for i, line := range strings.Split(f.Text, "\n") {
			if area.contains(x, y+i) {
				s.put(x, y+i, line, t.text, t.base, false)
			}
		}
		s.image(rect{x, y, f.Cols, f.Rows}, area, f.Sixel)
		return
	}
	bg := t.member(jid)
	fg := t.base
	if full && media.SixelEnabled() && m.enabled("panel") {
		bg, fg = t.field, t.muted
	}
	s.fill(area, bg)
	y := r.y + (r.h-1)/2
	if area.contains(r.x, y) {
		s.center(area, y, initials(name, jid), fg, bg)
	}
}
