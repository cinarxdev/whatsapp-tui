package tui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) mouse(e tea.MouseMsg) bool {
	if m.canvas == nil {
		m.View()
	}
	if m.canvas == nil {
		return false
	}
	h := m.canvas.at(e.X, e.Y)
	i := m.paneAt(e.X, e.Y)
	if e.Action == tea.MouseActionMotion {
		if m.hover == h.target && i == m.hoverPane {
			return false
		}
		m.hover, m.hoverPane = h.target, i
		if h.action == "profile" && i >= 0 {
			m.panes[i].popup.pos = h.index
		} else if h.action == "option" {
			m.popup.pos = h.index
		}
		return true
	}
	if e.Action != tea.MouseActionPress {
		return false
	}
	if tea.MouseEvent(e).IsWheel() {
		d := 1
		if e.Button == tea.MouseButtonWheelUp {
			d = -1
		}
		if i >= 0 && (m.popup.kind == "" || m.popup.kind == "info") {
			m.withPane(m.panes[i], func() { m.wheel(e, d) })
		} else if m.l.side.contains(e.X, e.Y) && (m.popup.kind == "" || m.popup.kind == "info" && m.l.chat.w > 0) {
			m.first = clamp(m.first+d, len(m.filtered)-m.capacity())
		} else {
			m.wheel(e, d)
		}
		return true
	}
	right := e.Button == tea.MouseButtonRight
	if !right && e.Button != tea.MouseButtonLeft {
		return false
	}
	if m.popup.kind == "" || m.popup.kind == "info" {
		if h.action == "toggleList" && !right && (m.popup.kind != "info" || len(m.panes) > 1) {
			m.toggleList()
			return true
		}
		if len(m.panes) > 1 && h.action == "chat" && m.popup.kind == "info" {
			m.popup = panel{}
		}
		if i >= 0 && (i != m.activePane || m.focus == list && m.popup.kind == "") {
			m.focusPane(i)
			if h.action == "" {
				return true
			}
		}
		if h.action == "closePane" && !right {
			m.closePane()
			return true
		}
	}
	if m.popup.kind != "" {
		if m.popup.kind == "info" {
			if h.action == "profile" {
				m.profileAction(h.index)
			} else if h.action != "panel" {
				m.backProfile()
			}
			return true
		}
		if h.action == "option" {
			m.activate(h.index)
		} else if h.action != "panel" {
			if m.popup.kind == "color" {
				back := m.popup.back
				m.settingsPanel(back)
			} else {
				if m.popup.kind == "welcome" {
					m.save()
				}
				m.popup = panel{}
			}
		}
		return true
	}
	if m.recording() {
		if h.action == "submit" {
			m.finishRecord()
		} else if h.action == "cancel" {
			m.cancelRecord()
		}
		return true
	}
	if h.action == "chat" {
		c := m.filtered[h.index]
		if right {
			m.menu(c, e.X, e.Y)
		} else {
			m.choose(c, true)
		}
		return true
	}
	switch h.action {
	case "message", "play", "wave", "media", "document", "details", "quote", "retry", "vote":
		alreadyOpen := m.selected == h.id && m.details
		m.selectID(h.id, 0)
		if right {
			m.menu(wacli.Chat{}, e.X, e.Y)
			return true
		}
		now := time.Now()
		double := h.action == "message" && h.target == m.lastClick.target && m.lastClick.contains(e.X, e.Y) && now.Sub(m.clickTime) < 350*time.Millisecond
		m.clickTime, m.lastClick = now, hit{rect{e.X, e.Y, 1, 1}, h.target}
		if double {
			m.lastClick = hit{}
			m.act("y")
			return true
		}
		switch h.action {
		case "quote":
			m.act("q")
		case "details":
			if alreadyOpen || !m.details {
				m.act("i")
			} else {
				m.reveal = 1
			}
		case "play", "media", "document", "retry", "vote":
			m.act("enter")
		case "wave":
			m.download(m.current(), "play", float64(e.X-h.x)/float64(max(1, h.w-1)))
		}
		return true
	}
	if right {
		return false
	}
	switch h.action {
	case "filter":
		m.setFocus(list)
		m.searchFocus = true
	case "moreTabs":
		m.moreTabs(h.x, h.y)
	case "tab":
		m.tab = h.index
		m.query = ""
		m.filter(true)
	case "box":
		m.setFocus(box)
	case "cursor":
		m.setFocus(box)
		lines := m.inputLines()
		if h.index < len(lines) {
			l := lines[h.index]
			m.cursor = l.start + byteAt(l.text, e.X-h.x)
		}
	case "settings":
		m.settingsPanel(0)
	case "help":
		m.help()
	case "quick":
		m.quick(false)
	case "search":
		m.search(m.chat.JID, "")
	case "sender":
		m.openProfile(h.id, m.messages[h.index].SenderName, "dm")
	case "info", "history":
		m.chatAction(h.action)
	case "latest":
		m.jumpLatest()
		m.setFocus(box)
	case "submit":
		m.submit()
	case "pick":
		m.pick(false)
	case "record":
		m.record()
	case "remove":
		m.removeFile(h.index)
	case "asdoc":
		m.asDoc = !m.asDoc
	case "fileup":
		m.fileStart = max(0, m.fileStart-1)
	case "filedown":
		m.fileStart = clamp(m.fileStart+1, len(m.files)-1)
	case "dismiss":
		m.dismiss()
	case "detailup":
		m.detailOffset = max(0, m.detailOffset-1)
	case "detaildown":
		m.detailOffset = clamp(m.detailOffset+1, len(m.detailLines())-m.l.strip.h+1)
	case "act":
		m.act(h.id)
	case "suggestion":
		m.pickCompletion(h.index)
	case "complete":
		m.complete(h.id)
	case "retryphoto":
		m.download(m.messages[h.index], "photo", -1)
	case "closephoto":
		m.photo = ""
	case "prevphoto":
		m.nextPhoto(-1)
	case "nextphoto":
		m.nextPhoto(1)
	default:
		if m.focus == selection {
			m.setFocus(box)
		}
	}
	return true
}

func (m *Model) wheel(e tea.MouseMsg, d int) {
	switch {
	case m.popup.kind == "info":
		m.scrollProfile(3 * d)
	case m.popup.kind == "emoji":
		m.moveEmoji(d, false)
	case m.popup.kind != "":
		m.popup.pos = clamp(m.popup.pos+d, len(m.popup.options())-1)
	case m.photo != "":
		m.nextPhoto(d)
	case m.l.strip.contains(e.X, e.Y) && m.focus == selection && m.details:
		m.detailOffset = clamp(m.detailOffset+d, len(m.detailLines())-m.l.strip.h+1)
	case m.l.strip.contains(e.X, e.Y) && len(m.files) > 0:
		m.fileStart = clamp(m.fileStart+d, len(m.files)-1)
	default:
		m.scroll(3 * d)
	}
}
