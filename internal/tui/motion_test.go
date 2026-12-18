package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func controlledClock(m *Model) func(int) {
	now := time.Now().Truncate(time.Second)
	m.clock = func() time.Time { return now }
	m.s.Motion = settings.MotionMedium
	return func(ms int) {
		now = now.Add(time.Duration(ms) * time.Millisecond)
		m.Update(change(nil))
	}
}

func TestMotionFinalFrame(t *testing.T) {
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
		m, f := create(t, 3)
		resize(m, size[0], size[1])
		advance := controlledClock(m)
		press(m, tea.KeyEnter)
		opening := m.View()
		if !m.ticking {
			t.Fatal("missing fade")
		}
		advance(65)
		checkFrame(t, m)
		if p := m.progress("open", ""); p <= 0 || p >= 1 || m.View() == opening {
			t.Fatal("missing intermediate chat fade", p)
		}
		advance(115)
		if m.View() == opening || m.ticking {
			t.Fatal("fade did not settle")
		}
		typeText(m, "yeni")
		if m.ticking {
			t.Fatal("typing")
		}
		press(m, tea.KeyEnter)
		first := checkFrame(t, m)
		if !strings.Contains(strings.Split(first, "\n")[m.l.box.y], "yeni") || m.input != "" {
			t.Fatal(first)
		}
		advance(32)
		if m.bubbleShift(3) <= 0 {
			t.Fatal("no transition")
		}
		f.store("server", "yeni")
		m.accept(f.rows, page)
		advance(0)
		if m.progress("send", "server") >= 1 || shown(m, "yeni") != 1 {
			t.Fatal("lost transition on settle")
		}
		checkFrame(t, m)
		for _, ms := range []int{34, 34, 34, 34, 34, 34, 96} {
			advance(ms)
			checkFrame(t, m)
		}
		if m.bubbleShift(3) != 0 || m.clearing != "" {
			t.Fatal("send did not reach its final position")
		}
		if m.ticking || len(m.effects) != 0 {
			t.Fatal("timer survived send")
		}
		settled := m.View()
		m.s.Motion = settings.MotionOff
		advance(0)
		if m.View() != settled {
			t.Fatal("disabled send differs", size)
		}
		m.s.Motion = settings.MotionMedium
		cmd := press(m, tea.KeyF1)
		checkFrame(t, m)
		if !m.ticking || m.panelShift() != 1 || cmd == nil {
			t.Fatal("missing panel transition")
		}
		advance(180)
		checkFrame(t, m)
		settled = m.View()
		if m.ticking {
			t.Fatal("timer survived panel")
		}
		m.s.Motion = settings.MotionOff
		press(m, tea.KeyEsc)
		if press(m, tea.KeyF1) != nil {
			t.Fatal("unexpected command", m.effects)
		}
		if m.View() != settled {
			t.Fatal("disabled panel differs", size)
		}
	}
}
func TestMotionTickAndIncoming(t *testing.T) {
	m, f := create(t, 2)
	m.setFocus(box)
	advance := controlledClock(m)
	f.rows = append(f.rows, wacli.Message{ID: "new", Text: "merhaba", Timestamp: m.clock()})
	m.accept(f.rows, page)
	_, cmd := m.Update(change(nil))
	if !m.ticking || m.bubbleShift(2) != 1 || cmd == nil {
		t.Fatal("arrival")
	}
	first := m.View()
	advance(90)
	if m.bubbleShift(2) != 0 || first == m.View() {
		t.Fatal("no slide")
	}
	advance(90)
	if m.ticking {
		t.Fatal("idle")
	}
	f.rows[2].Reactions = []wacli.Reaction{{Emoji: "🔥", FromMe: true}}
	f.rows[0].Tick = wacli.TickRead
	m.accept(f.rows, page)
	_, cmd = m.Update(change(nil))
	if m.progress("chip:🔥", "new") != 0 || m.progress("tick", "id0") != 0 {
		t.Fatal(m.effects)
	}
	first = m.View()
	base := m.clock()
	m.clock = func() time.Time { return base.Add(300 * time.Millisecond) }
	_, more := m.Update(cmd())
	if more != nil || m.ticking || first == m.View() {
		t.Fatal("final timer")
	}
	settled := m.View()
	m.s.Motion = settings.MotionOff
	m.Update(change(nil))
	if m.View() != settled {
		t.Fatal("disabled incoming differs")
	}
}
func TestMotionIndicators(t *testing.T) {
	m, f := create(t, 2)
	advance := controlledClock(m)
	f.chats[0].UnreadCount++
	m.loadChats()
	_, load := m.Update(change(nil))
	m.Update(load())
	if !m.ticking || m.pulse("tab", "0") == m.t.green || m.pulse("badge", "one") == m.t.green {
		t.Fatal("no pulse")
	}
	advance(240)
	if m.ticking || m.pulse("badge", "one") != m.t.green {
		t.Fatal("pulse repeated")
	}
	m.Update(wacli.SyncEvent{Type: wacli.EventTyping, ChatJID: "one", Active: true})
	first := checkFrame(t, m)
	advance(75)
	if !m.ticking || strings.Count(first, "yazıyor") != 2 || first == checkFrame(t, m) {
		t.Fatal("typing wave")
	}
	resize(m, 80, 24)
	m.chat.Name = "Çok uzun grup adı ve uzun katılımcı adı"
	m.Update(wacli.SyncEvent{Type: wacli.EventTyping, ChatJID: "one", Sender: "Abdurrahman Cemalettin", Active: true})
	if strings.Count(checkFrame(t, m), "yazıyor ⠄")+strings.Count(checkFrame(t, m), "yazıyor ⠂") != 2 {
		t.Fatal(checkFrame(t, m))
	}
	m.Update(wacli.SyncEvent{Type: wacli.EventTyping, ChatJID: "one"})
	if m.ticking {
		t.Fatal("typing ended")
	}
	m.setFocus(box)
	typeText(m, "bekle")
	press(m, tea.KeyEnter)
	advance(300)
	first = checkFrame(t, m)
	advance(75)
	if !m.ticking || first == checkFrame(t, m) {
		t.Fatal("pending clock")
	}
	m.s.Motion = settings.MotionOff
	advance(0)
	if m.ticking || !strings.Contains(checkFrame(t, m), "◷") {
		t.Fatal("static pending")
	}
}
func TestLatestSlidesWithoutScrolling(t *testing.T) {
	m, f := create(t, 40)
	advance := controlledClock(m)
	m.setFocus(box)
	m.scroll(-8)
	offset := m.offset
	m.accept(append(f.rows, wacli.Message{ID: "later", Timestamp: m.clock(), Text: "son"}), page)
	latest := func() hit {
		for _, h := range m.canvasHits() {
			if h.action == "latest" {
				return h
			}
		}
		t.Fatal("missing latest")
		return hit{}
	}
	advance(0)
	start := latest()
	advance(180)
	end := latest()
	if m.offset != offset || end.x >= start.x || m.ticking {
		t.Fatal("unexpected slide", start, end)
	}
	click(m, end.x, end.y)
	if !m.follow || m.newCount != 0 || m.ticking {
		t.Fatal("latest click")
	}
}

func TestMotionLevels(t *testing.T) {
	m, _ := create(t, 3)
	m.backfilling = true
	m.presence[m.chat.JID] = status{typing: "typing"}
	m.messages[0].Tick = wacli.TickPending
	for _, kind := range []string{"send", "composer", "tick", "incoming", "open", "panel", "scroll"} {
		m.startEffect(kind, "", 200)
	}
	if _, cmd := m.Update(change(nil)); cmd != nil || m.ticking || len(m.effects) != 0 || m.looping() {
		t.Fatal("off scheduled a frame", m.effects)
	}
	m.backfilling = false
	clear(m.presence)
	m.messages[0].Tick = 0
	advance := controlledClock(m)
	for _, test := range []struct {
		level settings.MotionLevel
		ms    int
	}{
		{settings.MotionLow, 120}, {settings.MotionMedium, 200}, {settings.MotionHigh, 280},
	} {
		m.s.Motion = test.level
		m.startEffect("send", "a", 200)
		m.startEffect("open", "", 200)
		m.startEffect("scroll", "", 200)
		advance(0)
		if e := m.effects[effect{"send", "a"}]; e.duration != time.Duration(test.ms)*time.Millisecond {
			t.Fatal(test.level, e.duration)
		}
		if (m.progress("open", "") < 1) != (test.level != settings.MotionLow) || (m.progress("scroll", "") < 1) != (test.level == settings.MotionHigh) {
			t.Fatal(test.level, m.effects)
		}
		advance(test.ms)
		if m.ticking || len(m.effects) != 0 {
			t.Fatal("still ticking", test.level)
		}
	}
}

func TestMotionSettingLabels(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	for lang, labels := range map[string][]string{
		"en": {"Off", "Low", "Medium", "High", "Off"},
		"tr": {"Kapalı", "Düşük", "Orta", "Yüksek", "Kapalı"},
	} {
		m, _ := create(t, 3)
		i18n.Set(lang)
		press(m, tea.KeyF2)
		for i, item := range m.popup.items {
			if item.label == i18n.T("ui.motion") {
				m.popup.pos = i
			}
		}
		for i, want := range labels {
			if i > 0 {
				execute(m, press(m, tea.KeyEnter))
			}
			if got := m.popup.items[m.popup.pos].right; got != want {
				t.Fatalf("%s got %q, want %q", lang, got, want)
			}
			checkFrame(t, m)
		}
	}
}

func TestToastIdlesBetweenFades(t *testing.T) {
	m, _ := create(t, 2)
	advance := controlledClock(m)
	m.notify("notice", false)
	advance(45)
	if color := m.noticeColor(m.t.base); color == m.t.base || color == m.t.muted {
		t.Fatal("no fade in")
	}
	advance(100)
	if m.ticking || m.noticeColor(m.t.base) != m.t.muted {
		t.Fatal("toast kept the ticker running")
	}
	m.expireToast(m.toastSeq)
	advance(65)
	if color := m.noticeColor(m.t.base); color == m.t.base || color == m.t.muted {
		t.Fatal("no fade out")
	}
	m.notify("replacement", true)
	advance(200)
	if m.ticking || m.toast != "replacement" {
		t.Fatal("old fade removed the new toast")
	}
	m.expireToast(m.toastSeq)
	advance(160)
	if m.ticking || m.toast != "" {
		t.Fatal("toast did not clear")
	}
}

func TestSendRiseAndInterruption(t *testing.T) {
	m, _ := create(t, 1)
	advance := controlledClock(m)
	m.setFocus(box)
	typeText(m, "hi")
	press(m, tea.KeyEnter)
	start := m.bubbleShift(1)
	last, steps := start, 0
	for range 8 {
		advance(33)
		at := m.bubbleShift(1)
		if at > last || at < 0 {
			t.Fatal("unexpected rise", last, at)
		}
		if at < last {
			steps++
		}
		last = at
	}
	if steps <= 3 || last != 0 {
		t.Fatal("insufficient send frames", start, steps, last)
	}
	typeText(m, "again")
	press(m, tea.KeyEnter)
	advance(33)
	typeText(m, "next")
	if m.input != "next" || m.bubbleShift(2) != 0 {
		t.Fatal("new input blocked during send")
	}
}

func TestAnimatedNavigationFrames(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	for _, lang := range []string{"en", "tr"} {
		for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
			m, f := create(t, 40)
			i18n.Set(lang)
			resize(m, size[0], size[1])
			advance := controlledClock(m)
			m.s.Motion = settings.MotionHigh
			press(m, tea.KeyRight)
			advance(50)
			checkFrame(t, m)
			if !strings.Contains(m.View(), "\x1b[4m") {
				t.Fatal("tab underline missing", lang, size)
			}
			press(m, tea.KeyDown)
			advance(50)
			checkFrame(t, m)
			press(m, tea.KeyEnter)
			m.accept(f.rows, page)
			advance(60)
			mid := m.View()
			checkFrame(t, m)
			advance(200)
			if m.ticking || mid == m.View() || m.progress("open", "") != 1 || m.progress("header", "") != 1 {
				t.Fatal("chat did not settle", lang, size, m.effects)
			}
			for _, key := range []tea.KeyType{tea.KeyF1, tea.KeyF2, tea.KeyCtrlK, tea.KeyCtrlE} {
				press(m, key)
				advance(100)
				checkFrame(t, m)
				press(m, tea.KeyEsc)
				advance(40)
				checkFrame(t, m)
				if m.popup.kind != "" || m.closing.kind == "" {
					t.Fatal("popup did not release focus")
				}
				for _, h := range m.canvas.hits {
					if h.action == "option" {
						t.Fatal("closing popup retained hit targets")
					}
				}
				advance(150)
				if m.ticking || m.closing.kind != "" {
					t.Fatal("popup did not settle")
				}
			}
		}
	}
}

func TestHighScrollAndSelection(t *testing.T) {
	m, _ := create(t, 50)
	advance := controlledClock(m)
	m.s.Motion = settings.MotionHigh
	m.setFocus(box)
	m.scroll(-40)
	press(m, tea.KeyUp)
	advance(220)
	old := m.selected
	press(m, tea.KeyUp)
	advance(50)
	if old == m.selected || m.selectionStrength(old) <= 0 || m.selectionStrength(m.selected) >= 1 {
		t.Fatal("missing selection fade")
	}
	start := m.offset
	press(m, tea.KeyEnd)
	advance(70)
	if m.offset <= start || m.offset >= m.bottom() {
		t.Fatal("no intermediate scroll position", start, m.offset, m.bottom())
	}
	checkFrame(t, m)
	advance(160)
	if m.offset != m.bottom() || !m.follow || m.ticking {
		t.Fatal("scroll did not finish")
	}
	m.scroll(-30)
	m.newCount = 1
	advance(0)
	for _, h := range m.canvasHits() {
		if h.action == "latest" {
			click(m, h.x, h.y)
			advance(60)
			if m.offset >= m.bottom() || m.newCount != 0 {
				t.Fatal("marker did not start a scroll")
			}
			m.scroll(-3)
			at := m.offset
			advance(300)
			if m.offset != at || m.ticking {
				t.Fatal("manual scroll did not interrupt")
			}
			return
		}
	}
	t.Fatal("missing marker")
}
