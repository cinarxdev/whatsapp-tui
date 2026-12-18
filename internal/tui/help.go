package tui

import (
	"strings"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
)

func (m *Model) welcome() {
	m.show(panel{kind: "welcome", title: i18n.T("ui.welcome"), items: []item{
		{label: i18n.T("ui.language"), right: "← " + m.languageName() + " →", run: func(m *Model) { m.cycleLanguage(1); m.welcome() }},
		{label: i18n.T("ui.welcomeMouse"), right: i18n.T("ui.mouse")},
		{label: i18n.T("ui.select"), right: "↑"},
		{label: i18n.T("ui.showReceipts"), right: "i"},
		{label: i18n.T("ui.findCommand"), right: "Ctrl+K"},
		{label: i18n.T("ui.settings"), right: "F2"},
		{label: i18n.T("ui.welcomeStart"), right: "Enter", run: func(m *Model) { m.save() }},
	}})
}

func (m *Model) help() {
	p := panel{kind: "help", title: i18n.T("ui.helpTitle")}
	section := func(title string, entries ...action) {
		p.items = append(p.items, item{label: title, section: title})
		for _, a := range entries {
			p.items = append(p.items, item{label: a.label, right: a.key, section: title})
		}
	}
	section(i18n.T("ui.navigation"),
		action{"Tab / Shift+Tab", i18n.T("ui.focus")},
		action{"↑ ↓", i18n.T("ui.preview")},
		action{"Alt+↑ / Alt+↓", i18n.T("ui.jumpUnread")},
		action{"Enter", i18n.T("ui.openSend")},
		action{"Esc", i18n.T("ui.back")},
		action{"Ctrl+K", i18n.T("ui.findCommand")},
		action{"|", i18n.T("ui.split")},
		action{"Ctrl+B", i18n.T("ui.toggleList")},
		action{"Alt+← / Alt+→", i18n.T("ui.focusPane")},
		action{"Alt+1 / 2 / 3", i18n.T("ui.jumpPane")},
		action{"Ctrl+W", i18n.T("ui.closePane")},
		action{"Ctrl+F", i18n.T("ui.searchChat")},
		action{"PgUp / PgDn", i18n.T("ui.page")},
		action{"F2", i18n.T("ui.settings")},
		action{"Ctrl+C", i18n.T("ui.quit")})
	section(i18n.T("ui.messages"),
		action{"↑", i18n.T("ui.select")},
		action{"Enter", i18n.T("ui.openSelected")},
		action{i18n.T("ui.rightClick"), i18n.T("ui.helpMouse")},
		action{"i", i18n.T("ui.showReceipts")},
		action{"y", i18n.T("ui.replyMessage")},
		action{"x", i18n.T("ui.reactMessage")},
		action{"x +", i18n.T("ui.helpReact")},
		action{"f", i18n.T("ui.forwardMessage")},
		action{"c", i18n.T("ui.copyMessage")},
		action{"e", i18n.T("ui.editMessage")},
		action{"d", i18n.T("ui.deleteMessage")},
		action{"q", i18n.T("ui.toQuote")},
		action{"Home / End", i18n.T("ui.firstLast")})
	section(i18n.T("ui.compose"),
		action{"Ctrl+J / Alt+Enter", i18n.T("ui.lineBreak")},
		action{"Ctrl+E / :smile", i18n.T("ui.helpEmoji")},
		action{"@", i18n.T("ui.helpTag")},
		action{"Tab / Enter", i18n.T("ui.helpSuggest")},
		action{"* _ ~ \x60", i18n.T("ui.helpFormat")},
		action{">  -  1.", i18n.T("ui.helpList")},
		action{"Ctrl+O", i18n.T("ui.chooseFile")},
		action{"Alt+V", i18n.T("ui.paste")},
		action{"Ctrl+R", i18n.T("ui.startRecord")},
		action{"Alt+D", i18n.T("ui.asDocument")})
	section(i18n.T("ui.media"),
		action{"o", i18n.T("ui.external")},
		action{"s", i18n.T("ui.saveAs")},
		action{i18n.T("ui.space"), i18n.T("ui.togglePlay")},
		action{"← →", i18n.T("ui.seek")},
		action{"h", i18n.T("ui.speedChange")})
	section(i18n.T("ui.chats"),
		action{"Alt+S", i18n.T("ui.pin")},
		action{"Alt+M", i18n.T("ui.mute")},
		action{"Alt+A", i18n.T("ui.archive")},
		action{"Alt+U", i18n.T("ui.markUnread")},
		action{"Alt+B", i18n.T("ui.chatInfo")},
		action{"Alt+G", i18n.T("ui.fetchHistory")})
	for _, c := range commands {
		v := i18n.T("ui.command." + c.key)
		p.items = append(p.items, item{section: i18n.T("ui.chats"), label: syntax(v), right: v, run: func(m *Model) { m.setFocus(box); m.complete(v) }})
	}
	m.show(p)
}

func (p panel) helpResults() []item {
	var rows []item
	query := fold(p.query)
	for _, v := range p.items {
		if v.right == "" || !strings.Contains(fold(v.section+" "+v.label+" "+v.right), query) {
			continue
		}
		if len(rows) == 0 || rows[len(rows)-1].section != v.section {
			rows = append(rows, item{label: v.section, section: v.section})
		}
		rows = append(rows, v)
	}
	return rows
}
