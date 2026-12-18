package tui

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type paneSession struct {
	path   string
	Chats  []string `json:"chats"`
	Active string   `json:"active"`
}

func readPaneSession(account string) paneSession {
	path, err := settings.Path()
	if err != nil || account == "" {
		return paneSession{}
	}
	path = filepath.Join(filepath.Dir(path), fmt.Sprintf("panes-%x.json", sha256.Sum256([]byte(account))))
	s := paneSession{path: path}
	if data, err := os.ReadFile(path); err == nil {
		if json.Unmarshal(data, &s) != nil || len(s.Chats) > maxPanes {
			return paneSession{path: path}
		}
	}
	return s
}

func (m *Model) saveSession() {
	if !m.chatsLoaded || m.session.path == "" {
		return
	}
	s := paneSession{}
	if len(m.panes) > 1 {
		for i, p := range m.panes {
			if i == m.activePane {
				if m.beforePreview != nil {
					p = m.beforePreview
				}
				s.Active = p.chat.JID
			}
			s.Chats = append(s.Chats, p.chat.JID)
		}
	}
	if !slices.Equal(s.Chats, m.session.Chats) || s.Active != m.session.Active {
		writeJSON(m.session.path, s)
	}
}

func (m *Model) restoreSession() {
	var panes []*pane
	active := 0
	for _, id := range m.session.Chats {
		i := slices.IndexFunc(m.chats, func(c wacli.Chat) bool { return c.JID == id })
		if id == "" || i < 0 || slices.ContainsFunc(panes, func(p *pane) bool { return p.chat.JID == id }) {
			continue
		}
		p := newPane(m.s.ShowDetails)
		p.chat, p.draft, p.focus = m.chats[i], m.drafts[id], box
		p.openUnread = p.chat.UnreadCount
		p.opened = true
		if id == m.session.Active {
			active = len(panes)
		}
		panes = append(panes, p)
	}
	if len(panes) == 0 {
		return
	}
	m.panes, m.activePane, m.pane = panes, active, panes[active]
	m.fitPanes()
	if m.chat.Archived {
		m.tab = 4
	}
	m.eachPane(func() {
		m.loadMessages()
		if m.chat.Kind == "group" {
			m.fetchInfo(false)
		}
		m.subscribePresence()
		m.updateCompletions()
	})
}
