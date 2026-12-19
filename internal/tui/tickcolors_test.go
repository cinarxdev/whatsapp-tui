package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/cinarxdev/whatsapp-tui/internal/i18n"
	"github.com/cinarxdev/whatsapp-tui/internal/settings"
	"github.com/cinarxdev/whatsapp-tui/internal/wacli"
)

func TestParseHexColor(t *testing.T) {
	for raw, want := range map[string]string{
		"#abcdef":  "#ABCDEF",
		"123456":   "#123456",
		" aBcDeF ": "#ABCDEF",
	} {
		if got, ok := parseHexColor(raw); !ok || got != want {
			t.Fatalf("%q -> %q, %v", raw, got, ok)
		}
	}
	for _, raw := range []string{"", "#", "12345", "#1234567", "12345g", "##123456", "123 45"} {
		if got, ok := parseHexColor(raw); ok || got != "" {
			t.Fatalf("%q accepted as %q", raw, got)
		}
	}
}

func TestTickColorSettings(t *testing.T) {
	defer i18n.Set(i18n.Lang())
	i18n.Set("tr")
	m, _ := create(t, 1)
	execute(m, press(m, tea.KeyF2))
	find := func(label string) int {
		for i, v := range m.popup.items {
			if v.label == label {
				return i
			}
		}
		t.Fatalf("missing rows %q", label)
		return -1
	}
	sent := find("Gönderilen tik rengi")
	delivered := find("İletilen tik rengi")
	read := find("Okundu tik rengi")
	theme := find("Tema")
	if sent+2 != read || read+1 != theme {
		t.Fatal("tick color rows are not next to theme")
	}
	if m.popup.items[sent].right != m.t.muted || m.popup.items[delivered].right != m.t.muted || m.popup.items[read].right != m.t.blue {
		t.Fatal("theme defaults not shown")
	}
	i18n.Set("en")
	m.settingsPanel(sent)
	if m.popup.items[sent].label != "Sent tick color" || m.popup.items[delivered].label != "Delivered tick color" || m.popup.items[read].label != "Read tick color" {
		t.Fatal("English labels missing")
	}
	i18n.Set("tr")
	m.settingsPanel(sent)
	m.popup.pos = sent
	execute(m, press(m, tea.KeyEnter))
	if m.popup.kind != "color" || m.popup.back != sent || m.popup.query != "" {
		t.Fatalf("color panel %+v", m.popup)
	}
	press(m, tea.KeyCtrlO)
	press(m, tea.KeyCtrlV)
	press(m, tea.KeyCtrlR)
	if m.popup.kind != "color" || m.popup.query != "" || m.recording() {
		t.Fatal("media shortcut left the color input")
	}
	execute(m, typeText(m, "abc123"))
	execute(m, press(m, tea.KeyEnter))
	if m.s.TickSentColor != "#ABC123" || m.popup.kind != "settings" || m.popup.pos != sent || m.popup.items[sent].right != "#ABC123" {
		t.Fatalf("save or cursor: %q %+v", m.s.TickSentColor, m.popup)
	}
	if settings.Load().TickSentColor != "#ABC123" {
		t.Fatal("tick color not persisted")
	}
	m.popup.pos = delivered
	execute(m, press(m, tea.KeyEnter))
	execute(m, typeText(m, "ff0000"))
	execute(m, press(m, tea.KeyEsc))
	if m.s.TickDeliveredColor != "" || settings.Load().TickDeliveredColor != "" || m.popup.kind != "settings" || m.popup.pos != delivered {
		t.Fatal("escape changed or lost the row")
	}
	m.popup.pos = read
	execute(m, press(m, tea.KeyEnter))
	execute(m, typeText(m, "12345"))
	execute(m, press(m, tea.KeyEnter))
	if m.popup.kind != "color" || !m.popup.invalid || m.s.TickReadColor != "" {
		t.Fatal("invalid color accepted")
	}
	for range 5 {
		press(m, tea.KeyBackspace)
	}
	execute(m, typeText(m, "#00ff7f"))
	execute(m, press(m, tea.KeyEnter))
	if m.s.TickReadColor != "#00FF7F" || settings.Load().TickReadColor != "#00FF7F" {
		t.Fatal("read color not saved")
	}
	m.popup.pos = sent
	execute(m, press(m, tea.KeyEnter))
	for range 7 {
		press(m, tea.KeyBackspace)
	}
	execute(m, press(m, tea.KeyEnter))
	if m.s.TickSentColor != "" || settings.Load().TickSentColor != "" || m.popup.pos != sent || m.popup.items[sent].right != m.t.muted {
		t.Fatal("empty input did not reset")
	}
}

func TestTickColorPreviewOnly(t *testing.T) {
	m, _ := create(t, 1)
	m.s.TickSentColor = "#ABCDEF"
	m.s.TickDeliveredColor = "123456"
	m.s.TickReadColor = "nothex"
	bg := m.t.side
	if label, fg := m.tickStyle(wacli.TickSent, "preview", "one", bg); label != "✓" || fg != "#ABCDEF" {
		t.Fatal("custom sent preview", label, fg)
	}
	if _, fg := m.tickStyle(wacli.TickDelivered, "preview", "one", bg); fg != "#123456" {
		t.Fatal("normalized delivered preview", fg)
	}
	if _, fg := m.tickStyle(wacli.TickRead, "preview", "one", bg); fg != m.t.blue {
		t.Fatal("invalid stored read color did not fall back", fg)
	}
	if _, fg := m.tickStyle(wacli.TickSent, "tick", "id", bg); fg != m.t.muted {
		t.Fatal("bubble tick color changed", fg)
	}
	if _, fg := m.tickStyle(wacli.TickRead, "tick", "id", bg); fg != m.t.blue {
		t.Fatal("bubble read tick changed", fg)
	}
	m.s.TickReadColor = "#112233"
	m.s.Motion = settings.MotionMedium
	advance := controlledClock(m)
	m.startEffect("preview", "one", 200)
	advance(0)
	if _, fg := m.tickStyle(wacli.TickRead, "preview", "one", bg); fg == "#112233" || fg == m.t.blue {
		t.Fatal("preview motion lost", fg)
	}
	advance(200)
	if _, fg := m.tickStyle(wacli.TickRead, "preview", "one", bg); fg != "#112233" {
		t.Fatal("preview final color", fg)
	}
	m.s.TickSentColor = "bad"
	m.settingsPanel(0)
	found := false
	for _, v := range m.popup.items {
		if v.label == i18n.T("ui.tickSent") {
			found = true
			if v.right != m.t.muted {
				t.Fatal("invalid stored color not shown as theme default", v.right)
			}
		}
	}
	if !found {
		t.Fatal("missing tick row")
	}
}
