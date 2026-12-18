package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type fake struct {
	wacli.Backend
	chats        []wacli.Chat
	rows         []wacli.Message
	reads        []string
	files        []wacli.OutgoingFile
	texts        []string
	lists, loads int
}

func (f *fake) ProfilePicture(context.Context, string, bool) (string, error) { return "", nil }
func (f *fake) ChatInfo(_ context.Context, jid, kind string) (wacli.ChatInfo, error) {
	return wacli.ChatInfo{JID: jid, Kind: kind}, nil
}
func (f *fake) Close() error { return nil }
func (f *fake) StartSync(context.Context) (<-chan wacli.SyncEvent, error) {
	ch := make(chan wacli.SyncEvent)
	close(ch)
	return ch, nil
}
func (f *fake) CheckStatus(context.Context) (wacli.Status, error) {
	return wacli.Status{Authenticated: true}, nil
}
func (f *fake) ListChats(context.Context, int) ([]wacli.Chat, error) { f.lists++; return f.chats, nil }
func (f *fake) ListMessages(context.Context, string, int) ([]wacli.Message, error) {
	f.loads++
	return f.rows, nil
}
func (f *fake) SubscribePresence(context.Context, string) error { return nil }
func (f *fake) MarkRead(_ context.Context, j string, r bool) error {
	f.reads = append(f.reads, fmt.Sprint(j, " ", r))
	for i, c := range f.chats {
		if c.JID == j {
			f.chats[i].UnreadCount = 0
			f.chats[i].Unread = false
		}
	}
	return nil
}
func (f *fake) SendFile(_ context.Context, v wacli.OutgoingFile) error {
	f.files = append(f.files, v)
	return nil
}
func (f *fake) SendText(_ context.Context, to, s, id, sender string, _ []string) error {
	f.texts = append(f.texts, s)
	if s == "bad" {
		return errors.New("çevrimdışı")
	}
	return nil
}
func (f *fake) MessageDetail(_ context.Context, jid, id string) (wacli.Detail, error) {
	return wacli.Detail{MsgID: id, ReadBy: []wacli.Receipt{{Name: "Okuyan " + id}}}, nil
}
func execute(m *Model, cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	msg := cmd()
	if batch, ok := msg.(tea.BatchMsg); ok {
		for _, c := range batch {
			execute(m, c)
		}
		return
	}
	_, more := m.Update(msg)
	execute(m, more)
}
func press(m *Model, k tea.KeyType) tea.Cmd { _, cmd := m.Update(tea.KeyMsg{Type: k}); return cmd }
func typeText(m *Model, v string) tea.Cmd {
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(v)})
	return cmd
}
func click(m *Model, x, y int) tea.Cmd {
	_, cmd := m.Update(tea.MouseMsg{Button: tea.MouseButtonLeft, X: x, Y: y})
	return cmd
}
func resize(m *Model, w, h int) { m.Update(tea.WindowSizeMsg{Width: w, Height: h}) }
func checkFrame(t *testing.T, m *Model) string {
	t.Helper()
	plain := ansi.Strip(m.View())
	rows := strings.Split(plain, "\n")
	if len(rows) != m.h {
		t.Fatalf("height %d != %d", len(rows), m.h)
	}
	for i, s := range rows {
		if width(s) != m.w {
			t.Fatalf("row %d width %d != %d: %q", i, width(s), m.w, s)
		}
	}
	return plain
}
func create(t testing.TB, n int) (*Model, *fake) {
	t.Helper()
	isolateConfig(t)
	f := &fake{chats: []wacli.Chat{
		{JID: "one", Kind: "dm", Name: "Bir", Unread: true, UnreadCount: 1},
		{JID: "two", Kind: "dm", Name: "İki", Unread: true, UnreadCount: 3},
	}}
	y, mo, d := time.Now().Date()
	base := time.Date(y, mo, d-1, 12, 0, 0, 0, time.Local)
	for i := 0; i < n; i++ {
		f.rows = append(f.rows, wacli.Message{ID: fmt.Sprintf("id%d", i), Text: fmt.Sprintf("Satır %d", i), FromMe: i%2 == 0, Timestamp: base.Add(time.Duration(i-n) * time.Minute)})
	}
	s := settings.Default()
	s.Motion = settings.MotionOff
	s.AutoPhotos = false
	s.TypingStatus = false
	s.Notify = false
	m := New(f, s)
	m.hinted = true
	t.Cleanup(m.Cleanup)
	resize(m, 120, 36)
	execute(m, m.Init())
	return m, f
}
func TestReadGate(t *testing.T) {
	for _, r := range []bool{false, true} {
		m, f := create(t, 12)
		m.s.ReadReceipts = r
		execute(m, press(m, tea.KeyDown))
		execute(m, press(m, tea.KeyUp))
		execute(m, press(m, tea.KeyDown))
		if len(f.reads) > 0 {
			t.Fatalf("preview sent read %v", f.reads)
		}
		execute(m, press(m, tea.KeyEnter))
		if fmt.Sprint(f.reads) != fmt.Sprintf("[two %t]", r) {
			t.Fatal(f.reads)
		}
		m.Update(tea.BlurMsg{})
		f.chats[1].UnreadCount = 2
		m.loadChats()
		_, cmd := m.Update(change(nil))
		execute(m, cmd)
		if len(f.reads) != 1 {
			t.Fatal("blur sent read")
		}
		_, cmd = m.Update(tea.FocusMsg{})
		execute(m, cmd)
		if len(f.reads) != 2 {
			t.Fatal("focus did not send read")
		}
		_, cmd = m.Update(tea.FocusMsg{})
		execute(m, cmd)
		if len(f.reads) != 2 {
			t.Fatal("duplicate read")
		}
	}
}
func TestReadClickAndQuickSwitch(t *testing.T) {
	m, f := create(t, 1)
	checkFrame(t, m)
	execute(m, click(m, 4, m.l.listY))
	press(m, tea.KeyCtrlK)
	typeText(m, "İki")
	execute(m, press(m, tea.KeyEnter))
	if fmt.Sprint(f.reads) != "[one true two true]" {
		t.Fatal(f.reads)
	}
}
func TestClickEveryVisibleRow(t *testing.T) {
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
		m, _ := create(t, 23)
		press(m, tea.KeyEnter)
		resize(m, size[0], size[1])
		press(m, tea.KeyUp)
		m.scroll(-4)
		m.Update(change(nil))
		checkFrame(t, m)
		hits := m.canvas.hits
		count := 0
		for _, h := range hits {
			if h.action != "message" {
				continue
			}
			for y := h.y; y < h.end(); y++ {
				click(m, h.x+h.w/2, y)
				checkFrame(t, m)
				if m.selected != h.id {
					t.Fatalf("%v (%d,%d) got %s want %s", size, h.x, y, m.selected, h.id)
				}
				count++
			}
		}
		if count < 5 {
			t.Fatalf("too few rows %d", count)
		}
	}
}
func TestOnlyScrollAtEdge(t *testing.T) {
	m, _ := create(t, 70)
	press(m, tea.KeyEnter)
	start := m.offset
	press(m, tea.KeyUp)
	if m.offset != start {
		t.Fatal("first selection moved the chat")
	}
	for i := len(m.blocks) - 2; i > 0; i-- {
		b := m.blocks[i]
		press(m, tea.KeyUp)
		if b.top < start {
			if m.offset != b.top {
				t.Fatalf("edge: %d != %d", m.offset, b.top)
			}
			break
		}
		if start != m.offset {
			t.Fatalf("moved at %d: %d != %d", i, m.offset, start)
		}
	}
	before, id := m.offset, m.selected
	m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelUp, X: 60, Y: 8})
	if m.offset != before-3 || m.selected != id || m.focus != selection {
		t.Fatal("wheel lost focus or selection")
	}
}
func TestLongMessage(t *testing.T) {
	m, f := create(t, 3)
	f.rows[1].Text = strings.Repeat("uzun mesaj\n", 80)
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	press(m, tea.KeyUp)
	for i := 0; i < 15; i++ {
		start := m.offset
		press(m, tea.KeyUp)
		if m.selected != "id1" || m.offset != start-1 {
			t.Fatal(m.offset, start, m.selected)
		}
	}
}
func TestRefreshAnchor(t *testing.T) {
	m, f := create(t, 60)
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	press(m, tea.KeyPgUp)
	id := m.selected
	first := m.blocks[m.firstVisible()]
	delta := m.offset - first.top
	rows := append([]wacli.Message{{ID: "old", Text: "eski"}}, f.rows...)
	rows = append(rows, wacli.Message{ID: "new", Text: "yeni", Timestamp: time.Now()})
	m.accept(rows, page)
	m.Update(change(nil))
	top := m.blocks[m.firstVisible()]
	if m.selected != id || top.id != first.id || m.offset-top.top != delta || m.newCount != 1 {
		t.Fatal(m.selected, top.id, m.newCount)
	}
	if !strings.Contains(checkFrame(t, m), "1 yeni mesaj") {
		t.Fatal("no new message indicator")
	}
}
func TestInputEscapeSequences(t *testing.T) {
	m, f := create(t, 1)
	s := "\x1b[2J\x1b[H\x1b]52;c;Zm9v\x07\x1b[31mMerhaba\x1b[0m\r\x00\u009b\u202e"
	if clean(s) != "Merhaba" {
		t.Fatalf("clean %q", clean(s))
	}
	f.rows[0].Text = s + strings.Repeat("👨‍👩‍👧‍👦🇹🇷", 30)
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	checkFrame(t, m)
	if strings.Contains(m.View(), "\x1b[2J") || strings.Contains(m.View(), "\x1b]52") {
		t.Fatal("ANSI leaked")
	}
}
func TestAttachWaitsForEnter(t *testing.T) {
	m, f := create(t, 1)
	execute(m, press(m, tea.KeyEnter))
	path := filepath.Join(t.TempDir(), "bir ek.txt")
	if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(path), Paste: true})
	execute(m, cmd)
	execute(m, typeText(m, "Açıklama"))
	if len(m.files) != 1 || len(f.files) != 0 {
		t.Fatal("early send")
	}
	execute(m, press(m, tea.KeyEnter))
	if len(f.files) != 1 || f.files[0].Caption != "Açıklama" || f.files[0].Path != path {
		t.Fatal(f.files)
	}
	typeText(m, "/dosya \""+path+"\" yeni")
	execute(m, press(m, tea.KeyEnter))
	if len(f.files) != 1 || len(m.files) != 1 || m.input != "yeni" {
		t.Fatal("slash sent file too soon")
	}
}
func TestSendQueueFailure(t *testing.T) {
	m, f := create(t, 2)
	execute(m, press(m, tea.KeyEnter))
	typeText(m, "bad")
	cmd := press(m, tea.KeyEnter)
	typeText(m, "good")
	other := press(m, tea.KeyEnter)
	if other != nil || len(m.pending["one"]) != 2 {
		t.Fatal("parallel send")
	}
	_, next := m.Update(cmd())
	if m.messages[2].Tick != wacli.TickFailed || m.messages[2].Text != "bad" {
		t.Fatal("failed text lost")
	}
	batch := next().(tea.BatchMsg)
	_ = batch[len(batch)-1]()
	if fmt.Sprint(f.texts) != "[bad good]" {
		t.Fatal(f.texts)
	}
}
func TestSingleFlight(t *testing.T) {
	m, f := create(t, 2)
	for range 20 {
		m.refresh()
	}
	_, cmd := m.Update(change(nil))
	execute(m, cmd)
	if f.lists != 3 || f.loads != 3 {
		t.Fatal(f.lists, f.loads)
	}
}
func BenchmarkMove500(b *testing.B) {
	m, _ := create(b, 500)
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%2 == 0 {
			press(m, tea.KeyUp)
		} else {
			press(m, tea.KeyDown)
		}
		m.View()
	}
}
