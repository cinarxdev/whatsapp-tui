package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func TestCatchup(t *testing.T) {
	m, f := create(t, 5)
	now := time.Now()
	m.clock = func() time.Time { return now }
	m.toast = ""
	m.s.Notify = true
	sent := 0
	m.desktop = func(string, string) error { sent++; return nil }
	event := func(e wacli.SyncEvent) { e.Type = wacli.EventBacklog; m.event(e); m.invalidate() }

	event(wacli.SyncEvent{Active: true, Total: 5})
	if m.catchupLine() != "" || m.catchup.quiet() || m.refreshDelay() != 150*time.Millisecond {
		t.Fatal("a small backlog needs no progress line")
	}
	event(wacli.SyncEvent{})
	event(wacli.SyncEvent{Active: true, Done: 100})
	event(wacli.SyncEvent{Active: true, Total: 1865})
	now = now.Add(50 * time.Second)
	event(wacli.SyncEvent{Active: true, Done: 600})
	want := i18n.T("catchup.count", 500, 1865) + i18n.T("catchup.minutes", 3)
	if got := m.catchupLine(); got != want || m.refreshDelay() < time.Second {
		t.Fatal(got, want)
	}
	for _, size := range [][2]int{{60, 18}, {80, 24}, {120, 36}, {200, 60}} {
		resize(m, size[0], size[1])
		frame := checkFrame(t, m)
		if size[0] >= 120 && !strings.Contains(frame, want) {
			t.Fatal("no progress line", size, frame)
		}
	}
	bump := func() {
		f.chats[1].UnreadCount++
		f.chats[1].LastTS = f.chats[1].LastTS.Add(time.Second)
		m.loadChats()
		_, cmd := m.Update(change(nil))
		execute(m, cmd)
	}
	bump()
	if sent != 0 {
		t.Fatal("old messages must not flood notifications", sent)
	}
	event(wacli.SyncEvent{Active: true, Done: 5000})
	if m.catchup.done() != 1865 {
		t.Fatal("progress passed the total", m.catchup.done())
	}
	event(wacli.SyncEvent{})
	if m.toast != i18n.T("catchup.done", 1865) || !m.catchup.settling {
		t.Fatal(m.toast, m.catchup)
	}
	bump()
	if sent != 0 || m.catchup.settling {
		t.Fatal("the last batch still belongs to the backlog", sent)
	}
	bump()
	if sent != 1 {
		t.Fatal("new messages must notify again", sent)
	}
	event(wacli.SyncEvent{Active: true, Total: 100})
	now = now.Add(2 * time.Minute)
	if m.catchupLine() != "" {
		t.Fatal("a stalled backlog keeps showing progress")
	}
	m.event(wacli.SyncEvent{Type: wacli.EventOffline})
	if m.catchup.quiet() {
		t.Fatal("offline must end the backlog")
	}
}

func TestBackgroundSetting(t *testing.T) {
	for _, fail := range []bool{false, true} {
		m, _ := create(t, 1)
		m.settingsPanel(0)
		for _, i := range m.popup.items {
			if i.label == i18n.T("background.row") {
				t.Fatal("row shown where scheduling is unsupported")
			}
		}
		var calls []bool
		m.SetBackground(func(on bool) error {
			calls = append(calls, on)
			if fail {
				return errors.New("denied")
			}
			return nil
		})
		flip := func() {
			m.settingsPanel(0)
			for _, i := range m.popup.items {
				if i.label == i18n.T("background.row") {
					i.run(m)
				}
			}
			_, cmd := m.Update(change(nil))
			execute(m, cmd)
		}
		flip()
		if len(calls) != 1 || !calls[0] || m.s.BackgroundSync == fail || settings.Load().BackgroundSync == fail {
			t.Fatal(fail, calls, m.s.BackgroundSync)
		}
		if !fail {
			flip()
			if len(calls) != 2 || calls[1] || m.s.BackgroundSync {
				t.Fatal(calls)
			}
		}
	}
}
