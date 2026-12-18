package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func splitDemo(t *testing.T, lang string) *Model {
	t.Helper()
	m := profileDemo(t, lang)
	m.filtered = nil
	m.filter(false)
	m.s.TypingStatus = false
	m.s.CheckUpdates = false
	resize(m, 200, 60)
	m.loadMessages()
	m.setFocus(list)
	execute(m, press(m, tea.KeyEnter))
	return m
}

func splitChat(m *Model, c wacli.Chat) tea.Cmd {
	_, cmd := m.Update(change(func(m *Model) { m.split(c) }))
	return cmd
}

func paneAlt(m *Model, key tea.KeyType, digit ...rune) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: key, Alt: true, Runes: digit})
	return cmd
}

func findHit(t *testing.T, m *Model, action string, match func(hit) bool) hit {
	t.Helper()
	for _, h := range m.canvasHits() {
		if h.action == action && (match == nil || match(h)) {
			return h
		}
	}
	t.Fatal("missing target", action)
	return hit{}
}

func TestSplitNavigation(t *testing.T) {
	m := splitDemo(t, "en")
	first := m.pane
	typeText(m, "draft 1")
	row := findHit(t, m, "chat", func(h hit) bool { return h.id == demoDeniz })
	m.Update(tea.MouseMsg{X: row.x + 1, Y: row.y, Button: tea.MouseButtonRight})
	if m.pane != first || m.chat.JID == demoDeniz {
		t.Fatal("right click replaced chat")
	}
	option := findHit(t, m, "option", func(h hit) bool { return m.popup.items[h.index].label == "Open in split view" })
	execute(m, click(m, option.x, option.y))
	if len(m.panes) != 2 || m.activePane != 1 || m.chat.JID != demoDeniz || m.focus != box {
		t.Fatal("menu split")
	}
	second := m.pane
	typeText(m, "pane 2 only")
	press(m, tea.KeyCtrlK)
	typeText(m, "Open Ece Yıldız in split view")
	execute(m, press(m, tea.KeyEnter))
	if len(m.panes) != 3 || m.activePane != 2 || m.chat.Name != "Ece Yıldız" {
		t.Fatal("palette split", m.chat)
	}
	third := m.pane
	typeText(m, "draft 3")
	paneAlt(m, tea.KeyLeft)
	if m.pane != second || m.input != "pane 2 only" {
		t.Fatal("left")
	}
	paneAlt(m, tea.KeyRight)
	if m.pane != third || m.input != "draft 3" {
		t.Fatal("right")
	}
	for i, p := range m.panes {
		paneAlt(m, tea.KeyRunes, rune('1'+i))
		if m.pane != p {
			t.Fatal("jump", i)
		}
	}
	click(m, second.l.box.x+3, second.l.box.y)
	if m.pane != second {
		t.Fatal("click")
	}
	send := press(m, tea.KeyEnter)
	if shown(m, "pane 2 only") != 1 || m.messages[len(m.messages)-1].Tick != wacli.TickPending {
		t.Fatal("pending bubble")
	}
	paneAlt(m, tea.KeyRunes, '1')
	execute(m, send)
	if m.pane != first || m.input != "draft 1" || third.input != "draft 3" || second.input != "" {
		t.Fatal("draft or focus lost")
	}
	for _, p := range m.panes {
		rows, err := m.b.ListMessages(context.Background(), p.chat.JID, 100)
		if err != nil {
			t.Fatal(err)
		}
		count := func(rows []wacli.Message) int {
			n := 0
			for _, v := range rows {
				if v.Text == "pane 2 only" {
					n++
					if v.Tick == wacli.TickPending || v.ChatJID != second.chat.JID {
						t.Fatal("send not settled", v)
					}
				}
			}
			return n
		}
		want := 0
		if p == second {
			want = 1
		}
		if count(rows) != want || count(p.messages) != want {
			t.Fatal("wrong send count", p.chat.Name)
		}
	}
	execute(m, splitChat(m, second.chat))
	if m.pane != second || len(m.panes) != 3 {
		t.Fatal("duplicate")
	}
	other := m.chats[slices.IndexFunc(m.chats, func(c wacli.Chat) bool { return m.paneIndex(c.JID) < 0 && !c.Archived })]
	cmd := splitChat(m, other)
	if m.activePane != 1 || len(m.panes) != 3 || m.chat.JID != other.JID || m.toast != i18n.T("ui.splitReplace") {
		t.Fatal("replace")
	}
	execute(m, cmd)
	close := findHit(t, m, "closePane", func(h hit) bool { return third.l.chat.contains(h.x, h.y) })
	click(m, close.x+1, close.y)
	if len(m.panes) != 2 || m.panes[0] != first || m.panes[1] != second {
		t.Fatal("close button")
	}
	press(m, tea.KeyCtrlW)
	press(m, tea.KeyCtrlW)
	if len(m.panes) != 1 || m.pane != first || m.input != "draft 1" || m.l.chat.right() != m.w {
		t.Fatal("last pane")
	}
}

func TestSplitListKeyAndFocus(t *testing.T) {
	m := splitDemo(t, "tr")
	first := m.pane
	typeText(m, "taslak")
	press(m, tea.KeyEsc)
	execute(m, press(m, tea.KeyDown))
	target := m.chat
	execute(m, typeText(m, "|"))
	if len(m.panes) != 2 || m.panes[0] != first || first.input != "taslak" || m.chat.JID != target.JID {
		t.Fatal("lost original pane")
	}
	second := m.pane
	press(m, tea.KeyEsc)
	execute(m, press(m, tea.KeyDown))
	execute(m, typeText(m, "|"))
	if len(m.panes) != 3 || m.panes[1] != second {
		t.Fatal("third pane")
	}
	third := m.pane
	paneAlt(m, tea.KeyRunes, '1')
	press(m, tea.KeyTab)
	press(m, tea.KeyPgUp)
	details := typeText(m, "i")
	id, y := m.selected, m.offset
	paneAlt(m, tea.KeyRunes, '2')
	execute(m, details)
	if first.detail.MsgID != id || first.offset != y || !first.details || m.details {
		t.Fatal("inactive selection or details lost")
	}
	press(m, tea.KeyCtrlF)
	typeText(m, "arama")
	if m.popup.scope != target.JID {
		t.Fatal("search scope")
	}
	paneAlt(m, tea.KeyRunes, '3')
	profile := paneAlt(m, tea.KeyRunes, 'b')
	paneAlt(m, tea.KeyRunes, '1')
	execute(m, profile)
	checkFrame(t, m)
	if m.popup.kind != "" || m.selected != id || m.offset != y || second.popup.query != "arama" || third.popup.kind != "info" || third.popup.page.x < third.l.chat.x {
		t.Fatal("pane state changed")
	}
	paneAlt(m, tea.KeyRunes, '2')
	press(m, tea.KeyEsc)
	row := findHit(t, m, "chat", func(h hit) bool { return m.paneIndex(h.id) < 0 })
	execute(m, click(m, row.x, row.y))
	if m.pane != second || m.chat.JID != row.id || m.panes[0] != first || m.panes[2] != third {
		t.Fatal("normal click")
	}
	press(m, tea.KeyEsc)
	execute(m, press(m, tea.KeyDown))
	next := m.listChat().JID
	execute(m, press(m, tea.KeyEnter))
	if m.chat.JID != next || m.activePane != 1 || len(m.panes) != 3 {
		t.Fatal("normal enter")
	}
}

func TestSplitWidthsAndList(t *testing.T) {
	for _, lang := range []string{"tr", "en"} {
		m := splitDemo(t, lang)
		toggle := func() {
			h := findHit(t, m, "toggleList", nil)
			execute(m, click(m, h.x, h.y))
		}
		toggle()
		if m.l.side.w != 0 || !settings.Load().HideChatList || m.l.chat.w != m.w {
			t.Fatal("hide")
		}
		toggle()
		if m.l.side.w == 0 || settings.Load().HideChatList {
			t.Fatal("show")
		}
		for n := 1; n <= 3; n++ {
			for _, hidden := range []bool{false, true} {
				for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
					resize(m, 200, 60)
					if m.s.HideChatList != hidden {
						execute(m, press(m, tea.KeyCtrlB))
					}
					for len(m.panes) < n {
						i := slices.IndexFunc(m.filtered, func(c wacli.Chat) bool { return m.paneIndex(c.JID) < 0 })
						execute(m, splitChat(m, m.filtered[i]))
					}
					active := m.pane
					resize(m, size[0], size[1])
					checkFrame(t, m)
					want := min(n, max(1, (m.w+1)/39))
					if len(m.panes) != want || m.pane != active || m.s.HideChatList != hidden {
						t.Fatal("collapse", size, n, hidden)
					}
					if (m.l.side.w > 0) != (!hidden && m.w >= 76 && (m.w == 200 || m.w == 120 && want <= 2 || want == 1)) {
						t.Fatal("sidebar", size, want, hidden)
					}
					x := m.l.side.w
					for _, p := range m.panes {
						if p.l.chat.x != x || p.l.chat.w < 38 || p.l.chat.w-m.panes[0].l.chat.w > 1 {
							t.Fatal("pane geometry", size, p.l)
						}
						x = p.l.chat.right() + 1
					}
					if x != m.w+1 {
						t.Fatal("right edge")
					}
					if want < 3 && (size[0] == 60 || size[0] == 80 && want == 2) {
						i := slices.IndexFunc(m.filtered, func(c wacli.Chat) bool { return m.paneIndex(c.JID) < 0 })
						splitChat(m, m.filtered[i])
						if m.pane != active || len(m.panes) != want || m.toast != i18n.T("ui.splitNarrow") {
							t.Fatal("narrow refusal")
						}
						checkFrame(t, m)
					}
				}
			}
		}
	}
}

type paneStore struct {
	wacli.Backend
	reads    []string
	loads    map[string]int
	arrival  string
	incoming string
	at       time.Time
}

func (b *paneStore) MarkRead(ctx context.Context, id string, send bool) error {
	b.reads = append(b.reads, fmt.Sprint(id, " ", send))
	if id == b.arrival {
		b.arrival = ""
	}
	return b.Backend.MarkRead(ctx, id, send)
}
func (b *paneStore) ListChats(ctx context.Context, n int) ([]wacli.Chat, error) {
	rows, err := b.Backend.ListChats(ctx, n)
	for i := range rows {
		if rows[i].JID == b.arrival {
			rows[i].UnreadCount++
			rows[i].LastTS = b.at
			rows[i].LastFromMe = false
		}
	}
	return rows, err
}
func (b *paneStore) ListMessages(ctx context.Context, id string, n int) ([]wacli.Message, error) {
	b.loads[id]++
	rows, err := b.Backend.ListMessages(ctx, id, n)
	if id == b.incoming {
		rows = append(rows, wacli.Message{ChatJID: id, ID: "new", Timestamp: b.at, Text: "hello"})
	}
	return rows, err
}
func TestSplitReceiptsAndRefresh(t *testing.T) {
	for _, send := range []bool{false, true} {
		m := splitDemo(t, "en")
		b := &paneStore{Backend: m.b, loads: make(map[string]int)}
		m.b = b
		m.s.ReadReceipts = send
		m.desktop = func(title, body string) error { t.Fatal("notification for visible pane", title, body); return nil }
		press(m, tea.KeyEsc)
		for !strings.HasPrefix(m.chat.Name, "Ece") && m.chatIndex() < len(m.filtered)-1 {
			execute(m, press(m, tea.KeyDown))
		}
		if len(b.reads) != 0 || !unread(m.chat) {
			t.Fatal("preview", b.reads)
		}
		id := m.chat.JID
		execute(m, typeText(m, "|"))
		if m.unreadID == "" || m.dividerCount != 1 {
			t.Fatal("missing divider")
		}
		execute(m, splitChat(m, m.chat))
		if !slices.Equal(b.reads, []string{fmt.Sprint(id, " ", send)}) {
			t.Fatal("read count", b.reads)
		}
		execute(m, splitChat(m, m.filtered[1]))
		clear(b.loads)
		b.arrival, b.incoming, b.at = id, id, time.Now()
		for range 5 {
			m.refresh()
		}
		_, cmd := m.Update(change(nil))
		execute(m, cmd)
		for _, p := range m.panes {
			if b.loads[p.chat.JID] != 2 {
				t.Fatal("refresh not bounded", b.loads)
			}
		}
		if p := m.panes[m.paneIndex(id)]; p.messages[len(p.messages)-1].ID != "new" || p == m.pane {
			t.Fatal("inactive chat did not receive message")
		}
		if len(b.reads) != 2 || b.reads[0] != b.reads[1] || m.ticking {
			t.Fatal("incoming", b.reads)
		}
	}
}

func (b *paneStore) StartSync(context.Context) (<-chan wacli.SyncEvent, error) {
	ch := make(chan wacli.SyncEvent)
	close(ch)
	return ch, nil
}

func TestSplitRestart(t *testing.T) {
	m := splitDemo(t, "en")
	st, err := m.b.CheckStatus(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	m.session = readPaneSession(st.LinkedJID)
	m.loadDrafts(st.LinkedJID)
	first := m.chat.JID
	typeText(m, "local draft")
	execute(m, splitChat(m, m.filtered[1]))
	active := m.chat.JID
	execute(m, splitChat(m, m.filtered[2]))
	paneAlt(m, tea.KeyRunes, '2')
	m.saveSession()
	m.disk.close()
	saved := readPaneSession(st.LinkedJID)
	if len(saved.Chats) != 3 || saved.Active != active || len(readPaneSession("different").Chats) != 0 {
		t.Fatal(saved)
	}
	saved.Chats[2] = "missing"
	if !writeJSON(saved.path, saved) {
		t.Fatal("write session")
	}
	b := &paneStore{Backend: m.b, loads: map[string]int{}}
	if err := b.MarkUnread(context.Background(), active); err != nil {
		t.Fatal(err)
	}
	restored := New(b, m.s)
	t.Cleanup(restored.Cleanup)
	restored.hinted = true
	resize(restored, 120, 36)
	execute(restored, restored.Init())
	if len(restored.panes) != 2 || restored.activePane != 1 || restored.chat.JID != active || restored.panes[0].chat.JID != first || restored.panes[0].input != "local draft" || len(b.reads) != 0 {
		t.Fatal("restore", restored.activePane, len(restored.panes), b.reads)
	}
	checkFrame(t, restored)
	press(restored, tea.KeyCtrlW)
	restored.saveSession()
	if len(readPaneSession(st.LinkedJID).Chats) != 0 {
		t.Fatal("closed panes persisted")
	}
}

func TestSplitComposerAndWheel(t *testing.T) {
	m := splitDemo(t, "en")
	resize(m, 120, 36)
	first := m.pane
	execute(m, typeText(m, "@den"))
	if len(m.matches.items) == 0 {
		t.Fatal("missing group members")
	}
	execute(m, splitChat(m, m.filtered[1]))
	second := m.pane
	press(m, tea.KeyCtrlE)
	typeText(m, "fire")
	press(m, tea.KeyEnter)
	if m.input != "🔥" || first.input != "@den" {
		t.Fatal("emoji", m.input, first.input)
	}
	path := filepath.Join(t.TempDir(), "demo.txt")
	if err := os.WriteFile(path, []byte("demo"), 0600); err != nil {
		t.Fatal(err)
	}
	m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path), Paste: true})
	before := first.offset
	m.Update(tea.MouseMsg{X: first.l.view.x + 1, Y: first.l.view.y + 2, Button: tea.MouseButtonWheelUp})
	if m.pane != second || first.offset != before-3 || len(m.files) != 1 {
		t.Fatal("wheel or file", first.offset, before, len(m.files))
	}
	paneAlt(m, tea.KeyLeft)
	press(m, tea.KeyTab)
	if len(m.tags) != 1 || len(m.files) != 0 || second.input != "🔥" || len(second.files) != 1 {
		t.Fatal("mention or attachment leaked")
	}
	checkFrame(t, m)
	paneAlt(m, tea.KeyRight)
	press(m, tea.KeyEsc)
	press(m, tea.KeyEsc)
	execute(m, press(m, tea.KeyUp))
	if m.listChat().JID != first.chat.JID {
		t.Fatal("existing list row")
	}
	execute(m, typeText(m, "|"))
	if len(m.panes) != 2 || m.pane != first || len(m.tags) != 1 || m.offset != before-3 {
		t.Fatal("existing chat was replaced")
	}
}
