package tui

import (
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) key(k tea.KeyMsg) {
	key := k.String()
	if m.popup.kind == "" || m.popup.kind == "info" || m.popup.kind == "search" {
		switch key {
		case "ctrl+b":
			m.toggleList()
			return
		case "ctrl+w":
			m.closePane()
			return
		case "alt+left", "alt+right":
			dir := 1
			if key == "alt+left" {
				dir = -1
			}
			m.focusPane((m.activePane + dir + len(m.panes)) % len(m.panes))
			return
		case "alt+1", "alt+2", "alt+3":
			m.focusPane(int(key[4] - '1'))
			return
		}
	}
	if m.popup.kind == "info" && key != "f1" && key != "f2" && key != "ctrl+k" {
		m.profileKey(key)
		return
	}
	if m.popup.kind == "color" || (m.popup.input() && k.Type == tea.KeyRunes && !k.Alt) {
		m.panelKey(k)
		return
	}
	if m.popup.kind == "welcome" {
		if key == "esc" || key == "enter" {
			m.popup = panel{}
			m.save()
			return
		}
		if key == "left" || key == "right" {
			dir := 1
			if key == "left" {
				dir = -1
			}
			m.cycleLanguage(dir)
			m.welcome()
			return
		}
		m.panelKey(k)
		return
	}
	if m.recording() {
		switch key {
		case "enter":
			m.finishRecord()
		case "esc", "ctrl+r":
			m.cancelRecord()
		}
		return
	}
	switch key {
	case "ctrl+k", "ctrl+o", "ctrl+r", "ctrl+v", "alt+v", "ctrl+f":
		m.photo = ""
	}
	switch key {
	case "ctrl+e":
		m.photo = ""
		m.emojiPanel(false)
		return
	case "ctrl+k":
		m.quick(false)
		return
	case "ctrl+f":
		m.search(m.chat.JID, "")
		return
	case "f1":
		m.help()
		return
	case "f2":
		m.settingsPanel(0)
		return
	case "ctrl+r":
		m.popup = panel{}
		m.record()
		return
	case "ctrl+o", "ctrl+v", "alt+v":
		if m.popup.kind != "folder" {
			m.popup = panel{}
			m.pick(key != "ctrl+o")
			return
		}
	}
	if m.popup.kind != "" {
		m.panelKey(k)
		return
	}
	if m.photo != "" {
		switch key {
		case "left":
			m.nextPhoto(-1)
		case "right":
			m.nextPhoto(1)
		case "enter":
			v := m.current()
			if d := m.downloads[m.keyOf(v)]; d != nil && d.failed {
				m.download(v, "photo", -1)
			} else {
				m.photo = ""
			}
		case "esc":
			m.photo = ""
		case "o", "s":
			m.act(key)
		}
		return
	}
	if key == "alt+b" && m.focus != list {
		m.fetchInfo(true)
		return
	}
	if key == "alt+up" || key == "alt+down" {
		if key == "alt+up" {
			m.nextUnread(-1)
		} else {
			m.nextUnread(1)
		}
		return
	}
	if m.completionKey(key) {
		return
	}
	if k.Paste {
		if paths := media.DroppedFiles(string(k.Runes)); len(paths) > 0 && m.chat.JID != "" {
			if m.edit.ID == "" {
				m.addFiles(paths)
			}
			return
		}
	}
	switch key {
	case "esc":
		m.escape()
		return
	case "tab", "shift+tab":
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		next := focus((int(m.focus) + dir + 3) % 3)
		if next == list && m.s.HideChatList {
			next = focus((int(next) + dir + 3) % 3)
		}
		m.setFocus(next)
		return
	}
	if m.focus == list {
		m.listKey(k)
		return
	}
	if key == "pgup" || key == "pgdown" {
		dir := -1
		if key == "pgdown" {
			dir = 1
		}
		m.scroll(dir * max(1, m.l.view.h-2))
		if m.focus == selection {
			m.selectVisible(dir > 0)
		}
		return
	}
	if m.focus == box {
		m.editKey(k)
		return
	}
	switch key {
	case "up":
		m.stepMessage(-1)
	case "down":
		m.stepMessage(1)
	case "g", "home", "G", "end":
		if len(m.blocks) == 0 {
			return
		}
		if key == "g" || key == "home" {
			m.selectID(m.blocks[0].id, 1)
			m.older()
		} else {
			m.selectID(m.blocks[len(m.blocks)-1].id, -1)
			if m.enabled("scroll") {
				m.reveal = 0
				m.jumpLatest()
			}
		}
	case " ", "space", "h", "left", "right":
		if m.active.chat == m.chat.JID && m.active.id != "" {
			m.control(key)
		} else if key == " " && m.current().MediaType == "audio" {
			m.act("enter")
		}
	default:
		m.act(key)
	}
}
func (m *Model) listKey(k tea.KeyMsg) {
	key := k.String()
	if op := chatKeys[key]; op != "" {
		m.listAction(m.listChat(), op)
		return
	}
	switch key {
	case "|":
		m.split(m.listChat())
	case "enter":
		m.choose(m.listChat(), true)
	case "up":
		m.moveChat(-1)
	case "down":
		m.moveChat(1)
	case "pgup":
		m.moveChat(-m.capacity())
	case "pgdown":
		m.moveChat(m.capacity())
	case "home":
		m.moveChat(-len(m.filtered))
	case "end":
		m.moveChat(len(m.filtered))
	case "left", "right":
		d := 1
		if key == "left" {
			d = -1
		}
		m.tab = tabOrder[(slices.Index(tabOrder, m.tab)+d+len(tabOrder))%len(tabOrder)]
		m.filter(true)
	case "backspace", "ctrl+h":
		m.query = pop(m.query)
		m.filter(true)
		m.searchFocus = true
	default:
		if v := typed(k); v != "" {
			if v == "/" && m.query == "" {
				m.setFocus(box)
				m.insert(v)
				return
			}
			m.query += singleInput(v)
			m.filter(true)
			m.searchFocus = true
		}
	}
}
func singleInput(s string) string {
	if s == " " {
		return s
	}
	return single(s)
}
func (m *Model) dismiss() {
	if m.edit.ID != "" {
		m.restoreEdit()
		return
	}
	m.reply = wacli.Message{}
}
func (m *Model) escape() {
	switch m.focus {
	case list:
		if m.query != "" || m.searchFocus {
			m.query = ""
			m.filter(true)
		}
	case selection:
		if m.details {
			m.details = false
		} else {
			m.setFocus(box)
		}
	case box:
		switch {
		case len(m.suggestions()) > 0:
			m.setInput("")
		case len(m.files) > 0:
			m.files = nil
			m.asDoc = false
		case m.edit.ID != "" || m.reply.ID != "":
			m.dismiss()
		default:
			m.setFocus(list)
		}
	}
}
