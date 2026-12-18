package tui

import "github.com/cinarxdev/whatsapp-tui/internal/i18n"

func (m *Model) chatView() {
	l, t, s := m.l, m.t, m.canvas
	v := l.view
	if m.chat.JID == "" {
		s.center(v, v.y+v.h/2, i18n.T("ui.selectChat"), t.muted, t.base)
		return
	}

	y := v.y / 2
	s.mark(rect{v.x, y, v.w, 1}, "info", "", 0)
	right := v.right() - 2
	x := v.x + 2
	buttonsY := y
	if len(m.panes) > 1 && v.w < 56 {
		buttonsY = 0
	}
	if len(m.panes) > 1 {
		m.button(right-1, buttonsY, " × ", t.muted, t.base, "closePane")
		right -= 3
	}
	if v.w >= 20 {
		info, search := i18n.T("ui.info"), i18n.T("ui.search")
		right -= width(info)
		m.button(right, buttonsY, info, t.muted, t.base, "info")
		right -= width(search) + 2
		m.button(right, buttonsY, search, t.muted, t.base, "search")
		right -= 2
	}
	if buttonsY != y {
		right = v.right() - 2
	}
	if m.headerAvatar() {
		a := rect{x, y - 1, 4, 2}
		m.avatar(a, l.chat, m.chat.JID, m.chat.Name, false)
		s.mark(a, "info", "", 0)
		x += avatarGap
	}
	st := m.presence[m.chat.JID]
	status := st.online
	if c := len(m.info[m.chat.JID].Members); c > 0 {
		status = plural("ui.people", c)
	}
	nameSpace := right - x
	if len(m.panes) > 1 && st.typing == "" && status != "" {
		nameSpace = max(8, nameSpace-width(status)-2)
	}
	if st.typing != "" {
		nameSpace = min(nameSpace, max(6, nameSpace-13))
	}
	name := cut(display(m.chat.Name, m.chat.JID), nameSpace)
	fg := t.text
	if !m.isActive() {
		fg = t.muted
	}
	s.put(x, y, name, fg, t.base, m.isActive())
	s.mark(rect{x, y, width(name), 1}, "info", "", 0)
	x += width(name) + 2
	if st.typing != "" {
		typing := m.typingLabel(st.typing, right-x)
		if status != "" && m.chat.Kind == "group" && width(status)+2+width(typing) <= right-x {
			typing = status + ", " + typing
		}
		status = typing
	}
	s.put(x, y, cut(status, right-x), t.muted, t.base, false)
	s.dim(t, rect{v.x, 0, v.w, v.y}, 1-m.progress("header", ""))
	if !m.loaded {
		s.center(v, v.y+v.h/2, i18n.T("ui.loadingMessages"), t.muted, t.base)
	}
	if m.loaded && len(m.messages) == 0 {
		s.center(v, v.y+v.h/2, i18n.T("ui.emptyChat"), t.dim, t.base)
	}
	if m.exhausted && m.offset == 0 && len(m.messages) > 0 {
		label := cut(i18n.T("ui.getOlder"), v.w)
		m.button(v.x+(v.w-width(label))/2, v.y, label, t.muted, t.base, "history")
	}
	moving := m.progress("open", "") < 1 || m.progress("scroll", "") < 1
	for i := m.firstVisible(); i < len(m.blocks) && m.blocks[i].top <= m.offset+v.h+1; i++ {
		id := m.messages[i].ID
		s.holdPictures = moving || m.progress("incoming", id) < 1 || m.progress("send", id) < 1
		m.drawBlock(i)
	}
	s.holdPictures = false
	s.dim(t, v, 1-m.progress("open", ""))
	if m.newCount > 0 {
		label := cut(" ↓ "+plural("ui.new", m.newCount)+" ", v.w)
		dx := int((1 - m.progress("latest", "")) * float64(min(6, (v.w-width(label))/2)))
		m.button(v.x+(v.w-width(label))/2+dx, v.end()-1, label, t.green, t.field, "latest")
	}

}
