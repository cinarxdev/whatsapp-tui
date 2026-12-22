package tui

import (
	"context"
	"os"
	"reflect"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func (m *Model) Init() tea.Cmd {
	b := m.b
	return m.task(15*time.Second, func(ctx context.Context) change {
		st, err := b.CheckStatus(ctx)
		session := readPaneSession(st.LinkedJID)
		firstRun := false
		if path, pathErr := settings.Path(); pathErr == nil {
			_, statErr := os.Stat(path)
			firstRun = os.IsNotExist(statErr)
		}
		return func(m *Model) {
			m.ready = err == nil && st.Authenticated && !st.SessionRevoked
			m.login = !m.ready
			m.updateTitle()
			if m.issue(err, i18n.T("ui.checkFailed")) || m.login {
				return
			}
			m.toast = ""
			m.session = session
			m.loadDrafts(st.LinkedJID)
			if !m.hinted {
				m.hinted = true
				m.checkUpdates(true)
				if firstRun {
					m.welcome()
				}
				m.notify(i18n.T("ui.intro"), false)
			}
			m.loadChats()
			m.startSync()
		}
	})
}
func (m *Model) authenticate() {
	m.login = false
	b := m.b
	m.queue(func() tea.Msg {
		cmd := b.AuthCmd()
		return change(func(m *Model) {
			if cmd == nil {
				m.login = true
				return
			}
			m.queue(tea.ExecProcess(cmd, func(err error) tea.Msg {
				return change(func(m *Model) {
					if m.issue(err, i18n.T("ui.connectFailed")) {
						m.login = true
						return
					}
					m.queue(m.Init())
				})
			}))
		})
	})
}
func (m *Model) startSync() {
	if m.syncCancel != nil {
		m.syncCancel()
	}
	ctx, cancel := context.WithCancel(m.ctx)
	m.syncCancel = cancel
	b := m.b
	m.queue(func() tea.Msg {
		ch, err := b.StartSync(ctx)
		return change(func(m *Model) {
			if !m.issue(err, i18n.T("ui.syncFailed")) {
				m.queue(listen(ctx, ch))
			}
		})
	})
}
func listen(ctx context.Context, ch <-chan wacli.SyncEvent) tea.Cmd {
	return func() tea.Msg {
		select {
		case <-ctx.Done():
			return nil
		case e, ok := <-ch:
			if !ok {
				return nil
			}
			return change(func(m *Model) {
				if ctx.Err() != nil {
					return
				}
				m.event(e)
				m.queue(listen(ctx, ch))
			})
		}
	}
}
func (m *Model) event(e wacli.SyncEvent) {
	st := m.presence[e.ChatJID]
	switch e.Type {
	case wacli.EventChanged:
		m.unchanged = true
		if !m.debounce {
			m.debounce = true
			m.after(m.refreshDelay(), func(m *Model) {
				m.debounce = false
				m.unchanged = true
				m.refresh()
			})
		}
	case wacli.EventBacklog:
		m.backlog(e)
	case wacli.EventOffline:
		m.catchup = catchup{}
		m.notify(i18n.T("ui.offline"), true)
	case wacli.EventConnected:
		m.refresh()
	case wacli.EventLoggedOut:
		if m.syncCancel != nil {
			m.syncCancel()
		}
		m.stopPlaying()
		m.eachPane(m.cancelRecord)
		if m.disk != nil {
			m.eachPane(m.trackDraft)
			m.disk.close()
			m.disk = nil
		}
		clear(m.drafts)
		m.pane = newPane(m.s.ShowDetails)
		if m.s.HideChatList {
			m.focus = box
		}
		m.panes = []*pane{m.pane}
		m.activePane, m.beforePreview, m.listOverlay = 0, nil, false
		m.ready, m.login = false, true
		m.listChoice = ""
		m.chats, m.filtered = nil, nil
		clear(m.pictures)
		clear(m.info)
		clear(m.globalEffects)
		clear(m.presence)
		m.chatsLoaded = false
		clear(m.notified)
		m.ticking = false
		m.updateTitle()
	case wacli.EventPresence:
		st.online = ""
		if e.Active {
			st.online = i18n.T("ui.online")
		} else if !e.LastSeen.IsZero() {
			st.online = lastSeen(e.LastSeen, m.clock())
		}
		m.presence[e.ChatJID] = st
	case wacli.EventTyping:
		st.typing = ""
		if e.Active {
			if e.Sender != "" {
				st.typing = single(e.Sender) + " "
			}
			if e.Recording {
				st.typing += i18n.T("ui.recording")
			} else {
				st.typing += i18n.T("ui.typing")
			}
			st.expires = m.clock().Add(7 * time.Second)
			m.after(7*time.Second, func(m *Model) {
				v := m.presence[e.ChatJID]
				if !v.expires.After(m.clock()) {
					v.typing = ""
					m.presence[e.ChatJID] = v
				}
			})
		}
		m.presence[e.ChatJID] = st
	}
}
func (m *Model) refresh() { m.loadChats(); m.eachPane(m.loadMessages) }
func (f *flight) start() bool {
	if f.busy {
		f.again = true
		return false
	}
	f.busy = true
	return true
}
func (f *flight) finish(next func()) {
	again := f.again
	*f = flight{}
	if again {
		next()
	}
}
func unread(c wacli.Chat) bool { return c.Unread || c.UnreadCount > 0 }
func (m *Model) loadChats() {
	m.maybeCheckUpdates()
	if !m.chatsFlight.start() {
		return
	}
	b := m.b
	m.run(func(ctx context.Context) change {
		chats, err := b.ListChats(ctx, 1000)
		return func(m *Model) {
			defer m.chatsFlight.finish(m.loadChats)
			if !m.ready || m.issue(err, i18n.T("ui.chatsFailed")) {
				return
			}
			initial := !m.chatsLoaded
			quiet := m.catchup.quiet()
			m.catchup.settling = false
			m.chatsLoaded = true
			if slices.Equal(m.chats, chats) {
				m.unchanged = true
				return
			}
			old := make(map[string]wacli.Chat, len(m.chats))
			for _, c := range m.chats {
				old[c.JID] = c
			}
			ring := false
			for _, c := range chats {
				prev := old[c.JID]
				if !initial && (c.LastTS.After(prev.LastTS) || c.LastPreview != prev.LastPreview || unreadMessages(c) > unreadMessages(prev)) {
					m.startEffect("row", c.JID, 240)
				}
				if len(old) > 0 && unreadMessages(c) > unreadMessages(prev) {
					m.startEffect("badge", c.JID, 240)
				}
				if prev.LastFromMe && c.LastFromMe && c.LastTick != prev.LastTick {
					m.startEffect("preview", c.JID, 300)
				}
				fresh := unread(c) && (!unread(prev) || c.UnreadCount > prev.UnreadCount || c.LastTS.After(prev.LastTS))
				if fresh && !initial && !quiet && !c.Muted && !c.LastFromMe && (c.LastTS.After(prev.LastTS) || c.UnreadCount > prev.UnreadCount) {
					ring = true
					m.notifyChat(c)
				}
				m.inChat(c.JID, func() {
					m.chat = c
					if fresh && m.opened {
						m.needRead = true
						m.markRead()
					}
				})
			}
			if ring && m.s.Bell {
				m.queue(ringBell)
			}
			if len(old) > 0 && m.enabled("tab") {
				m.tabEffects(tabCounts(m.chats), tabCounts(chats))
			}
			m.chats = slices.Clone(chats)
			if initial {
				m.restoreSession()
			}
			m.updateTitle()
			m.filter(false)
		}
	})
}
func (m *Model) loadMessages() {
	id := m.chat.JID
	if id == "" || !m.messagesFlight.start() {
		return
	}
	if !m.follow && !m.exhausted && len(m.stored) >= m.limit && (m.firstVisible() < page/2 || m.selected != "" && m.index(m.selected) < page/2) {
		m.limit += page
	}
	b, n := m.b, m.limit
	m.run(m.paneJob(func(ctx context.Context) change {
		rows, err := b.ListMessages(ctx, id, n)
		return func(m *Model) {
			defer m.messagesFlight.finish(m.loadMessages)
			if id != m.chat.JID || m.issue(err, i18n.T("ui.messagesFailed")) {
				return
			}
			if m.loaded && len(m.justSent) == 0 && reflect.DeepEqual(m.stored, rows) && m.jump == "" && m.exhausted == (len(rows) < n) {
				m.unchanged = true
				return
			}
			m.accept(rows, n)
		}
	}))
}
func (m *Model) accept(rows []wacli.Message, n int) {
	old := make(map[string]wacli.Message, len(m.stored))
	for _, msg := range m.stored {
		old[msg.ID] = msg
	}
	if m.loaded {
		var tail wacli.Message
		if len(m.stored) > 0 {
			tail = m.stored[len(m.stored)-1]
		}
		for i := len(rows) - 1; i >= 0; i-- {
			v := rows[i]
			if v.ID == tail.ID || v.Timestamp.Before(tail.Timestamp) {
				break
			}
			if _, ok := old[v.ID]; !ok && !v.FromMe {
				if m.follow {
					m.startEffect("incoming", v.ID, 180)
				} else {
					if m.newCount == 0 {
						m.startEffect("latest", "", 180)
					}
					m.newCount++
				}
			}
		}
	}
	for _, v := range rows {
		if prev, ok := old[v.ID]; ok {
			if reflect.DeepEqual(prev, v) {
				continue
			}
			m.changeEffects(prev, v)
		}
		delete(m.cache, v.ID)
		if v.ID == m.selected {
			m.detailKey = ref{}
		}
	}
	if m.photo != "" && !slices.ContainsFunc(rows, func(v wacli.Message) bool { return v.ID == m.photo && !v.Revoked }) {
		m.photo = ""
	}
	if m.active.chat == m.chat.JID && m.active.id != "" && !slices.ContainsFunc(rows, func(v wacli.Message) bool { return v.ID == m.active.id && !v.Revoked }) {
		m.stopPlaying()
	}
	if !m.loaded && (m.opened || m.sidebarWidth() < m.w) {
		m.startEffect("open", "", 180)
	}
	m.stored = slices.Clone(rows)
	m.settle()
	m.justSent = nil
	m.loaded, m.exhausted = true, len(rows) < n
	m.combine()
	if m.jump != "" && !slices.ContainsFunc(rows, func(v wacli.Message) bool { return v.ID == m.jump }) {
		if !m.exhausted && n < 10000 {
			m.limit = n * 2
			m.loadMessages()
		} else {
			m.jump = ""
			m.notify(i18n.T("ui.missing"), true)
		}
	}
}
func (m *Model) combine() {
	m.settle()
	m.messages = append(m.messages[:0], m.stored...)
	for _, list := range [][]*outgoing{m.justSent, m.pending[m.chat.JID]} {
		for _, o := range list {
			if o.match == "" {
				m.messages = append(m.messages, o.msg)
			}
		}
	}
	if m.selected != "" && !slices.ContainsFunc(m.messages, func(v wacli.Message) bool { return v.ID == m.selected }) {
		m.setFocus(box)
	}
}
func (m *Model) choose(c wacli.Chat, open bool) {
	if open {
		m.listChoice = ""
		m.listOverlay = false
		if c.JID != m.chat.JID {
			m.restorePreview()
		}
		m.beforePreview = nil
		if i := m.paneIndex(c.JID); i >= 0 && i != m.activePane {
			m.endTyping()
			if m.focus == list {
				m.focus = box
			}
			m.panes[i], m.panes[m.activePane] = m.pane, m.panes[i]
			m.pane = m.panes[m.activePane]
			m.popup = panel{}
			m.photo = ""
		}
	}
	if m.chat.JID != c.JID {
		if i := m.chatIndex(); i >= m.first && i < m.listEnd() && c.JID != "" {
			m.previousRow = i - m.first
			m.startEffect("bar", "", 160)
		}
		delete(m.effects, effect{"open", ""})
		delete(m.effects, effect{"composer", ""})
		delete(m.effects, effect{"latest", ""})
		delete(m.effects, effect{"scroll", ""})
		m.clearing = ""
		m.savePane()
		m.photo = ""
		m.detailKey = ref{}
		m.matches = completionList{}
		m.backfilling = false
		m.lastClick = hit{}
		m.draft = m.drafts[c.JID]
		m.chat = c
		if c.JID != "" && (open || m.sidebarWidth() < m.w) {
			m.startEffect("header", "", 180)
		}
		if !open && m.focus != list && !m.s.HideChatList {
			m.setFocus(list)
		}
		m.opened, m.needRead = false, false
		m.stored = nil
		m.resetHistory()
		m.combine()
		m.loadMessages()
		if c.Kind == "group" && m.info[c.JID].JID == "" {
			m.fetchInfo(false)
		}
	}
	if !open || c.JID == "" {
		return
	}
	if !m.opened {
		m.startEffect("header", "", 180)
		if m.loaded {
			m.startEffect("open", "", 180)
		}
		m.unreadID = ""
		m.openUnread = m.chat.UnreadCount
		m.follow = true
		if m.openUnread > m.limit {
			m.limit = m.openUnread + page
			m.loadMessages()
		}
	}
	m.opened, m.needRead = true, m.needRead || unread(m.chat) && !m.reading[c.JID]
	m.setFocus(box)
	m.markRead()
	m.subscribePresence()
}
func (m *Model) subscribePresence() {
	c, b := m.chat, m.b
	if c.Kind == "dm" {
		m.run(func(ctx context.Context) change { _ = b.SubscribePresence(ctx, c.JID); return nil })
	}
}
func (m *Model) markRead() {
	c := m.chat
	if m.blur || !m.opened || !m.needRead || !unread(c) || m.reading[c.JID] {
		return
	}
	m.reading[c.JID] = true
	m.needRead = false
	b, receipts := m.b, m.s.ReadReceipts
	m.run(func(ctx context.Context) change {
		err := b.MarkRead(ctx, c.JID, receipts)
		return func(m *Model) {
			delete(m.reading, c.JID)
			if m.issue(err, i18n.T("ui.readFailed")) {
				return
			}
			if i := m.paneIndex(c.JID); i >= 0 && m.panes[i].needRead {
				m.withPane(m.panes[i], m.markRead)
				return
			}
			for i, v := range m.chats {
				if v.JID == c.JID && !v.LastTS.After(c.LastTS) && v.UnreadCount <= c.UnreadCount {
					v.Unread, v.UnreadCount = false, 0
					m.chats[i] = v
					if i := m.paneIndex(c.JID); i >= 0 {
						m.panes[i].chat = v
					}
				}
			}
			m.filter(false)
			m.updateTitle()
		}
	})
}
func (m *Model) updateTitle() {
	n := 0
	for _, c := range m.chats {
		n += unreadMessages(c)
	}
	title := i18n.T("ui.title")
	if n > 0 {
		title = i18n.T("ui.unreadTitle", n)
	}
	if m.title != title {
		m.title = title
		m.queue(tea.SetWindowTitle(title))
	}
}
func (m *Model) typing(on bool) {
	if !m.s.TypingStatus {
		return
	}
	id := m.chat.JID
	if !on {
		id = m.typingTo
	}
	if id == "" {
		return
	}
	b := m.b
	m.run(func(ctx context.Context) change { _ = b.SendTyping(ctx, id, on); return nil })
}
func (m *Model) endTyping() { m.typing(false); m.typingTo = "" }
func (m *Model) startedTyping() {
	if !m.s.TypingStatus || m.blur || m.chat.JID == "" {
		return
	}
	if m.input == "" {
		m.endTyping()
		return
	}
	if m.typingTo == "" {
		m.typingTimer(4 * time.Second)
	}
	if m.typingTo == "" || time.Since(m.typingAt) > 3*time.Second {
		m.typing(true)
	}
	m.typingAt = time.Now()
	m.typingTo = m.chat.JID
}

func (m *Model) typingTimer(delay time.Duration) {
	p := m.pane
	m.after(delay, func(m *Model) { m.withPane(p, func() { checkTyping(m) }) })
}
func checkTyping(m *Model) {
	if m.typingTo == "" {
		m.unchanged = true
		return
	}
	delay := 4*time.Second - time.Since(m.typingAt)
	if delay > 0 {
		m.typingTimer(delay)
	} else {
		m.endTyping()
	}
	m.unchanged = true
}

func (m *Model) notifyChat(c wacli.Chat) {
	if i := m.paneIndex(c.JID); !m.s.Notify || i >= 0 && m.panes[i].opened && !m.blur {
		return
	}
	now := m.clock()
	if at, ok := m.notified[c.JID]; ok && now.Sub(at) < 5*time.Second {
		return
	}
	m.notified[c.JID] = now
	title := display(c.Name, c.JID)
	if c.Kind == "group" && single(c.LastSender) != "" {
		title = i18n.T("ui.groupTitle", single(c.LastSender), title)
	}
	body := i18n.T("ui.newMessage")
	if m.s.NotifyPreview && single(c.LastPreview) != "" {
		body = single(c.LastPreview)
	}
	send := m.desktop
	m.queue(func() tea.Msg { _ = send(title, body); return nil })
}
