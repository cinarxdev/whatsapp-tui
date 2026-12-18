package tui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/cinarxdev/whatsapp-tui/internal/media"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

type historySpy struct {
	*fake
	added  int
	calls  int
	budget time.Duration
}

func (b *historySpy) ChatInfo(context.Context, string, string) (wacli.ChatInfo, error) {
	return wacli.ChatInfo{Messages: len(b.rows)}, nil
}
func (b *historySpy) BackfillHistory(ctx context.Context, jid string, n int) error {
	deadline, _ := ctx.Deadline()
	b.budget = time.Until(deadline)
	b.calls++
	for i := 0; i < b.added; i++ {
		b.rows = append([]wacli.Message{{ID: fmt.Sprint("older", i), ChatJID: jid}}, b.rows...)
	}
	return nil
}
func TestHistoryResult(t *testing.T) {
	for _, n := range []int{0, 7} {
		m, f := create(t, 20)
		b := &historySpy{fake: f, added: n}
		m.b = b
		advance := controlledClock(m)
		m.s.ShowHints = false
		m.chatAction("history")
		m.chatAction("history")
		_, cmd := m.Update(change(nil))
		if !m.ticking || !strings.Contains(checkFrame(t, m), "⠋ Eski mesajlar telefondan isteniyor…") {
			t.Fatal("loading status missing")
		}
		jobs := cmd().(tea.BatchMsg)
		m.Update(jobs[0]())
		m.Update(jobs[1]())
		advance(150)
		if m.ticking || m.backfilling || b.calls != 1 || b.budget < time.Minute {
			t.Fatal("backfill deadline or duplicate", b.calls, b.budget)
		}
		want := "Telefonda daha eski mesaj yok"
		if n > 0 {
			want = "7 eski mesaj alındı"
		}
		if !strings.Contains(checkFrame(t, m), want) {
			t.Fatal(m.toast)
		}
	}
}

func TestClusterCursor(t *testing.T) {
	for _, v := range []string{"❤️", "👩‍💻", "🇹🇷", "é", "猫"} {
		s := newScreen(30, 1, "#101413")
		s.put(3, 0, "a"+v+"son", "#FFFFFF", "#101413", false)
		line := s.String()
		want := fmt.Sprintf("\x1b[%dX\x1b[5G%s\x1b[%dGson", width(v), v, 5+width(v))
		if !strings.Contains(line, want) || width(line) != 30 || width(ansi.Strip(line)) != 30 {
			t.Fatalf("cursor around %q: %q", v, line)
		}
	}
}
func TestGroupedHits(t *testing.T) {
	m, f := create(t, 6)
	for i := range f.rows {
		f.rows[i].FromMe = i >= 3
	}
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	for i, b := range m.blocks {
		h := 2
		if i%3 == 0 {
			h = 3
		}
		if b.end-b.top != h {
			t.Fatalf("height %d for %d", b.end-b.top, i)
		}
		for y := b.top; y < b.end; y++ {
			sy := m.l.view.y + y - m.offset
			x := m.l.view.x + 3
			if i >= 3 {
				x = m.l.view.right() - 4
			}
			click(m, x, sy)
			if m.selected != b.id {
				t.Fatalf("row %d got %s want %s", sy, m.selected, b.id)
			}
		}
	}
}

func TestAdaptiveDetails(t *testing.T) {
	m, f := create(t, 2)
	f.rows[1].Timestamp = time.Date(2026, 12, 14, 10, 35, 0, 0, time.Local)
	m.accept(f.rows, page)
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	execute(m, typeText(m, "i"))
	frame := checkFrame(t, m)
	if !strings.Contains(frame, "Henüz tepki yok") || !strings.Contains(frame, "14 Aralık 2026 Pazartesi  10:35") || m.l.strip.h != 3 {
		t.Fatal(frame)
	}
	for _, bad := range []string{"q alıntıya git", "Görüldü", "İletildi", "Okuyan"} {
		if strings.Contains(frame, bad) {
			t.Fatalf("unexpected %s", bad)
		}
	}
	press(m, tea.KeyUp)
	if m.l.strip.h != 2 || !strings.Contains(checkFrame(t, m), "Henüz görülmedi") {
		t.Fatal("unexpected empty receipt state")
	}
	m.detail.ReadBy = []wacli.Receipt{{Name: "Gizli", At: f.rows[1].Timestamp}}
	m.Update(change(nil))
	frame = checkFrame(t, m)
	if strings.Contains(frame, "Gizli") || !strings.Contains(frame, "Görüldü    10:35") {
		t.Fatal(frame)
	}
}

func TestCompactReceipts(t *testing.T) {
	m, _ := create(t, 1)
	resize(m, 80, 24)
	m.chat.Kind = "group"
	m.setFocus(selection)
	at := time.Now()
	m.detail = wacli.Detail{ReadBy: []wacli.Receipt{{Name: "Deniz Aksoy", At: at}, {Name: "Ece Yıldız", At: at}}}
	lines := m.detailLines()
	if len(lines) != 1 || width(lines[0]) > m.l.chat.w-4 {
		t.Fatal(lines)
	}
}

func TestStableAudioAndInlineStamp(t *testing.T) {
	m, f := create(t, 1)
	v := f.rows[0]
	v.Text = ""
	v.MediaType = "audio"
	v.FromMe = false
	v.LocalPath = "demo.wav"
	var sizes []int
	for _, stage := range []string{"Sesli mesaj", "İndiriliyor…", "Açılıyor…", "0:24"} {
		m.starting = ref{}
		m.downloads[m.keyOf(v)] = &download{busy: stage == "İndiriliyor…"}
		if stage == "Açılıyor…" {
			m.starting = m.keyOf(v)
		}
		if stage == "0:24" {
			m.audio[v.LocalPath] = media.AudioInfo{Duration: 24 * time.Second, Wave: []float64{.75, 1, .2}}
		}
		delete(m.cache, v.ID)
		b := m.bubbleFor(v, true)
		if len(b.rows) != 1 {
			t.Fatalf("stamp wrapped on %s", stage)
		}
		var line string
		for _, p := range b.rows[0].parts {
			line += p.value
		}
		if !strings.Contains(line, stage) || stage == "Sesli mesaj" && !strings.Contains(line, "▁▁") {
			t.Fatal(line)
		}
		sizes = append(sizes, b.w)
		if b.w != sizes[0] {
			t.Fatal(sizes)
		}
	}
	for _, action := range []string{"play", "document", "vote", "media"} {
		b := &bubble{limit: 48}
		b.line("Kısa", m.t.text, action, false)
		b.stamp(v, m.t)
		if len(b.rows) != 1 {
			t.Fatal(action)
		}
	}
}

func TestPaletteAndTabs(t *testing.T) {
	m, _ := create(t, 4)
	for i := 0; i < 23; i++ {
		m.chats = append(m.chats, wacli.Chat{JID: fmt.Sprint(i), Name: fmt.Sprintf("Sohbet %02d", i), Kind: "group", LastTS: time.Unix(int64(i), 0), UnreadCount: 4})
	}
	for _, w := range []int{80, 120, 200} {
		resize(m, w, 24)
		frame := checkFrame(t, m)
		if !strings.Contains(frame, "  Tümü (96)  ") || !strings.Contains(frame, "  F2 Ayarlar   F1 Yardım") {
			t.Fatal(frame)
		}
		if w < 200 {
			if !strings.Contains(frame, "Tümü (96)  Diğer (96)") {
				t.Fatal(frame)
			}
			click(m, 15, 0)
			if m.popup.kind != "menu" || len(m.popup.items) != 4 || m.popup.items[1].label != "Gruplar" || m.popup.items[3].label != "Arşiv" {
				t.Fatal("missing overflow menu")
			}
			press(m, tea.KeyEsc)
		}
		press(m, tea.KeyCtrlK)
		opts := m.popup.options()
		if len(opts) != 14 || opts[0].label != "Sohbet 22" || opts[5].label != "Sohbet 17" || opts[6].right != "Ctrl+F" {
			t.Fatal(opts)
		}
		if w == 80 {
			t.Log("\n" + checkFrame(t, m))
		}
		typeText(m, "Sohbet")
		count := 0
		for _, a := range m.canvasHits() {
			if a.action == "option" {
				count++
			}
		}
		if count != 14 || len(m.popup.options()) < 23 {
			t.Fatal(count)
		}
		m.popup.query = "yanıtla"
		if len(m.popup.options()) != 0 {
			t.Fatal("message command outside selection")
		}
		press(m, tea.KeyEsc)
		press(m, tea.KeyF2)
		if w == 80 {
			t.Log("\n" + checkFrame(t, m))
		}
		press(m, tea.KeyEsc)
	}
	press(m, tea.KeyEnter)
	press(m, tea.KeyUp)
	press(m, tea.KeyCtrlK)
	typeText(m, "yanıtla")
	if opts := m.popup.options(); len(opts) != 1 || opts[0].label != "Mesajı yanıtla" || opts[0].right != "y" {
		t.Fatal(opts)
	}
}

func TestInitialHintAndTitle(t *testing.T) {
	isolateConfig(t)
	b := &fake{}
	m := New(b, settings.Default())
	t.Cleanup(m.Cleanup)
	resize(m, 80, 24)
	m.Update(m.Init()())
	if m.title != "WhatsApp" || !strings.Contains(checkFrame(t, m), "Mesaja sağ tıkla ya da ↑ ile seç. Her şey Ctrl+K'de.") {
		t.Fatal(m.title, m.View())
	}
	m.Update(m.Init()())
	if m.toast != "" {
		t.Fatal("intro repeated")
	}
	m, _ = create(t, 1)
	if m.title != "(4) WhatsApp" {
		t.Fatal(m.title)
	}
	execute(m, press(m, tea.KeyEnter))
	if m.title != "(3) WhatsApp" {
		t.Fatal(m.title)
	}
}
