package tui

import (
	"slices"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const page = 60

type block struct {
	id       string
	top, end int
	day      bool
	b        *bubble
}
type history struct {
	openUnread, dividerCount       int
	unreadID                       string
	messages                       []wacli.Message
	justSent                       []*outgoing
	blocks                         []block
	cache                          map[string]*bubble
	selected, flash, jump          string
	offset, total, limit, newCount int
	scrollOrigin                   int
	exhausted, loaded              bool
	follow                         bool
	reveal                         int
}

func (m *Model) resetHistory() {
	m.history = history{limit: page, follow: true, cache: make(map[string]*bubble)}
}
func (m *Model) index(id string) int {
	return slices.IndexFunc(m.blocks, func(b block) bool { return b.id == id })
}
func (m *Model) current() wacli.Message {
	if i := m.index(m.selected); i >= 0 {
		return m.messages[i]
	}
	return wacli.Message{}
}
func (m *Model) bottom() int { return max(0, m.total-m.l.view.h) }
func (m *Model) firstVisible() int {
	i, _ := slices.BinarySearchFunc(m.blocks, m.offset+1, func(b block, y int) int { return b.end - y })
	return i
}
func (m *Model) visible(b block) bool { return b.end > m.offset && b.top < m.offset+m.l.view.h }
func (m *Model) maxWidth() int {
	w := m.paneWidth()
	return max(1, min(76, w*72/100-2))
}

func (m *Model) locateUnread() bool {
	if m.openUnread <= 0 || !m.loaded {
		return false
	}
	remaining, first := m.openUnread, -1
	for i := len(m.stored) - 1; i >= 0 && remaining > 0; i-- {
		if !m.stored[i].FromMe {
			first = i
			remaining--
		}
	}
	if remaining > 0 && !m.exhausted {
		if !m.messagesFlight.busy {
			m.limit = max(m.limit*2, len(m.stored)+remaining)
			m.loadMessages()
		}
		return false
	}
	m.dividerCount, m.openUnread = m.openUnread, 0
	if first < 0 {
		return false
	}
	m.unreadID = m.stored[first].ID
	return !m.stored[len(m.stored)-1].FromMe
}

func (m *Model) reflow() {
	var anchor string
	delta := 0
	if i := m.firstVisible(); i < len(m.blocks) {
		anchor = m.blocks[i].id
		delta = m.offset - m.blocks[i].top
	}

	showDivider := m.locateUnread()
	m.blocks = m.blocks[:0]
	line := 0
	if m.exhausted && len(m.messages) > 0 {
		line++
	}
	var prev wacli.Message
	for i, msg := range m.messages {
		date := i == 0 || !sameDay(prev.Timestamp, msg.Timestamp)
		if date {
			line++
		}
		if msg.ID == m.unreadID && m.unreadID != "" {
			line++
		}
		group := date || prev.FromMe != msg.FromMe || prev.SenderJID != msg.SenderJID ||
			(msg.SenderJID == "" && prev.SenderName != msg.SenderName) || msg.Timestamp.Sub(prev.Timestamp) > 5*time.Minute
		b := m.bubbleFor(msg, group)
		if msg.ID == anchor {
			m.offset = line + min(delta, b.height()-1)
		}
		end := line + b.height()
		m.blocks = append(m.blocks, block{msg.ID, line, end, date, b})
		prev, line = msg, end
	}
	m.total = line
	if m.jump != "" && m.index(m.jump) >= 0 {
		m.flash = m.jump
		m.selectID(m.jump, 1)
		m.jump = ""
		id := m.flash
		p := m.pane
		m.after(1200*time.Millisecond, func(m *Model) {
			if p.flash == id {
				p.flash = ""
			}
		})
	}
	m.updateDetail()
	m.l = m.measure()
	if showDivider && m.reveal == 0 {
		if i := m.index(m.unreadID); i >= 0 {
			m.offset = m.blocks[i].top - 1
			m.follow = false
		}
	}
	if m.follow {
		m.offset = interpolate(m.scrollOrigin, m.bottom(), m.progress("scroll", ""))
	}
	m.offset = clamp(m.offset, m.bottom())
	if m.reveal != 0 {
		if i := m.index(m.selected); i >= 0 {
			b := m.blocks[i]
			h := m.l.view.h
			if b.end-b.top > h {
				if m.reveal < 0 {
					m.offset = b.end - h
				} else {
					m.offset = b.top
				}
			} else if b.top < m.offset {
				m.offset = b.top
			} else if b.end > m.offset+h {
				m.offset = b.end - h
			}
			m.follow = m.offset == m.bottom()
		}
		m.reveal = 0
	}
	if m.offset == m.bottom() {
		m.follow = true
		m.newCount = 0
	}
}
func (m *Model) jumpLatest() {
	if m.offset < m.bottom() {
		m.scrollOrigin = m.offset
		m.startEffect("scroll", "", 160)
	}
	m.follow, m.newCount = true, 0
	delete(m.effects, effect{"latest", ""})
}
func (m *Model) scroll(n int) {
	delete(m.effects, effect{"scroll", ""})
	m.offset = clamp(m.offset+n, m.bottom())
	m.follow = m.offset == m.bottom()
	if n < 0 && m.offset == 0 {
		m.older()
	}
}
func (m *Model) older() {
	if !m.loaded || m.exhausted || m.messagesFlight.busy {
		return
	}
	m.limit += page
	m.loadMessages()
}
func (m *Model) selectID(id string, direction int) {
	if id == "" {
		return
	}
	if m.focus == box {
		m.endTyping()
	}
	if m.progress("scroll", "") < 1 {
		delete(m.effects, effect{"scroll", ""})
		m.follow = false
	}
	m.focus, m.selected, m.reveal = selection, id, direction
	if m.isActive() {
		m.searchFocus = false
		m.beforePreview = nil
		m.listChoice = ""
		m.listOverlay = false
	}
}
func (m *Model) selectVisible(last bool) {
	for i := m.firstVisible(); i < len(m.blocks) && m.visible(m.blocks[i]); i++ {
		m.selectID(m.blocks[i].id, 0)
		if !last {
			return
		}
	}
}
func (m *Model) stepMessage(dir int) {
	i := m.index(m.selected)
	if i < 0 {
		m.selectVisible(true)
		return
	}
	b := m.blocks[i]
	h := m.l.view.h
	if dir < 0 && b.top < m.offset || dir > 0 && b.end > m.offset+h {
		n := 1
		if b.end-b.top <= h {
			n = max(m.offset-b.top, b.end-m.offset-h)
		}
		m.scroll(dir * n)
		return
	}
	i += dir
	switch {
	case i < 0:
		m.scroll(-1)
	case i >= len(m.blocks):
		m.setFocus(box)
	default:
		m.selectID(m.blocks[i].id, dir)
		if i == 0 && dir < 0 {
			m.older()
		}
	}
}
func (m *Model) goTo(id string) {
	if id == "" {
		return
	}
	if m.index(id) < 0 {
		if m.exhausted {
			m.notify(i18n.T("ui.notHere"), true)
			return
		}
		m.limit += 250
		m.loadMessages()
	}
	m.jump = id
}
func (m *Model) setFocus(f focus) {
	if m.isActive() {
		if f == list && m.s.HideChatList {
			f = box
		}
		if f != list {
			m.listChoice = ""
			m.beforePreview = nil
			m.listOverlay = false
		} else if len(m.panes) > 1 && m.fixedSidebar() == 0 {
			m.listOverlay = true
		}
		m.searchFocus = false
	}
	if f != box {
		m.endTyping()
	}
	if f != selection {
		m.selected = ""
	}
	m.focus = f
	if f == selection {
		m.selectVisible(true)
		if m.selected == "" {
			m.focus = box
		}
	}
	if f == list {
		if m.w < 76 {
			m.opened, m.needRead = false, false
		}
		if m.tab == unreadTab && m.chatIndex() < 0 && len(m.filtered) > 0 {
			m.preview(m.filtered[0])
		}
		m.keepChatVisible()
	}
}
