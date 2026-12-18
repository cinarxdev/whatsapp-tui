package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/update"
)

func selectUpdates(t *testing.T, m *Model) {
	t.Helper()
	press(m, tea.KeyF2)
	for i, row := range m.popup.items {
		if row.label == i18n.T("update.row") {
			m.popup.pos = i
			m.invalidate()
			return
		}
	}
	t.Fatal("missing updates row")
}

func TestUpdateSettings(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	for _, tc := range []struct{ lang, row, auto, available string }{
		{"tr", "Güncellemeler", "Güncelleme denetimi", "v1.2.0 var, kurmak için Enter"},
		{"en", "Updates", "Check for updates", "v1.2.0 available, Enter to install"},
	} {
		m, _ := create(t, 1)
		i18n.Set(tc.lang)
		m.SetVersion("v1.1.0", false)
		m.updates.rel = update.FromTag("v1.2.0")
		for _, w := range []int{120, 60} {
			resize(m, w, 36)
			if !strings.Contains(checkFrame(t, m), i18n.T("update.hint", "v1.2.0")) {
				t.Fatal("missing update hint", w)
			}
		}
		selectUpdates(t, m)
		for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 18}, {38, 14}} {
			resize(m, size[0], size[1])
			view := checkFrame(t, m)
			if size[0] >= 80 && (!strings.Contains(view, tc.row) || !strings.Contains(view, tc.available)) {
				t.Fatal(tc, view)
			}
			if size[1] >= 36 && !strings.Contains(view, tc.auto) {
				t.Fatal(tc, view)
			}
		}
	}
}

func TestStartupUpdateSkipped(t *testing.T) {
	for _, demo := range []bool{true, false} {
		isolateConfig(t)
		s := settings.Default()
		s.CheckUpdates = demo
		s.Motion = settings.MotionOff
		if err := settings.Save(s); err != nil {
			t.Fatal(err)
		}
		m := New(&fake{}, s)
		t.Cleanup(m.Cleanup)
		m.SetVersion("v1.1.0", demo)
		m.updates.latest = func(context.Context) (update.Release, error) {
			t.Fatal("unexpected update request")
			return update.Release{}, nil
		}
		resize(m, 120, 36)
		m.Update(m.Init()())
		if !m.ready || m.updates.checking {
			t.Fatal("unexpected startup check", demo)
		}
		selectUpdates(t, m)
		if demo {
			execute(m, press(m, tea.KeyEnter))
			if !strings.Contains(checkFrame(t, m), i18n.T("update.demo")) {
				t.Fatal("missing demo notice")
			}
		} else if !strings.Contains(checkFrame(t, m), i18n.T("update.check")) {
			t.Fatal("missing manual check")
		}
	}
}

func TestUpdateCheckCache(t *testing.T) {
	m, _ := create(t, 1)
	m.SetVersion("v1.1.0", false)
	calls := 0
	m.updates.latest = func(context.Context) (update.Release, error) {
		calls++
		if calls > 1 {
			return update.Release{}, errors.New("offline")
		}
		return update.FromTag("v1.2.0"), nil
	}
	check := func() {
		m.updates.rel = update.Release{}
		m.checkUpdates(true)
		_, cmd := m.Update(change(nil))
		execute(m, cmd)
	}
	check()
	check()
	cached := settings.LastUpdateCheck()
	if calls != 1 || !m.updates.available() || cached.Tag != "v1.2.0" || cached.Checked.IsZero() {
		t.Fatal(calls, cached)
	}
	cached.Checked = time.Now().Add(-25 * time.Hour)
	if err := cached.Save(); err != nil {
		t.Fatal(err)
	}
	check()
	check()
	if calls != 2 || m.toast != "" || !m.updates.failed || settings.LastUpdateCheck().Tag != cached.Tag {
		t.Fatal(calls, m.toast, settings.LastUpdateCheck())
	}
}

func TestUpdateInBackground(t *testing.T) {
	m, _ := create(t, 1)
	m.SetVersion("v1.1.0", false)
	m.s.CheckUpdates = false
	m.updates.latest = func(context.Context) (update.Release, error) {
		return update.FromTag("v1.2.0"), nil
	}
	started, finish := make(chan struct{}), make(chan struct{})
	m.updates.install = func(ctx context.Context, rel update.Release, progress func(int64, int64)) error {
		progress(1, 2)
		close(started)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-finish:
			return nil
		}
	}
	selectUpdates(t, m)
	cmd := press(m, tea.KeyEnter)
	if !strings.Contains(checkFrame(t, m), i18n.T("update.checking")) {
		t.Fatal("missing checking status")
	}
	execute(m, cmd)
	batch := press(m, tea.KeyEnter)().(tea.BatchMsg)
	result := make(chan tea.Msg, 1)
	go func() { result <- batch[0]() }()
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("install did not start")
	}
	m.Update(batch[1]())
	if !strings.Contains(checkFrame(t, m), i18n.T("update.progress", 50)) {
		t.Fatal("missing progress")
	}
	press(m, tea.KeyEsc)
	if m.popup.kind != "" {
		t.Fatal("settings did not close")
	}
	selectUpdates(t, m)
	close(finish)
	m.Update(<-result)
	if !strings.Contains(checkFrame(t, m), i18n.T("update.installed", "v1.2.0")) || m.updates.available() {
		t.Fatal("missing restart message")
	}
}

func TestUpdateNotice(t *testing.T) {
	m, _ := create(t, 1)
	m.SetVersion("v1.1.0", false)
	m.hinted = true
	calls := 0
	m.updates.latest = func(context.Context) (update.Release, error) {
		calls++
		return update.FromTag("v1.3.0"), nil
	}
	run := func() {
		_, cmd := m.Update(change(nil))
		execute(m, cmd)
	}
	before := m.toastSeq
	m.checkUpdates(true)
	run()
	if calls != 1 || m.toastSeq != before+1 || settings.LastUpdateCheck().Notified != "v1.3.0" {
		t.Fatal(calls, m.toastSeq-before, settings.LastUpdateCheck())
	}
	resize(m, 120, 36)
	if frame := checkFrame(t, m); !strings.Contains(frame, i18n.T("update.hint", "v1.3.0")) {
		t.Fatal("sidebar has no update line", frame)
	}
	cached := settings.LastUpdateCheck()
	cached.Checked = time.Now().Add(-2 * time.Hour)
	if err := cached.Save(); err != nil {
		t.Fatal(err)
	}
	before = m.toastSeq
	m.updates.lastAttempt = m.clock().Add(-4 * time.Hour)
	m.maybeCheckUpdates()
	run()
	if calls != 2 || m.toastSeq != before {
		t.Fatal("periodic check", calls, m.toastSeq-before)
	}
	m.updates.lastAttempt = m.clock()
	m.maybeCheckUpdates()
	run()
	if calls != 2 {
		t.Fatal("checked again too soon", calls)
	}
}
