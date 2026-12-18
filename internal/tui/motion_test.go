package tui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func controlledClock(m *Model) func(int) {
	now := time.Now().Truncate(time.Second)
	m.clock = func() time.Time { return now }
	m.s.Motion = true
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
		advance(150)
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
		advance(300)
		if m.ticking || len(m.effects) != 0 {
			t.Fatal("timer survived send")
		}
		settled := m.View()
		m.s.Motion = false
		advance(0)
		if m.View() != settled {
			t.Fatal("disabled send differs", size)
		}
		m.s.Motion = true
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
		m.s.Motion = false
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
	m.s.Motion = false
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
	m.s.Motion = false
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
