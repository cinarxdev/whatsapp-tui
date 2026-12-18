package tui

import (
	"context"
	"slices"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

const (
	minPaneWidth = 38
	maxPanes     = 3
)

type pane struct {
	chat             wacli.Chat
	l                layout
	focus            focus
	opened, needRead bool
	messagesFlight   flight
	stored           []wacli.Message
	history
	draft
	matches        completionList
	details        bool
	detail         wacli.Detail
	detailKey      ref
	detailOffset   int
	typingTo       string
	typingAt       time.Time
	backfilling    bool
	photo          string
	rec            *media.Recorder
	recCancel      context.CancelFunc
	recSeq         int
	popup, closing panel
	closeOpacity   float64
	clearing       string
	effects        map[effect]transition
}

func newPane(details bool) *pane {
	return &pane{details: details, effects: make(map[effect]transition), history: history{limit: page, follow: true, cache: make(map[string]*bubble)}}
}

func (m *Model) isActive() bool { return m.pane == m.panes[m.activePane] }

func (m *Model) withPane(p *pane, fn func()) {
	prev := m.pane
	m.pane = p
	defer func() { m.pane = prev }()
	fn()
}

func (m *Model) eachPane(fn func()) {
	for _, p := range m.panes {
		m.withPane(p, fn)
	}
}

func (m *Model) paneIndex(jid string) int {
	return slices.IndexFunc(m.panes, func(p *pane) bool { return p.chat.JID == jid })
}

func (m *Model) inChat(jid string, fn func()) bool {
	i := m.paneIndex(jid)
	if i < 0 {
		return false
	}
	m.withPane(m.panes[i], fn)
	return true
}

func (m *Model) paneAt(x, y int) int {
	if m.l.side.contains(x, y) {
		return -1
	}
	return slices.IndexFunc(m.panes, func(p *pane) bool { return p.l.chat.contains(x, y) })
}

func (m *Model) savePane() {
	m.endTyping()
	m.cancelRecord()
	if m.chat.JID != "" && (m.active.chat == m.chat.JID || m.starting.chat == m.chat.JID) {
		m.stopPlaying()
	}
	m.trackDraft()
	if m.chat.JID != "" {
		m.drafts[m.chat.JID] = m.draft
	}
}

func (m *Model) restorePreview() {
	if m.beforePreview == nil {
		return
	}
	m.savePane()
	m.pane = m.beforePreview
	m.panes[m.activePane] = m.pane
	m.beforePreview = nil
	for _, c := range m.chats {
		if c.JID == m.chat.JID {
			m.chat = c
			break
		}
	}
	m.loadMessages()
}

func (m *Model) focusPane(i int) {
	if i < 0 || i >= len(m.panes) {
		return
	}
	m.listOverlay = false
	m.listChoice = ""
	m.searchFocus = false
	if i != m.activePane {
		m.restorePreview()
		m.endTyping()
		if m.focus == list {
			m.focus = box
			m.updateCompletions()
		}
		m.markerFrom = m.markerX()
		m.activePane = i
		m.pane = m.panes[i]
		m.lastClick = hit{}
		m.startEffect("marker", "", 160)
	}
	if m.focus == list {
		m.setFocus(box)
	}
	m.keepChatVisible()
}

func (m *Model) split(c wacli.Chat) {
	if c.JID == "" {
		return
	}
	m.restorePreview()
	if i := m.paneIndex(c.JID); i >= 0 {
		m.focusPane(i)
		if !m.opened {
			m.choose(c, true)
		}
		return
	}
	switch {
	case m.chat.JID == "":
		m.choose(c, true)
		return
	case len(m.panes) == maxPanes:
		m.notify(i18n.T("ui.splitReplace"), false)
	case len(m.panes) >= m.paneCapacity():
		m.notify(i18n.T("ui.splitNarrow"), false)
		return
	default:
		if !m.opened {
			m.opened = true
			m.openUnread = m.chat.UnreadCount
			m.subscribePresence()
		}
		m.panes = append(m.panes, newPane(m.s.ShowDetails))
		m.focusPane(len(m.panes) - 1)
	}
	m.choose(c, true)
	m.keepChatVisible()
}

func (m *Model) removePane(i int) {
	m.withPane(m.panes[i], m.savePane)
	m.panes = slices.Delete(m.panes, i, i+1)
	if i < m.activePane || m.activePane >= len(m.panes) {
		m.activePane--
	}
	m.pane = m.panes[m.activePane]
}

func (m *Model) closePane() {
	if len(m.panes) == 1 {
		return
	}
	m.beforePreview = nil
	m.markerFrom = m.markerX()
	m.removePane(m.activePane)
	m.startEffect("marker", "", 160)
	m.lastClick = hit{}
	m.focusPane(m.activePane)
}

func (m *Model) paneCapacity() int {
	return clamp((m.w+1)/(minPaneWidth+1), maxPanes)
}

func (m *Model) fitPanes() {
	if m.w <= 0 {
		return
	}
	for len(m.panes) > max(1, m.paneCapacity()) {
		i := len(m.panes) - 1
		if i == m.activePane {
			i = 0
		}
		m.removePane(i)
	}
	m.listOverlay = len(m.panes) > 1 && m.focus == list && m.fixedSidebar() == 0 && !m.s.HideChatList
}

func (m *Model) fixedSidebar() int {
	if m.w < 76 {
		return 0
	}
	available := m.w - len(m.panes)*(minPaneWidth+1) + 1
	if available < 33 {
		return 0
	}
	return max(33, min(m.w*30/100, 48, available))
}

func (m *Model) toggleList() {
	hide := m.sidebarWidth() > 0
	changed := hide != m.s.HideChatList
	m.s.HideChatList = hide
	if hide && m.focus == list {
		m.setFocus(box)
	}
	m.listOverlay = !hide && m.fixedSidebar() == 0 && len(m.panes) > 1
	if !hide && m.fixedSidebar() == 0 {
		m.setFocus(list)
	}
	if changed {
		m.save()
	}
}

func (m *Model) paneBounds() rect {
	left := m.sidebarWidth()
	if m.listOverlay {
		left = 0
	}
	n := len(m.panes)
	i := slices.Index(m.panes, m.pane)
	span := m.w - left + 1
	x := left + span*i/n
	return rect{x, 0, max(0, left+span*(i+1)/n-x-1), m.h}
}

func (m *Model) paneWidth() int {
	if w := m.paneBounds().w; w > 0 {
		return w
	}
	return m.w
}

func (m *Model) markerX() int {
	r := m.l.chat
	return interpolate(m.markerFrom, r.x+r.w/2, m.progress("marker", ""))
}

func (m *Model) anyPane(test func() bool) bool {
	prev := m.pane
	defer func() { m.pane = prev }()
	for _, p := range m.panes {
		m.pane = p
		if test() {
			return true
		}
	}
	return false
}

func (m *Model) paneJob(work job) job {
	owner := m.pane
	return func(ctx context.Context) change {
		apply := work(ctx)
		if apply == nil {
			return nil
		}
		return func(m *Model) {
			if slices.Contains(m.panes, owner) || owner == m.beforePreview {
				m.withPane(owner, func() { apply(m) })
			}
		}
	}
}

func (m *Model) preview(c wacli.Chat) {
	m.listChoice = ""
	if i := m.paneIndex(c.JID); c.JID != "" && i >= 0 && i != m.activePane {
		m.restorePreview()
		m.listChoice = c.JID
		return
	}
	if m.beforePreview != nil && m.beforePreview.chat.JID == c.JID {
		m.restorePreview()
		return
	}
	if m.beforePreview == nil && m.chat.JID != "" && m.chat.JID != c.JID {
		m.savePane()
		m.beforePreview = m.pane
		m.pane = newPane(m.details)
		m.panes[m.activePane] = m.pane
	}
	m.choose(c, false)
}
