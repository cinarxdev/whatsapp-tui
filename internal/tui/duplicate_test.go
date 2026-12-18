package tui

import (
	"context"
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func shown(m *Model, text string) int {
	n := 0
	for _, v := range m.messages {
		if v.Text == text {
			n++
		}
	}
	return n
}

func (f *fake) store(id, text string) {
	rows := append([]wacli.Message(nil), f.rows...)
	f.rows = append(rows, wacli.Message{ID: id, Text: text, FromMe: true, Timestamp: time.Now().Truncate(time.Second), Tick: wacli.TickSent})
}

func (m *Model) reload() tea.Cmd {
	m.loadMessages()
	_, cmd := m.Update(change(func(*Model) {}))
	return cmd
}

func TestSentMessageAppearsOnce(t *testing.T) {
	m, f := create(t, 3)
	execute(m, press(m, tea.KeyEnter))
	typeText(m, "selam")
	send := press(m, tea.KeyEnter)
	if shown(m, "selam") != 1 {
		t.Fatal("no local bubble while sending")
	}
	f.store("server1", "selam")
	execute(m, m.reload())
	if n := shown(m, "selam"); n != 1 {
		t.Fatalf("shown %d times while the send command is still running", n)
	}
	execute(m, send)
	if n := shown(m, "selam"); n != 1 || len(m.pending["one"]) != 0 {
		t.Fatalf("shown %d times after sending", n)
	}
	if last := m.messages[len(m.messages)-1]; last.ID != "server1" {
		t.Fatalf("local copy won: %s", last.ID)
	}
}

func TestSameTextTwiceStaysTwo(t *testing.T) {
	m, f := create(t, 3)
	execute(m, press(m, tea.KeyEnter))
	var first tea.Cmd
	for i := range 2 {
		typeText(m, "ok")
		if cmd := press(m, tea.KeyEnter); i == 0 {
			first = cmd
		}
	}
	if n := shown(m, "ok"); n != 2 {
		t.Fatalf("queued: %d", n)
	}
	f.store("a", "ok")
	execute(m, m.reload())
	if n := shown(m, "ok"); n != 2 {
		t.Fatalf("one stored, one waiting: %d", n)
	}
	f.store("b", "ok")
	execute(m, first)
	execute(m, m.reload())
	if n := shown(m, "ok"); n != 2 || fmt.Sprint(f.texts) != "[ok ok]" {
		t.Fatalf("both stored: %d %v", n, f.texts)
	}
}

func TestOlderEqualTextDoesNotHideNewMessage(t *testing.T) {
	m, f := create(t, 3)
	f.store("old", "ok")
	execute(m, press(m, tea.KeyEnter))
	execute(m, m.reload())
	typeText(m, "ok")
	press(m, tea.KeyEnter)
	if n := shown(m, "ok"); n != 2 {
		t.Fatalf("new message hidden behind the old one: %d", n)
	}
}

func TestFailedSendStaysVisible(t *testing.T) {
	m, f := create(t, 3)
	execute(m, press(m, tea.KeyEnter))
	typeText(m, "bad")
	send := press(m, tea.KeyEnter)
	f.store("half", "bad")
	execute(m, m.reload())
	batch := send().(change)
	m.Update(batch)
	failed := 0
	for _, v := range m.messages {
		if v.Tick == wacli.TickFailed {
			failed++
		}
	}
	if failed != 1 {
		t.Fatalf("failure not shown: %d", failed)
	}
}

func TestSentFileAppearsOnce(t *testing.T) {
	m, f := create(t, 3)
	execute(m, press(m, tea.KeyEnter))
	m.enqueue("one", wacli.Message{MediaType: "image", LocalPath: "x.png"}, func(context.Context, wacli.Backend) error { return nil })
	before := len(m.messages)
	rows := append([]wacli.Message(nil), f.rows...)
	f.rows = append(rows, wacli.Message{ID: "img", MediaType: "image", FromMe: true, Timestamp: time.Now()})
	execute(m, m.reload())
	if len(m.messages) != before {
		t.Fatalf("%d messages, want %d", len(m.messages), before)
	}
}
