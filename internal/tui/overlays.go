package tui

import (
	"context"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type item struct {
	label, right, desc, badge, section string
	run                                change
	chosen                             bool
	count                              int
}
type panel struct {
	kind, title, query, scope string
	items, initial            []item
	profileError, react       bool
	invalid                   bool
	profileKind               string
	colorTick                 wacli.Tick
	back                      int
	parent                    *panel
	scroll                    int
	page                      profilePage
	pos, x, y                 int
}

func (m *Model) show(p panel) { m.popup = p }
func (p panel) global() bool  { return p.kind != "" && p.kind != "info" }
func (p panel) input() bool {
	switch p.kind {
	case "quick", "forward", "search", "folder", "color", "emoji", "help":
		return true
	}
	return false
}
func (p panel) options() []item {
	if p.query != "" && p.kind == "help" {
		return p.helpResults()
	}
	if p.query == "" && p.kind == "quick" {
		return p.initial
	}
	if p.query == "" || p.kind != "quick" && p.kind != "forward" {
		return p.items
	}
	var rows []item
	query := fold(p.query)
	split := strings.Contains(fold(i18n.T("ui.split")), query)
	for _, v := range p.items {
		if split && v.right == "|" || strings.Contains(fold(v.label+" "+v.right), query) {
			rows = append(rows, v)
		}
	}
	return rows
}
func (m *Model) menu(c wacli.Chat, x, y int) {
	chat := c.JID != ""
	p := panel{kind: "menu", title: i18n.T("ui.message"), x: x, y: y}
	actions := m.messageActions()
	if chat {
		actions = chatActions(c)
		p.title = i18n.T("ui.chat")
	}
	for _, a := range actions {
		key := a.key
		if key == "enter" {
			key = "Enter"
		}
		if chat {
			key = chatShortcut(a.key)
		}
		p.items = append(p.items, item{label: a.label, right: key, run: func(m *Model) {
			if chat {
				m.listAction(c, a.key)
			} else {
				m.act(a.key)
			}
		}})
	}
	m.show(p)
}
func (m *Model) activate(i int) {
	opts := m.popup.options()
	if i < 0 || i >= len(opts) {
		return
	}
	fn := opts[i].run
	if m.popup.kind == "delete" && i == 0 {
		m.popup = panel{}
		return
	}
	if fn != nil {
		m.popup = panel{}
		fn(m)
	}
}
func (m *Model) panelKey(k tea.KeyMsg) {
	p := &m.popup
	key := k.String()
	if p.kind == "settings" && (key == "left" || key == "right") && p.items[p.pos].label == i18n.T("ui.language") {
		dir := 1
		if key == "left" {
			dir = -1
		}
		m.cycleLanguage(dir)
		m.save()
		m.settingsPanel(p.pos)
		return
	}
	if p.kind == "emoji" {
		switch key {
		case "tab", "shift+tab", "up", "down":
			dir := 1
			if key == "shift+tab" || key == "up" {
				dir = -1
			}
			m.moveEmoji(dir, key == "tab" || key == "shift+tab")
			return
		}
	}
	if p.kind == "react" {
		if len(key) == 1 && key >= "1" && key <= "7" {
			m.activate(int(key[0] - '1'))
			return
		}
		if key == "+" {
			m.reactions(true)
			return
		}
	}
	if key == " " && !p.input() {
		key = "enter"
	}
	switch key {
	case "esc":
		back, color := p.back, p.kind == "color"
		m.popup = panel{}
		if color {
			m.settingsPanel(back)
		}
	case "up", "left", "down", "right", "pgup", "pgdown", "home", "end":
		d := map[string]int{"up": -1, "left": -1, "down": 1, "right": 1, "pgup": -8, "pgdown": 8, "home": -100000, "end": 100000}[key]
		p.pos = clamp(p.pos+d, len(p.options())-1)
	case "enter":
		if p.kind == "folder" {
			m.s.DownloadFolder = strings.Trim(strings.TrimSpace(p.query), "\"")
			m.save()
			m.settingsPanel(-1)
			return
		}
		if p.kind == "color" {
			value := ""
			if raw := strings.TrimSpace(p.query); raw != "" {
				parsed, ok := parseHexColor(raw)
				if !ok {
					p.invalid = true
					return
				}
				value = parsed
			}
			if field := m.tickColorSetting(p.colorTick); field != nil {
				*field = value
			}
			m.save()
			m.settingsPanel(p.back)
			return
		}
		if p.kind == "search" && len(p.items) == 0 {
			m.search(p.scope, p.query)
			return
		}
		m.activate(p.pos)
	default:
		if !p.input() {
			return
		}
		if key == "backspace" || key == "ctrl+h" {
			p.query = pop(p.query)
		} else {
			p.query += strings.ReplaceAll(typed(k), "\n", " ")
		}
		p.invalid = false
		p.pos = 0
		if p.kind == "emoji" {
			m.fillEmoji()
		}
		if p.kind == "search" {
			p.items = nil
		}
	}
}
func chatShortcut(op string) string {
	if op == "split" {
		return "|"
	}
	for key, v := range chatKeys {
		if v == op {
			return "Alt+" + strings.ToUpper(strings.TrimPrefix(key, "alt+"))
		}
	}
	return ""
}
func (m *Model) quick(forward bool) {
	p := panel{kind: "quick", title: i18n.T("ui.quick")}
	v, src := m.current(), m.chat.JID
	if forward {
		p.kind = "forward"
		p.title = i18n.T("ui.forwardTo")
	}
	chats := slices.Clone(m.chats)
	slices.SortStableFunc(chats, func(a, b wacli.Chat) int { return b.LastTS.Compare(a.LastTS) })
	for _, c := range chats {
		kind := i18n.T("ui.contact")
		switch c.Kind {
		case "group":
			kind = i18n.T("ui.group")
		case "channel":
			kind = i18n.T("ui.channel")
		}
		badge := ""
		if c.UnreadCount > 0 {
			badge = strconv.Itoa(c.UnreadCount)
		} else if c.Unread {
			badge = "•"
		}
		p.items = append(p.items, item{label: display(c.Name, c.JID), right: kind, badge: badge, run: func(m *Model) {
			if forward {
				m.enqueue(c.JID, wacli.Message{IsForwarded: true, Text: summary(v)}, func(ctx context.Context, b wacli.Backend) error { return b.ForwardMessage(ctx, src, v.ID, c.JID) })
			} else {
				m.openByID(c.JID)
			}
		}})
	}
	if forward {
		m.show(p)
		return
	}
	add := func(label, key string, fn change) { p.items = append(p.items, item{label: label, right: key, run: fn}) }
	add(i18n.T("ui.searchChat"), "Ctrl+F", func(m *Model) { m.search(m.chat.JID, "") })
	add(i18n.T("ui.chooseFile"), "Ctrl+O", func(m *Model) { m.pick(false) })
	add(i18n.T("ui.paste"), "Alt+V", func(m *Model) { m.pick(true) })
	add(i18n.T("ui.startRecord"), "Ctrl+R", func(m *Model) { m.record() })
	add(i18n.T("ui.chatInfo"), "Alt+B", func(m *Model) { m.fetchInfo(true) })
	add(i18n.T("ui.starred"), i18n.T("ui.command.starred"), func(m *Model) { m.starred() })
	add(i18n.T("ui.settings"), "F2", func(m *Model) { m.settingsPanel(0) })
	add(i18n.T("ui.help"), "F1", func(m *Model) { m.help() })
	p.initial = slices.Clone(p.items[:min(6, len(chats))])
	common := p.items[len(chats):]
	add(i18n.T("ui.nextUnread"), "Alt+↓", func(m *Model) { m.nextUnread(1) })
	add(i18n.T("ui.prevUnread"), "Alt+↑", func(m *Model) { m.nextUnread(-1) })
	add(i18n.T("ui.emoji.open"), "Ctrl+E", func(m *Model) { m.emojiPanel(false) })
	for _, c := range chats {
		add(i18n.T("ui.splitChat", display(c.Name, c.JID)), "|", func(m *Model) { m.split(c) })
	}
	add(i18n.T("ui.toggleList"), "Ctrl+B", func(m *Model) { m.toggleList() })
	add(i18n.T("ui.closePane"), "Ctrl+W", func(m *Model) { m.closePane() })
	for _, a := range chatActions(m.chat) {
		if a.key != "info" && a.key != "split" {
			add(a.label, chatShortcut(a.key), func(m *Model) { m.chatAction(a.key) })
		}
	}
	if m.focus == selection && v.ID != "" {
		labels := map[string]string{"y": i18n.T("ui.replyMessage"), "x": i18n.T("ui.reactMessage"), "f": i18n.T("ui.forwardMessage"), "c": i18n.T("ui.copyMessage"), "e": i18n.T("ui.editMessage"), "d": i18n.T("ui.deleteMessage"), "i": i18n.T("ui.messageInfo")}
		actions := m.messageActions()
		if !awaitingID(v) && v.Tick != wacli.TickFailed {
			actions = append(actions, action{"enter", i18n.T("ui.openMessage")})
		}
		for _, a := range actions {
			label := labels[a.key]
			if label == "" {
				label = a.label
			}
			key := a.key
			if key == "enter" {
				key = "Enter"
			}
			add(label, key, func(m *Model) { m.act(a.key) })
			if key == "y" || key == "x" {
				p.initial = append(p.initial, p.items[len(p.items)-1])
			}
		}
	}
	p.initial = append(p.initial, common[:min(len(common), 14-len(p.initial))]...)
	for _, c := range commands {
		v := i18n.T("ui.command." + c.key)
		if c.tr == "/yildizli" || c.tr == "/yardim" {
			continue
		}
		label := map[string]string{"/dosya": i18n.T("ui.filePath"), "/yeni": i18n.T("ui.newChat"), "/anket": i18n.T("ui.createPoll"), "/konum": i18n.T("ui.sendLocation")}[c.tr]
		if label == "" {
			label = syntax(v)
		}
		add(label, v, func(m *Model) { m.setFocus(box); m.complete(v) })
	}
	add(i18n.T("ui.switchTab", i18n.T("ui.unreadTab")), "", func(m *Model) { m.tab = unreadTab; m.query = ""; m.filter(true) })
	for i, v := range tabs() {
		add(i18n.T("ui.switchTab", v), "", func(m *Model) { m.tab = i; m.query = ""; m.filter(true) })
	}
	m.show(p)
}
