package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func TestFocusAndEditor(t *testing.T) {
	m, f := create(t, 10)
	resize(m, 60, 18)
	if m.l.chat.w != 0 {
		t.Fatal("list is not full width")
	}
	press(m, tea.KeyEnter)
	if m.l.side.w != 0 || m.focus != box {
		t.Fatal("chat is not full width")
	}
	typeText(m, "ok👨‍👩‍👧‍👦")
	press(m, tea.KeyBackspace)
	if m.input != "ok" {
		t.Fatalf("split grapheme %q", m.input)
	}
	press(m, tea.KeyCtrlJ)
	typeText(m, "ikinci")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	typeText(m, "üçüncü")
	press(m, tea.KeyUp)
	if m.input != "ok\nikinci\nüçüncü" || m.focus != box || m.cursor != len("ok\nikinci") {
		t.Fatal(m.input, m.cursor)
	}
	typeText(m, strings.Repeat("\nsatır", 11))
	checkFrame(t, m)
	if m.l.box.h != 6 {
		t.Fatal("wrong input height", m.l.box.h)
	}
	press(m, tea.KeyEscape)
	if m.focus != list || m.opened {
		t.Fatal("Esc should return to list")
	}
	press(m, tea.KeyDown)
	press(m, tea.KeyEnter)
	if m.input != "" {
		t.Fatal("draft leaked across chats")
	}
	press(m, tea.KeyEscape)
	press(m, tea.KeyUp)
	press(m, tea.KeyEnter)
	if m.input == "" || len(f.texts) > 0 {
		t.Fatal("draft lost")
	}
}
func TestDetailAndQuote(t *testing.T) {
	m, f := create(t, 12)
	m.chat.Kind = "group"
	m.chats[0].Kind = "group"
	f.rows[11].Quote = &wacli.Quote{ID: "id2", Sender: "Ali", Text: "Selam"}
	f.rows[11].Reactions = []wacli.Reaction{{Sender: "A", Emoji: "❤️"}, {Sender: "B", Emoji: "❤️"}}
	m.accept(f.rows, page)
	execute(m, press(m, tea.KeyEnter))
	var chip hit
	for _, a := range m.canvasHits() {
		if a.action == "details" {
			chip = a
		}
	}
	if chip.id != "id11" {
		t.Fatal("missing chip")
	}
	cmd := click(m, chip.x, chip.y)
	execute(m, press(m, tea.KeyUp))
	execute(m, cmd)
	if m.detail.MsgID != "id10" || !strings.Contains(checkFrame(t, m), "Okuyan id10") {
		t.Fatal("stale detail")
	}
	execute(m, press(m, tea.KeyDown))
	if !strings.Contains(checkFrame(t, m), "❤️ 2") {
		t.Fatal("missing aggregation")
	}
	typeText(m, "q")
	if m.selected != "id2" || m.flash != "id2" || !m.visible(m.blocks[2]) {
		t.Fatal("jump failed")
	}
	press(m, tea.KeyEsc)
	if m.details || m.focus != selection {
		t.Fatal("detail should close first")
	}
	press(m, tea.KeyEsc)
	if m.focus != box {
		t.Fatal("should return to editor")
	}
}
func TestMenuAndDoubleClick(t *testing.T) {
	m, _ := create(t, 5)
	press(m, tea.KeyEnter)
	m.View()
	for _, a := range m.canvas.hits {
		if a.action != "message" || a.id != "id4" {
			continue
		}
		x, y := a.right()-1, a.end()-1
		m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonRight})
		if m.popup.kind != "menu" {
			t.Fatal("menu")
		}
		checkFrame(t, m)
		press(m, tea.KeyEsc)
		typeText(m, "d")
		if len(m.popup.items) != 3 || m.popup.items[m.popup.pos].label != "Vazgeç" {
			t.Fatal("delete must default to cancel")
		}
		if cmd := press(m, tea.KeyEnter); cmd != nil || m.popup.kind != "" {
			t.Fatal("unexpected delete")
		}
		click(m, x, y)
		click(m, x, y)
		if m.reply.ID != "id4" || m.focus != box {
			t.Fatal("double click reply")
		}
		return
	}
	t.Fatal("missing bubble")
}

type reactionSpy struct {
	*fake
	reactions []string
}

func (f *reactionSpy) SendReaction(_ context.Context, _, _, _, emoji string) error {
	f.reactions = append(f.reactions, emoji)
	return nil
}
func TestToggleReaction(t *testing.T) {
	m, f := create(t, 3)
	b := &reactionSpy{fake: f}
	m.b = b
	f.rows[2].Reactions = []wacli.Reaction{{Emoji: "❤", FromMe: true}}
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	typeText(m, "x")
	if !m.popup.items[1].chosen {
		t.Fatal("own reaction not highlighted")
	}
	execute(m, typeText(m, "2"))
	typeText(m, "x")
	execute(m, typeText(m, "7"))
	if !slices.Equal(b.reactions, []string{"", "🔥"}) {
		t.Fatal(b.reactions)
	}
}

type downloadSpy struct {
	*fake
	attempts int
}

func (b *downloadSpy) DownloadMedia(context.Context, string, string) (string, error) {
	b.attempts++
	if b.attempts == 1 {
		return "", errors.New("çevrimdışı")
	}
	return "demo.pdf", nil
}
func TestFailedDownloadSurvivesRefresh(t *testing.T) {
	m, f := create(t, 1)
	b := &downloadSpy{fake: f}
	m.b = b
	v := &f.rows[0]
	v.MediaType = "document"
	v.Filename = "rapor.pdf"
	v.Text = ""
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	m.s.Motion = settings.MotionMedium
	batch := press(m, tea.KeyEnter)().(tea.BatchMsg)
	m.Update(batch[0]())
	v.Edited = true
	m.accept(f.rows, page)
	m.Update(change(nil))
	if !strings.Contains(checkFrame(t, m), "İndirilemedi") {
		t.Fatal("missing download error")
	}
	execute(m, press(m, tea.KeyEnter))
	if m.path(*v) != "demo.pdf" || b.attempts != 2 || !strings.Contains(checkFrame(t, m), "Aç") {
		t.Fatal("retry failed")
	}
}
func TestSettings(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	path, err := settings.Path()
	rel, relErr := filepath.Rel(dir, path)
	if err != nil || relErr != nil || !filepath.IsLocal(rel) {
		t.Skip("no isolated settings path")
	}
	m, _ := create(t, 5)
	if settings.Default().Motion != settings.MotionMedium || !m.s.Avatars {
		t.Fatal("new settings should default to enabled")
	}
	m.s.Motion = settings.MotionMedium
	execute(m, press(m, tea.KeyF2))
	execute(m, press(m, tea.KeySpace))
	if m.s.ReadReceipts || m.popup.kind != "settings" {
		t.Fatal("space failed")
	}
	press(m, tea.KeyEnd)
	press(m, tea.KeyUp)
	execute(m, press(m, tea.KeyEnter))
	if m.t.base != "#000000" {
		t.Fatal("theme not applied")
	}
	for _, a := range m.canvasHits() {
		if a.action == "option" && m.popup.items[a.index].label == "Tema" {
			execute(m, click(m, a.x, a.y))
			break
		}
	}
	for _, label := range []string{"Profil fotoğrafları", "Animasyonlar", "Animasyonlar"} {
		for _, h := range m.canvasHits() {
			if h.action == "option" && m.popup.items[h.index].label == label {
				execute(m, click(m, h.x, h.y))
				break
			}
		}
	}
	saved := settings.Load()
	if saved.Avatars || saved.Motion != settings.MotionOff || m.ticking {
		t.Fatal("settings were not disabled")
	}
	if saved != m.s || saved.Theme != "acik" || saved.ReadReceipts {
		t.Fatal(saved)
	}
	checkFrame(t, m)
}
func TestDownloadLimit(t *testing.T) {
	m, f := create(t, 30)
	for i := range f.rows {
		f.rows[i].MediaType = "image"
		f.rows[i].Text = ""
	}
	m.accept(f.rows, page)
	m.s.AutoPhotos = true
	m.Update(change(nil))
	if len(m.downloads) != 2 || m.inFlight != 2 {
		t.Fatal("auto download limit")
	}
	for k := range m.downloads {
		if !m.visible(m.blocks[m.index(k.id)]) {
			t.Fatal("offscreen download", k)
		}
	}
	id := "id29"
	m.selectID(id, 0)
	m.act("enter")
	if len(m.wait) != 1 || m.inFlight != 2 {
		t.Fatal("manual download not queued")
	}
}
func TestEventCoalescingAndIdle(t *testing.T) {
	m, f := create(t, 3)
	checkFrame(t, m)
	s := m.canvas
	var batch []tea.Cmd
	for range 35 {
		_, cmd := m.Update(wacli.SyncEvent{Type: wacli.EventChanged})
		if cmd != nil {
			batch = append(batch, cmd)
		}
	}
	if len(batch) != 1 {
		t.Fatalf("got %d refresh timers", len(batch))
	}
	execute(m, batch[0])
	if f.loads != 2 || f.lists != 2 || s != m.canvas || m.ticking {
		t.Fatal("unexpected redraw or load", f.loads, f.lists)
	}
}
func TestDayAndGroup(t *testing.T) {
	now := time.Date(2026, 12, 17, 1, 2, 0, 0, time.Local)
	if got := day(now.AddDate(0, 0, -3), now, false); got != "14 Aralık Pazartesi" {
		t.Fatal(got)
	}
	m, f := create(t, 3)
	m.chat.Kind = "group"
	for i := range f.rows {
		v := &f.rows[i]
		v.FromMe = false
		v.SenderName = "Deniz"
		v.SenderJID = "d"
		v.Timestamp = now.Add(time.Duration(i*i*2) * time.Minute)
	}
	m.accept(f.rows, page)
	m.Update(change(nil))
	if !m.blocks[0].b.group || m.blocks[1].b.group || !m.blocks[2].b.group {
		t.Fatal("wrong message grouping")
	}
}
func TestWidthStress(t *testing.T) {
	m, f := create(t, 9)
	long := strings.Repeat("🇹🇷👨‍👩‍👧‍👦é😄", 18)
	m.chat.Name = long
	for i := range f.rows {
		v := &f.rows[i]
		v.Text = long + fmt.Sprint(i)
		v.SenderName = long
		v.Reactions = []wacli.Reaction{{Emoji: "😊"}}
	}
	m.chat.Kind = "group"
	m.accept(f.rows, page)
	m.setFocus(box)
	m.setInput("Selam " + long)
	for _, w := range []int{20, 44, 60, 75, 76, 77, 80, 119, 120, 150, 200} {
		for _, h := range []int{12, 18, 24, 30, 36, 60} {
			resize(m, w, h)
			checkFrame(t, m)
			press(m, tea.KeyF1)
			checkFrame(t, m)
			press(m, tea.KeyEsc)
		}
	}
}
